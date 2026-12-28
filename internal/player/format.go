package player

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// An empty ID follows Windows. Friendly names are for display only, as two
// connected devices can have the same name.
type OutputDevice struct {
	ID, Name string
}

// Each decoder (including a primed AutoMix voice) owns a route. UI requests
// coalesce and never wait for a driver on the COM thread.
type deviceRoute struct {
	request atomic.Pointer[OutputDevice]
	changed chan struct{}
	current atomic.Pointer[Signal]
}

func (r *deviceRoute) wanted() OutputDevice {
	if d := r.request.Load(); d != nil {
		return *d
	}
	return OutputDevice{}
}

// SetOutputDevice redirects current and future playback without reopening
// the decoder. Pass an empty OutputDevice to follow the system default.
func (p *Player) SetOutputDevice(device OutputDevice) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.device = device
	if s := p.active; s != nil {
		s.route.request.Store(&device)
		select {
		case s.route.changed <- struct{}{}:
		default:
		}
	}
}

// Signal describes the decoded track and the endpoint separately. A requested
// setting is never evidence of what played.
type Signal struct {
	Device                 OutputDevice
	Codec                  string
	Atmos, AtmosFallback   bool
	Kbps, Channels         int
	layout                 uint32
	Rate, Bits             int
	Fallback               bool
	OutputRate, OutputBits int
	Exclusive              bool
	Mode, Notice           string
}

type spatialSource interface {
	Spatial() (requested, active bool, kbps int)
}

type reportedSource interface{ Format() (int, int, bool) }

func (p *Player) SetExclusive(enabled bool) {
	p.mu.Lock()
	p.exclusive = enabled && ExclusiveAvailable
	p.mu.Unlock()
}

// Keep only stream properties. Never retain FFmpeg's filename, URL, tags or
// diagnostic message. Ignore the encoder's later output description.
type audioInfo struct {
	mu         sync.Mutex
	codec      string
	rate, bits int
	line       []byte
	done       bool
}

var audioRE = regexp.MustCompile(`Audio: ([a-zA-Z0-9_]+).*?([0-9]{4,6}) Hz,`)
var depthRE = regexp.MustCompile(`\(([0-9]+) bit\)|, [su]([0-9]+)p?(?:,| |$)`)

func (a *audioInfo) Write(b []byte) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := len(b)
	for !a.done && len(b) > 0 {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			if len(a.line)+len(b) < 2048 {
				a.line = append(a.line, b...)
			}
			break
		}
		a.line = append(a.line, b[:min(i, 2048)]...)
		b = b[i+1:]
		line := strings.TrimSpace(string(a.line))
		clear(a.line)
		a.line = a.line[:0]
		if strings.HasPrefix(line, "Output #") || strings.HasPrefix(line, "Stream mapping:") {
			a.done = true
			break
		}
		if !strings.HasPrefix(line, "Stream #0:") {
			continue
		}
		m := audioRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		a.codec = strings.ToUpper(m[1])
		if a.codec == "AAC" && strings.Contains(line, "(LC)") {
			a.codec = "AAC-LC"
		}
		a.rate, _ = strconv.Atoi(m[2])
		if matches := depthRE.FindAllStringSubmatch(line, -1); len(matches) > 0 {
			for _, d := range matches {
				if d[1] != "" {
					a.bits, _ = strconv.Atoi(d[1])
					break
				}
				a.bits, _ = strconv.Atoi(d[2])
			}
		}
		if a.codec == "EAC3" {
			a.codec = "E-AC-3"
		}
		if a.codec == "E-AC-3" || a.codec == "AAC" || a.codec == "AAC-LC" || a.codec == "MP3" {
			a.bits = 0
		}
		if strings.HasPrefix(a.codec, "PCM_") {
			a.codec = "PCM"
		}
		a.done = true
	}
	return n, nil
}
func (a *audioInfo) fill(f *Signal) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.codec != "" {
		f.Codec = a.codec
		f.Rate = a.rate
		if a.bits != 0 {
			f.Bits = a.bits
		}
	}
}

// WAV here is a streaming pipe header only. Its rate is the decoder output
// rate; trust that value over a playlist or a catalog badge.
func readWave(r io.Reader) (int, error) { return readPCM(r, 2) }
func readPCM(r io.Reader, channels int) (int, error) {
	bad := errors.New("无效的解码音频格式")
	var buf [64]byte
	if _, e := io.ReadFull(r, buf[:12]); e != nil {
		return 0, e
	}
	if string(buf[:4]) != "RIFF" || string(buf[8:12]) != "WAVE" {
		return 0, bad
	}
	rate := 0
	for left := 65536; left > 0; {
		if _, e := io.ReadFull(r, buf[:8]); e != nil {
			return 0, e
		}
		n := int(binary.LittleEndian.Uint32(buf[4:]))
		tag := string(buf[:4])
		if tag == "data" && rate != 0 {
			return rate, nil
		}
		if n < 0 || n > left {
			return 0, bad
		}
		left -= 8 + n
		if tag == "fmt " {
			if n < 16 || n > len(buf) {
				return 0, bad
			}
			if _, e := io.ReadFull(r, buf[:n]); e != nil {
				return 0, e
			}
			kind := binary.LittleEndian.Uint16(buf[:])
			if kind == 0xfffe && n >= 40 {
				kind = binary.LittleEndian.Uint16(buf[24:])
			}
			rate = int(binary.LittleEndian.Uint32(buf[4:]))
			if kind != 3 || int(binary.LittleEndian.Uint16(buf[2:])) != channels || binary.LittleEndian.Uint16(buf[14:]) != 32 || rate < 8000 || rate > 384000 {
				return 0, bad
			}
			n &= 1
		} else {
			n += n % 2
		}
		if _, e := io.CopyN(io.Discard, r, int64(n)); e != nil {
			return 0, e
		}
	}
	return 0, bad
}

func pcmArgs(args []string, native bool, channels int) []string {
	args = append(args, "-ac", strconv.Itoa(channels))
	if channels == 6 {
		args = append(args, "-channel_layout", "5.1(side)")
	}
	if !native {
		args = append(args, "-ar", strconv.Itoa(sampleRate))
	}
	return append(args, "-map_metadata", "-1", "-c:a", "pcm_f32le", "-f", "wav", "pipe:1")
}
