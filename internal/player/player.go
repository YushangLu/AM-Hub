// Package player streams bounded PCM from a cancellable decoder to the OS mixer.
// No audio device or subprocess is opened until a user requests playback.
package player

import (
	"context"
	"errors"
	"io"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/oto/v3"
)

const sampleRate = 48000
const bytesPerSecond = sampleRate * 2 * 4

type State struct {
	Levels                          Levels
	Signal                          Signal
	Playing, Paused, Ended, Loading bool
	Primed, Mixing, Handoff         bool
	Position, Duration              float64
	Error                           string
}

type output interface {
	Play()
	Pause()
	SetVolume(float64)
	BufferedSize() int
	IsPlaying() bool
	Err() error
	Close() error
}

type Source interface {
	Open(context.Context, float64) (io.ReadCloser, float64, error)
}

// Oto permits only one context per process. Its player consumes float PCM so
// that a 24-bit file need not be truncated to 16-bit before mixing.
var openDevice = sync.OnceValues(func() (*oto.Context, error) {
	c, ready, err := oto.NewContext(&oto.NewContextOptions{SampleRate: sampleRate, ChannelCount: 2, Format: oto.FormatFloat32LE})
	if err != nil {
		return nil, err
	}
	select {
	case <-ready:
		return c, c.Err()
	case <-time.After(10 * time.Second):
		return nil, errors.New("音频设备未就绪")
	}
})

func speaker(r io.Reader) (output, error) {
	c, err := openDevice()
	if err != nil {
		return nil, err
	}
	if m, ok := r.(*metered); ok && m.stream != nil {
		r = &mixReader{source: m}
	}
	out := c.NewPlayer(r)
	out.SetBufferSize(bytesPerSecond / 10)
	return out, nil
}

type Player struct {
	visual       bool
	mu           sync.Mutex
	state        State
	source       string
	live         Source
	volume       float64
	closed       bool
	exclusive    bool
	device       OutputDevice
	active       *stream
	makeOutput   func(io.Reader) (output, error)
	outputLayout func() uint32
	wg           sync.WaitGroup
}
type stream struct {
	route     deviceRoute
	plan      atomic.Pointer[mixPlan]
	master    atomic.Uint64
	meter     atomic.Pointer[levelMeter]
	cancel    context.CancelFunc
	wake      chan struct{}
	from, to  *Transition
	watch     atomic.Pointer[envelope]
	tail      atomic.Pointer[tailBuffer]
	intro     intro
	exclusive bool
	rate      int
	channels  int
}

func (s *stream) stride() int {
	if s.channels == 6 {
		return 24
	}
	return frameBytes
}

func New() *Player { return &Player{volume: 0.8} }
func (p *Player) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	state := p.state
	if s := p.active; s != nil {
		if current := s.route.current.Load(); current != nil {
			state.Signal = *current
		}
	}
	return state
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func (p *Player) Play(source string, start, duration float64) error {
	source = strings.TrimSpace(source)
	if source == "" || strings.ContainsRune(source, 0) {
		return errors.New("没有可播放的音频")
	}
	if !finite(start) || !finite(duration) {
		return errors.New("播放时间无效")
	}
	if strings.Contains(source, "://") {
		u, err := url.Parse(source)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return errors.New("仅支持本地文件或 HTTPS 试听")
		}
	} else {
		abs, err := filepath.Abs(source)
		if err != nil {
			return errors.New("文件路径无效")
		}
		source = abs
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("播放器已关闭")
	}
	p.source = source
	p.live = nil
	p.begin(start, max(duration, 0), false, nil)
	return nil
}

func (p *Player) Stream(src Source, start, duration float64) error {
	if src == nil || !finite(start) || !finite(duration) {
		return errors.New("音频源无效")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("播放器已关闭")
	}
	p.source = ""
	p.live = src
	p.begin(start, max(duration, 0), false, nil)
	return nil
}

