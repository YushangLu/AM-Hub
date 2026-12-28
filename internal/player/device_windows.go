//go:build windows

package player

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const ExclusiveAvailable = true

// Keep every WASAPI client on one COM thread and release it when the
// corresponding voice ends. A persistent shared client would hold the DAC
// open across a switch to exclusive mode.
type com struct{ v *[32]uintptr }

var (
	coCreate  = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	enumClass = guid("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	enumIID   = guid("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	audioIID  = guid("{1CB9AD4C-DBFA-4C32-B178-C2F568A703B2}")
	renderIID = guid("{F294ACFC-3146-4483-A7BF-ADDCA7C260E2}")
	pcmGUID   = guid("{00000001-0000-0010-8000-00AA00389B71}")
	floatGUID = guid("{00000003-0000-0010-8000-00AA00389B71}")
	errDevice = errors.New("无法打开 Windows 音频设备")
)

func guid(s string) windows.GUID {
	v, e := windows.GUIDFromString(s)
	if e != nil {
		panic(e)
	}
	return v
}

//go:uintptrescapes
func (c *com) call(slot int, args ...uintptr) uint32 {
	var a [10]uintptr
	a[0] = uintptr(unsafe.Pointer(c))
	copy(a[1:], args)
	hr, _, _ := syscall.SyscallN(c.v[slot], a[:len(args)+1]...)
	return uint32(hr)
}
func (c *com) release() {
	if c != nil {
		c.call(2)
	}
}

type waveFormat struct {
	Tag, Channels            uint16
	Rate, Avg                uint32
	Align, Bits, Size, Valid uint16
	Mask                     uint32
	Sub                      windows.GUID
}

func stereoFormat(rate, bits, valid int, floating bool) waveFormat {
	f := waveFormat{Tag: 0xfffe, Channels: 2, Rate: uint32(rate), Avg: uint32(rate * bits / 4), Align: uint16(bits / 4), Bits: uint16(bits), Size: 22, Valid: uint16(valid), Mask: 3, Sub: pcmGUID}
	if floating {
		f.Sub = floatGUID
	}
	return f
}

func formats(rate, depth int) []waveFormat {
	// Prefer matching precision. Larger integer containers preserve all
	// source bits. Do not drop to 16-bit for a 24-bit source.
	var result []waveFormat
	if depth == 16 {
		result = append(result, stereoFormat(rate, 16, 16, false))
	}
	if depth <= 24 {
		result = append(result, stereoFormat(rate, 24, 24, false), stereoFormat(rate, 32, 24, false))
	}
	result = append(result, stereoFormat(rate, 32, 32, false), stereoFormat(rate, 32, 32, true))
	for _, v := range []int{16, 24, 32} {
		if v < depth {
			continue
		}
		f := stereoFormat(rate, v, v, false)
		f.Tag, f.Size = 1, 0
		result = append(result, f)
	}
	return result
}

func activate(d *com) *com {
	var c *com
	if d.call(3, uintptr(unsafe.Pointer(&audioIID)), 23, 0, uintptr(unsafe.Pointer(&c))) != 0 {
		return nil
	}
	return c
}

type sessionOut struct {
	audio, render *com
	frames        uint32
	format        waveFormat
	exclusive     bool
}

func (s *sessionOut) release() {
	if s.audio != nil {
		s.audio.call(11)
	}
	s.render.release()
	s.audio.release()
}

func initClient(c *com, mode, flags, period uintptr, f *waveFormat) uint32 {
	if unsafe.Sizeof(uintptr(0)) == 4 {
		return c.call(3, mode, flags, period, 0, 0, 0, uintptr(unsafe.Pointer(f)), 0)
	}
	return c.call(3, mode, flags, period, 0, uintptr(unsafe.Pointer(f)), 0)
}

// Windows reports side or rear surround speakers depending on the
// endpoint. Only request six PCM channels for a compatible speaker mask.
func mask51(m *waveFormat) uint32 {
	if m == nil || m.Channels < 6 || m.Tag != 0xfffe || m.Size < 22 {
		return 0
	}
	for _, mask := range []uint32{0x60f, 0x3f} {
		if m.Mask&mask == mask {
			return mask
		}
	}
	return 0
}
func surroundLayout(device OutputDevice) uint32 {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if e := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); e != nil && !errors.Is(e, syscall.Errno(windows.S_FALSE)) {
		return 0
	}
	defer windows.CoUninitialize()
	d, err := selectedDevice(device)
	if err != nil {
		return 0
	}
	defer d.release()
	c := activate(d)
	if c == nil {
		return 0
	}
	defer c.release()
	var mix *waveFormat
	if c.call(8, uintptr(unsafe.Pointer(&mix))) != 0 || mix == nil {
		return 0
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(mix))
	return mask51(mix)
}
func withLayout(f waveFormat, layout uint32) waveFormat {
	if layout == 0 {
		return f
	}
	f.Mask = layout
	f.Channels = 6
	f.Align = 6 * f.Bits / 8
	f.Avg = uint32(f.Align) * f.Rate
	return f
}
func exclusiveClient(d *com, rate, depth int, layout uint32) (*com, waveFormat, string) {
	var empty waveFormat
	c := activate(d)
	if c == nil {
		return nil, empty, "设备无法独占"
	}
	for _, f := range formats(rate, depth) {
		if layout != 0 && f.Tag != 0xfffe {
			continue
		}
		f = withLayout(f, layout)
		if c.call(7, 1, uintptr(unsafe.Pointer(&f)), 0) != 0 {
			continue
		}
		hr := initClient(c, 1, 0, 600000, &f)
		// Some USB endpoints require the driver's aligned frame count.
		// GetBufferSize remains valid on this specific initialization error.
		if hr == 0x88890019 {
			var frames uint32
			if c.call(4, uintptr(unsafe.Pointer(&frames))) == 0 && frames > 0 && frames <= uint32(rate)*2 {
				duration := (uint64(frames)*10000000 + uint64(rate)/2) / uint64(rate)
				c.release()
				c = activate(d)
				if c == nil {
					return nil, empty, "独占启动失败"
				}
				hr = initClient(c, 1, 0, uintptr(duration), &f)
			}
		}
		if hr == 0 {
			return c, f, ""
		}
		c.release()
		switch hr {
		case 0x8889000a:
			return nil, empty, "设备正忙"
		case 0x8889000e:
			return nil, empty, "设备未允许独占"
		}
		c = activate(d)
		if c == nil {
			return nil, empty, "独占启动失败"
		}
	}
	c.release()
	return nil, empty, "设备不支持原始格式"
}

