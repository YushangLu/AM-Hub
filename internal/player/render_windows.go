//go:build windows

package player

import (
	"math"
	"time"
	"unsafe"
)

type endpointLookup func(string) (*com, string, error)

// Reuse the enumerator on the renderer's COM thread. Only open a new audio
// client if the effective endpoint changed, or if WASAPI invalidated the old one.
func (w *winOutput) connect(lookup endpointLookup, current string) (*sessionOut, Signal, error) {
	wanted := w.route.wanted().ID
	d, id, err := lookup(wanted)
	if err != nil {
		return nil, Signal{}, err
	}
	defer d.release()
	if current == id {
		return nil, Signal{}, nil
	}
	s, f, err := w.openEndpoint(d, id)
	if err == nil || id != wanted {
		return s, f, err
	}
	// An active endpoint can still be busy or impossible to initialize.
	// Preserve the preference and retry it when the device becomes available.
	fallback, fallbackID, err := lookup("")
	if err != nil {
		return nil, Signal{}, err
	}
	defer fallback.release()
	if fallbackID == id {
		return nil, Signal{}, errDevice
	}
	if fallbackID == current {
		return nil, Signal{}, nil
	}
	return w.openEndpoint(fallback, fallbackID)
}

func (w *winOutput) openEndpoint(d *com, id string) (*sessionOut, Signal, error) {
	f := w.sourceInfo
	f.Device = OutputDevice{ID: id, Name: endpointName(d)}
	s, err := newSession(d, w.rate, w.exclusive, &f)
	return s, f, err
}

// Keep just the unplayed float frames, including those submitted to WASAPI.
// The reader, timeline and EQ all survive a device switch. Only the conversion
// into the new device's sample format needs to be repeated.
type renderQueue struct {
	pcm       []byte
	submitted int
}

func (q *renderQueue) acknowledge(padding int) (int, error) {
	if padding < 0 || padding > q.submitted {
		return 0, errDevice
	}
	played := q.submitted - padding
	if played > 0 {
		copy(q.pcm, q.pcm[played:])
		q.pcm = q.pcm[:len(q.pcm)-played]
		q.submitted = padding
	}
	return played, nil
}

func (q *renderQueue) rebind(size int) {
	q.submitted = 0
	if cap(q.pcm) < size {
		next := make([]byte, len(q.pcm), size)
		copy(next, q.pcm)
		q.pcm = next
	}
}

type renderPump struct {
	renderQueue
	width        int
	free, data   chan []byte
	block        []byte
	cursor       int
	silentFrames uint32
	eof, started bool
	previous     float64
	eq           deckEQ
}

func (p *renderPump) sync(w *winOutput, s *sessionOut) error {
	var padding uint32
	if s.audio.call(6, uintptr(unsafe.Pointer(&padding))) != 0 || padding > s.frames {
		return errDevice
	}
	n, err := p.acknowledge(max(0, int(padding)-int(p.silentFrames)) * p.width)
	if n > 0 {
		w.rendered.Add(int64(n))
	}
	return err
}

func (p *renderPump) fill(size int) {
	for len(p.pcm) < size && !p.eof {
		if p.block == nil {
			select {
			case b, ok := <-p.data:
				if !ok {
					p.eof = true
					return
				}
				p.block, p.cursor = b, 0
			default:
				return
			}
		}
		n := min(size-len(p.pcm), len(p.block)-p.cursor)
		p.pcm = append(p.pcm, p.block[p.cursor:p.cursor+n]...)
		p.cursor += n
		if p.cursor == len(p.block) {
			p.free <- p.block
			p.block = nil
		}
	}
}