func (p *Player) begin(start, duration float64, paused bool, from *Transition) {
	p.cancel()
	start = max(0, start)
	if duration > 0 && start >= duration {
		p.state = State{Ended: true, Position: duration, Duration: duration}
		return
	}
	p.state = State{Duration: duration, Position: start, Loading: !paused, Paused: paused}
	ctx, cancel := context.WithCancel(context.Background())
	s := &stream{from: from, exclusive: p.exclusive, rate: sampleRate, cancel: cancel, wake: make(chan struct{}, 1)}
	s.route.changed = make(chan struct{}, 1)
	device := p.device
	s.route.request.Store(&device)
	p.active = s
	if p.visual {
		s.meter.Store(new(levelMeter))
	}
	p.wg.Add(1)
	go p.loop(ctx, s, p.source, p.live, start)
}
func (p *Player) cancel() {
	if p.active != nil {
		p.active.cancel()
		p.active = nil
	}
}
func (p *Player) notify() {
	if p.active != nil {
		select {
		case p.active.wake <- struct{}{}:
		default:
		}
	}
}
func (p *Player) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.active == nil {
		return
	}
	p.state.Paused = true
	p.state.Playing = false
	p.state.Loading = false
	p.notify()
}
func (p *Player) Resume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || (p.source == "" && p.live == nil) {
		return
	}
	if p.active == nil {
		p.begin(0, p.state.Duration, false, nil)
		return
	}
	if p.state.Paused {
		p.state.Paused = false
		p.state.Loading = true
		p.notify()
	}
}
func (p *Player) Seek(seconds float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed && (p.source != "" || p.live != nil) && finite(seconds) {
		p.begin(seconds, p.state.Duration, p.state.Paused, nil)
	}
}

// The slider is a listening level. Curve the master, never the two
// independent gains of a crossfade. Keep digital silence and unity exact.
func volumeGain(v float64) float64 {
	if !finite(v) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return math.Expm1(4*v) / math.Expm1(4)
}