func newSession(d *com, rate int, exclusive bool, f *Signal) (*sessionOut, error) {
	s := &sessionOut{}
	if exclusive {
		s.audio, s.format, f.Notice = exclusiveClient(d, rate, f.Bits, f.layout)
		if s.audio != nil {
			s.exclusive = true
			f.OutputRate = rate
			f.OutputBits = int(s.format.Valid)
			f.Exclusive = true
			f.Mode = "WASAPI 独占"
		}
	}
	if s.audio == nil {
		s.audio = activate(d)
		if s.audio == nil {
			return nil, errDevice
		}
		var mix *waveFormat
		if s.audio.call(8, uintptr(unsafe.Pointer(&mix))) == 0 && mix != nil {
			f.OutputRate = int(mix.Rate)
			// Keep the existing decoder's 5.1 input. The Windows shared
			// mixer downmixes it when the new speakers are stereo.
			if f.Channels == 6 && mix.Channels <= 2 {
				f.Channels = 2
			}
			windows.CoTaskMemFree(unsafe.Pointer(mix))
		}
		s.format = withLayout(stereoFormat(rate, 32, 32, true), f.layout)
		// Shared mode can convert an unsupported native rate if exclusive
		// negotiation failed. Report the Windows mix rate, not the input.
		if initClient(s.audio, 0, 0x88080000, 600000, &s.format) != 0 {
			s.release()
			return nil, errDevice
		}
		f.Mode = "WASAPI 共享"
	}
	if s.audio.call(4, uintptr(unsafe.Pointer(&s.frames))) != 0 || s.frames == 0 || s.frames > uint32(rate)*2 ||
		s.audio.call(14, uintptr(unsafe.Pointer(&renderIID)), uintptr(unsafe.Pointer(&s.render))) != 0 || s.render == nil {
		s.release()
		return nil, errDevice
	}
	return s, nil
}