func (p *renderPump) step(w *winOutput, s *sessionOut) error {
	if err := p.sync(w, s); err != nil {
		return err
	}
	size := int(s.frames) * p.width
	old := len(p.pcm)
	p.fill(size)
	target := math.Float64frombits(w.volume.Load())
	if m, ok := w.source.(*metered); ok && m.stream != nil && !m.stream.exclusive && len(p.pcm) > old {
		p.eq.render(p.pcm[old:], (w.rendered.Load()+int64(old))/int64(p.width), p.width, m.stream.plan.Load(), target)
	}
	end := min(len(p.pcm), size)
	if end > p.submitted {
		var ptr *byte
		count := uintptr((end - p.submitted) / p.width)
		if s.render.call(3, count, uintptr(unsafe.Pointer(&ptr))) != 0 || ptr == nil {
			return errDevice
		}
		dest := unsafe.Slice(ptr, int(count)*int(s.format.Align))
		if p.previous < 0 {
			p.previous = target
		}
		convertPCM(dest, p.pcm[p.submitted:end], s.format, p.previous, target)
		if s.render.call(4, count, 0) != 0 {
			return errDevice
		}
		p.previous = target
		p.submitted = end
	}
	// Some exclusive drivers stop consuming a partial final device period.
	// Give them enough silence to finish it. Silence never enters the PCM
	// queue, progress clock, or a replacement endpoint.
	if s.exclusive && p.eof && p.silentFrames == 0 && p.submitted > 0 && p.submitted <= size/2 && p.submitted == len(p.pcm) {
		frames := s.frames - uint32(p.submitted/p.width)
		var ptr *byte
		if s.render.call(3, uintptr(frames), uintptr(unsafe.Pointer(&ptr))) != 0 ||
			s.render.call(4, uintptr(frames), 2) != 0 { // AUDCLNT_BUFFERFLAGS_SILENT
			return errDevice
		}
		p.silentFrames = frames
	}
	if !p.started && p.submitted > 0 {
		if s.audio.call(10) != 0 {
			return errDevice
		}
		p.started = true
	}
	if p.eof && len(p.pcm) == 0 {
		w.ended.Store(true)
	}
	return nil
}

func (w *winOutput) run(lookup endpointLookup, s *sessionOut, info Signal) error {
	p := renderPump{width: int(s.format.Channels) * 4, previous: -1, free: make(chan []byte, 9), data: make(chan []byte, 9)}
	p.rebind(int(s.frames) * p.width)
	for i := 0; i < cap(p.free); i++ {
		p.free <- make([]byte, (w.rate/100)*p.width)
	}
	go w.readBlocks(p.free, p.data, p.width)
	var tick *time.Ticker
	defer func() {
		if s != nil {
			s.release()
		}
		if tick != nil {
			tick.Stop()
		}
	}()

	var recheck bool
	var retryUntil, nextCheck time.Time
	for {
		select {
		case <-w.quit:
			return nil
		default:
		}
		// A paused or preloaded voice sleeps until a user action. Re-resolve
		// the system default before it is allowed to emit any more samples.
		if !w.active.Load() && !recheck {
			if p.started {
				s.audio.call(11)
				p.started = false
			}
			if tick != nil {
				tick.Stop()
				tick = nil
			}
			select {
			case <-w.quit:
				return nil
			case <-w.notify:
			case <-w.route.changed:
			}
			recheck = true
		}
		now := time.Now()
		if recheck || s == nil || !now.Before(nextCheck) {
			request := w.route.wanted()
			// A healthy fixed output needs no polling. In follow mode only
			// query the endpoint ID, never enumerate the device list here.
			if recheck || s == nil || request.ID != info.Device.ID {
				id := info.Device.ID
				if s == nil {
					id = ""
				}
				next, actual, err := w.connect(lookup, id)
				if next != nil {
					if s != nil {
						s.audio.call(11)
						_ = p.sync(w, s)
						s.release()
					}
					s, info = next, actual
					p.rebind(int(s.frames) * p.width)
					p.silentFrames = 0
					p.started, p.previous = false, 0
					w.route.current.Store(&actual)
				} else if err != nil && s == nil {
					// The old endpoint may disappear before its successor is
					// enabled. Keep the decoder backpressured during that gap.
					if now.After(retryUntil) {
						return errDevice
					}
					select {
					case <-w.quit:
						return nil
					case <-w.route.changed:
					case <-w.notify:
					case <-time.After(200 * time.Millisecond):
					}
					recheck = false
					continue
				}
			}
			recheck = false
			nextCheck = now.Add(600 * time.Millisecond)
		}
		if !w.active.Load() {
			continue
		}
		if tick == nil {
			tick = time.NewTicker(8 * time.Millisecond)
		}
		if err := p.step(w, s); err != nil {
			s.release()
			s = nil
			p.started = false
			if retryUntil.IsZero() {
				retryUntil = time.Now().Add(8 * time.Second)
			}
			if time.Now().After(retryUntil) {
				return err
			}
			select {
			case <-w.quit:
				return nil
			case <-w.route.changed:
			case <-time.After(80 * time.Millisecond):
			}
			continue
		}
		if w.ended.Load() {
			return nil
		}
		retryUntil = time.Time{}
		select {
		case <-w.quit:
			return nil
		case <-tick.C:
		case <-w.notify:
		case <-w.route.changed:
			recheck = true
		}
	}
}