func (p *Player) SetVolume(volume float64) {
	if !finite(volume) {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.volume = max(0, min(1, volume))
	p.notify()
}
func (p *Player) stop() { p.cancel(); p.state = State{}; p.source = ""; p.live = nil }
func (p *Player) Stop() { p.mu.Lock(); defer p.mu.Unlock(); p.stop() }
func (p *Player) Close() {
	p.mu.Lock()
	p.closed = true
	p.stop()
	p.mu.Unlock()
	p.wg.Wait()
}

func tool(name string) string {
	if exe, err := os.Executable(); err == nil {
		file := name
		if runtime.GOOS == "windows" {
			file += ".exe"
		}
		base := filepath.Dir(exe)
		dirs := []string{filepath.Join(base, "tools"), filepath.Join(base, "tools", "ffmpeg", "bin"), base}
		if runtime.GOOS == "darwin" && filepath.Base(base) == "MacOS" {
			dirs = append([]string{filepath.Join(base, "..", "Resources", "tools")}, dirs...)
		}
		if custom := os.Getenv("AMHUB_TOOLS"); filepath.IsAbs(custom) {
			dirs = append([]string{custom}, dirs...)
		}
		for _, dir := range dirs {
			candidate := filepath.Join(dir, file)
			if st, err := os.Stat(candidate); err == nil && st.Mode().IsRegular() {
				return candidate
			}
		}
	}
	return name
}
func decoder(ctx context.Context, source string, start float64, native bool) *exec.Cmd {
	args := []string{"-hide_banner", "-loglevel", "info", "-nostats", "-nostdin", "-threads", "1"}
	if strings.HasPrefix(strings.ToLower(source), "https://") {
		args = append(args, "-protocol_whitelist", "https,tcp,tls,crypto", "-rw_timeout", "15000000")
	} else {
		args = append(args, "-protocol_whitelist", "file")
	}
	if start > 0 {
		args = append(args, "-ss", strconv.FormatFloat(start, 'f', 5, 64))
	}
	args = append(args, "-i", source, "-map", "0:a:0", "-vn", "-sn", "-dn")
	args = pcmArgs(args, native, 2)
	cmd := exec.CommandContext(ctx, tool("ffmpeg"), args...)
	hide(cmd)
	return cmd
}
func pipeDecoder(ctx context.Context, r io.Reader, skip float64, native bool, rate, channels int) *exec.Cmd {
	args := []string{"-hide_banner", "-loglevel", "info", "-nostats", "-nostdin", "-threads", "1", "-protocol_whitelist", "pipe", "-f", "mp4", "-probesize", "4096", "-analyzeduration", "1", "-i", "pipe:0", "-map", "0:a:0", "-vn", "-sn", "-dn"}
	// A fragmented MP4 may have arbitrary decode timestamps. Trim relative to
	// the first received sample, independent of the original movie timeline.
	if skip > 0 {
		if rate > 0 {
			args = append(args, "-af", "atrim=start_sample="+strconv.FormatInt(int64(math.Round(skip*float64(rate))), 10)+",asetpts=N/SR/TB")
		} else {
			args = append(args, "-af", "asetpts=PTS-STARTPTS,atrim=start="+strconv.FormatFloat(skip, 'f', 6, 64)+",asetpts=PTS-STARTPTS")
		}
	}
	args = pcmArgs(args, native, channels)
	cmd := exec.CommandContext(ctx, tool("ffmpeg"), args...)
	cmd.Stdin = r
	hide(cmd)
	return cmd
}

type metered struct {
	source  io.Reader
	stream  *stream
	origin  float64
	looking bool
	n       atomic.Int64
}

func (m *metered) Read(b []byte) (int, error) {
	if !m.looking && m.stream != nil {
		if t := m.stream.tail.Load(); t != nil {
			t.stride = m.stream.stride()
			t.start(m.source, m.stream.clock(m.origin, m.n.Load()))
			m.source = t
			m.looking = true
		}
	}
	n, err := m.source.Read(b)
	if m.stream != nil {
		if v := m.stream.meter.Load(); v != nil {
			v.feed(b[:n], m.n.Load(), m.stream.rate, m.stream.stride())
		}
		if a := m.stream.watch.Load(); a != nil {
			a.feedFrames(b[:n], m.stream.stride())
		}
	}
	m.n.Add(int64(n))
	return n, err
}

func (p *Player) finish(s *stream, msg string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.active != s {
		return
	}
	p.active = nil
	state := &p.state
	if current := s.route.current.Load(); current != nil {
		state.Signal = *current
	}
	state.Error = msg
	state.Playing = false
	state.Paused = false
	state.Loading = false
	state.Ended = msg == ""
	if state.Ended {
		state.Duration = state.Position
	}
}

// Device calls, pipe I/O and process waits happen outside the UI mutex.
// Identity checks keep superseded decoders from publishing late completions.
func (p *Player) loop(ctx context.Context, s *stream, source string, live Source, start float64) {
	defer p.wg.Done()
	defer s.cancel()
	for {
		p.mu.Lock()
		paused := p.state.Paused
		p.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		if !paused {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		}
	}
	var cmd *exec.Cmd
	var info Signal
	s.channels = 2
	if live != nil {
		r, skip, e := live.Open(ctx, start)
		if e != nil {
			p.finish(s, e.Error())
			return
		}
		defer r.Close()
		stop := context.AfterFunc(ctx, func() { r.Close() })
		defer stop()
		rate := 0
		if src, ok := live.(reportedSource); ok {
			rate, _, _ = src.Format()
		}
		if src, ok := live.(spatialSource); ok {
			requested, active, kbps := src.Spatial()
			info.Atmos = active
			info.AtmosFallback = requested && !active
			info.Kbps = kbps
			if active {
				if p.outputLayout != nil {
					info.layout = p.outputLayout()
				} else {
					info.layout = surroundLayout(s.route.wanted())
				}
				if info.layout != 0 {
					s.channels = 6
				}
			}
		}
		cmd = pipeDecoder(ctx, r, skip, s.exclusive, rate, s.channels)
	} else {
		cmd = decoder(ctx, source, start, s.exclusive)
	}
	var probe audioInfo
	cmd.Stderr = &probe
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		p.finish(s, "无法启动 FFmpeg，请检查安装路径")
		return
	}
	closeOnCancel := context.AfterFunc(ctx, func() { pipe.Close() })
	defer closeOnCancel()
	defer pipe.Close()
	waited := false
	defer func() {
		if !waited {
			s.cancel()
			pipe.Close()
			_ = cmd.Wait()
		}
	}()
	s.rate, err = readPCM(pipe, s.channels)
	if err != nil {
		if live != nil {
			p.finish(s, "播放流中断，未收到可解码的音频")
		} else {
			p.finish(s, "音频解码失败，请检查文件或网络连接")
		}
		return
	}
	info.Channels = s.channels
	if src, ok := live.(reportedSource); ok {
		info.Rate, info.Bits, info.Fallback = src.Format()
		if info.Atmos {
			info.Codec = "E-AC-3"
		} else if info.Rate > 0 {
			info.Codec = "ALAC"
		} else {
			info.Codec = "AAC-LC"
		}
	}
	probe.fill(&info)
	if info.Atmos && info.Codec != "E-AC-3" {
		p.finish(s, "音轨与 Dolby Atmos 清单不符")
		return
	}
	if !s.exclusive && s.rate != sampleRate {
		p.finish(s, "共享输出格式不匹配")
		return
	}
	counter := &metered{source: pipe, stream: s}
	if s.from != nil {
		counter.source, start, err = s.prime(ctx, pipe)
		if err != nil {
			p.finish(s, "下一首预载失败")
			return
		}
	}
	counter.origin = start
	var out output
	if p.makeOutput != nil {
		var reader io.Reader = counter
		if !s.exclusive {
			reader = &mixReader{source: counter}
		}
		out, err = p.makeOutput(reader)
	} else {
		out, err = openOutput(counter, s.rate, s.exclusive, &info, &s.route)
	}
	if err != nil {
		p.finish(s, "音频设备无法启动，请检查输出设备")
		return
	}
	defer out.Close()
	p.mu.Lock()
	if p.active == s {
		p.state.Signal = info
	}
	p.mu.Unlock()
	if s.from != nil {
		if !p.awaitCue(ctx, s) {
			return
		}
		s.from = nil
	}
	fast := false
	ticking := time.NewTicker(32 * time.Millisecond)
	defer ticking.Stop()
	active := false
	lastVolume := -1.0
	for {
		p.mu.Lock()
		g, fading := p.gain(s)
		paused, volume := p.state.Paused, volumeGain(p.volume)
		s.master.Store(math.Float64bits(volume))
		if fast != fading {
			fast = fading
			interval := 32 * time.Millisecond
			if fast {
				interval = 10 * time.Millisecond
			}
			ticking.Reset(interval)
		}
		p.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		if volume != lastVolume {
			out.SetVolume(volume)
			lastVolume = volume
		}
		if paused && active {
			out.Pause()
			active = false
		}
		if !paused && !active {
			out.Play()
			active = true
		}
		if err := out.Err(); err != nil {
			p.finish(s, "音频输出中断，请检查文件和设备")
			return
		}
		if active {
			buffered := out.BufferedSize()
			count := counter.n.Load()
			pos := s.clock(start, count-int64(buffered))
			done := !out.IsPlaying()
			p.mu.Lock()
			if p.active != s {
				p.mu.Unlock()
				return
			}
			expected := p.state.Duration
			if p.state.Signal.Rate == 0 {
				probe.fill(&p.state.Signal)
			}
			if !p.state.Paused {
				if v := s.meter.Load(); v != nil {
					l := v.at(count-int64(buffered), s.rate, s.stride())
					if plan := s.plan.Load(); plan != nil {
						b := plan.gains((count-int64(buffered))/int64(s.stride()), volume)
						l.Bass *= b.low
						l.Kick *= b.low
						l.Treble *= b.high
						l.Energy *= g
						l.Attack *= max(b.low, b.mid, b.high)
					}
					p.state.Levels = l
				}
				p.state.Playing = !done && count > 0
				p.state.Loading = !done && count == 0
				p.state.Position = max(pos, p.state.Position)
				if done {
					p.state.Position = s.clock(start, counter.n.Load())
				} else if count > 0 {
					p.updateTransition(s, buffered, (count-int64(buffered))/int64(s.stride()))
				}
			}
			p.mu.Unlock()
			if done {
				err := cmd.Wait()
				waited = true
				if live != nil && (err != nil || counter.n.Load() == 0 || expected > 0 && s.clock(start, counter.n.Load()) < expected-2.0) {
					p.finish(s, "播放流中断，请重试或检查订阅和网络")
					return
				}
				if err != nil || counter.n.Load() == 0 {
					p.finish(s, "音频解码失败，请检查文件或网络连接")
					return
				}
				p.finish(s, "")
				return
			}
		}
		if paused {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
			}
		} else {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
			case <-ticking.C:
			}
		}
	}
}