type winOutput struct {
	route                 *deviceRoute
	exclusive             bool
	sourceInfo            Signal
	source                io.Reader
	rate                  int
	volume                atomic.Uint64
	active, failed, ended atomic.Bool
	rendered              atomic.Int64
	notify                chan struct{}
	quit, done            chan struct{}
}

func (w *winOutput) wake() {
	select {
	case w.notify <- struct{}{}:
	default:
	}
}
func (w *winOutput) Play()               { w.active.Store(true); w.wake() }
func (w *winOutput) Pause()              { w.active.Store(false); w.wake() }
func (w *winOutput) SetVolume(v float64) { w.volume.Store(math.Float64bits(v)) }
func (w *winOutput) IsPlaying() bool     { return w.active.Load() && !w.ended.Load() }
func (w *winOutput) BufferedSize() int {
	if m, ok := w.source.(*metered); ok {
		return int(max(0, m.n.Load()-w.rendered.Load()))
	}
	return 0
}
func (w *winOutput) Err() error {
	if w.failed.Load() {
		return errDevice
	}
	return nil
}
func (w *winOutput) Close() error { close(w.quit); <-w.done; return nil }

func openOutput(r io.Reader, rate int, exclusive bool, f *Signal, route *deviceRoute) (output, error) {
	w := &winOutput{route: route, source: r, sourceInfo: *f, rate: rate, exclusive: exclusive, notify: make(chan struct{}, 1), quit: make(chan struct{}), done: make(chan struct{})}
	ready := make(chan error, 1)
	go func() {
		defer close(w.done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if e := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); e != nil && !errors.Is(e, syscall.Errno(windows.S_FALSE)) {
			ready <- errDevice
			return
		}
		defer windows.CoUninitialize()
		devices, e := deviceEnumerator()
		if e != nil {
			ready <- e
			return
		}
		defer devices.release()
		s, info, e := w.connect(devices.resolveEndpoint, "")
		if e != nil {
			ready <- e
			return
		}
		*f = info
		ready <- nil
		if w.run(devices.resolveEndpoint, s, info) != nil {
			w.failed.Store(true)
		}
	}()
	if e := <-ready; e != nil {
		if route.wanted().ID == "" && !exclusive && rate == sampleRate && f.Channels <= 2 {
			f.Mode = "系统共享"
			f.OutputRate = rate
			f.OutputBits = 0
			f.Exclusive = false
			return speaker(r)
		}
		return nil, e
	}
	return w, nil
}

// The reader may block on the network. Keep it off the COM render thread
// and bound read-ahead to a handful of 10 ms blocks.
func (w *winOutput) readBlocks(free <-chan []byte, data chan<- []byte, width int) {
	defer close(data)
	for {
		var b []byte
		select {
		case <-w.quit:
			return
		case b = <-free:
		}
		n, e := io.ReadFull(w.source, b[:cap(b)])
		if n >= width {
			select {
			case data <- b[:n-n%width]:
			case <-w.quit:
				return
			}
		}
		if e != nil {
			return
		}
	}
}

// 24-bit integer PCM is represented exactly by float32 at unity.
// Integer output is left-justified in the negotiated container.
func convertPCM(dst, src []byte, f waveFormat, from, to float64) {
	if f.Sub == floatGUID && from == 1 && to == 1 {
		copy(dst, src)
		return
	}
	stride := int(f.Bits) / 8
	channels := int(f.Channels)
	frames := len(src) / (4 * channels)
	for i := range frames {
		v := to
		if from != to {
			v = from + (to-from)*float64(i+1)/float64(frames)
		}
		for j := 0; j < channels; j++ {
			k := channels*i + j
			x := sample32(src[k*4:]) * v
			b := dst[k*stride:]
			if f.Sub == floatGUID {
				put32(b, x)
				continue
			}
			scale := float64(uint64(1) << (f.Valid - 1))
			value := int32(max(-scale, min(scale-1, math.Round(x*scale)))) << (32 - f.Valid)
			switch stride {
			case 2:
				binary.LittleEndian.PutUint16(b, uint16(value>>16))
			case 3:
				b[0] = byte(value >> 8)
				b[1] = byte(value >> 16)
				b[2] = byte(value >> 24)
			case 4:
				binary.LittleEndian.PutUint32(b, uint32(value))
			}
		}
	}
}
