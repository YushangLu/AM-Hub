package player

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"path/filepath"
	"strings"
)

// A transition belongs to one outgoing decoder and exactly one successor.
// Its clock is rendered PCM, independent of UI frame rate and wall time.
type Transition struct {
	next                                     *Player
	warm                                     chan struct{}
	window                                   envelope
	measure                                  chan rhythm
	duration                                 float64
	warming, measured, approaching, launched bool
	start, end                               float64
	shape                                    blendShape
}

type intro struct {
	cue                 cue
	shift, length, fade float64
	holding             bool
}

func (p *Player) Arm(next *Player) *Transition {
	p.mu.Lock()
	defer p.mu.Unlock()
	if next == nil || next == p || p.active == nil || p.active.exclusive || p.active.to != nil || p.state.Duration < 12 {
		return nil
	}
	j := &Transition{next: next, warm: make(chan struct{}), measure: make(chan rhythm, 1), duration: p.state.Duration}
	p.active.to = j
	return j
}
func (j *Transition) Warm() <-chan struct{} { return j.warm }

func (p *Player) Detach() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.active != nil {
		p.active.to = nil
		p.active.plan.Store(nil)
		p.active.watch.Store(nil)
		p.notify()
	}
	p.state.Mixing = false
	p.state.Handoff = false
}

func (j *Transition) Prepare(path string, live Source, duration float64) error {
	if !finite(duration) || duration < 12 {
		return errors.New("音轨过短")
	}
	if live == nil {
		if path == "" || strings.Contains(path, "://") || strings.ContainsRune(path, 0) {
			return errors.New("无效文件")
		}
		var err error
		path, err = filepath.Abs(path)
		if err != nil {
			return err
		}
	}
	p := j.next
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.active != nil {
		return errors.New("播放器不可用")
	}
	p.source, p.live = path, live
	p.begin(0, duration, false, j)
	return nil
}

// Read at most seven seconds from the private decoder. There is no device
// playback until the current track reaches its cue and releases this voice.
func (s *stream) prime(ctx context.Context, src io.Reader) (io.Reader, float64, error) {
	stride := s.stride()
	b := make([]byte, analysisBlocks*blockFrames*stride)
	if _, err := io.ReadFull(src, b); err != nil {
		return nil, 0, err
	}
	var a envelope
	a.feedFrames(b, stride)
	in := a.scan(float64(len(b)) / float64(sampleRate*stride))
	var out rhythm
	select {
	case out = <-s.from.measure:
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	}
	c := planCue(out, in, s.from.duration)
	skip := int(math.Round(c.skip*sampleRate)) * stride
	b, shift := matchFrames(b[skip:], c.rate, stride)
	s.intro = intro{cue: c, shift: shift, length: float64(len(b)) / float64(sampleRate*stride), holding: true}
	return io.MultiReader(bytes.NewReader(b), src), c.skip, nil
}

func (p *Player) awaitCue(ctx context.Context, s *stream) bool {
	p.mu.Lock()
	if p.active != s {
		p.mu.Unlock()
		return false
	}
	p.state.Primed = true
	p.state.Loading = false
	p.mu.Unlock()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-s.wake:
			p.mu.Lock()
			ready := !s.intro.holding && p.active == s
			p.mu.Unlock()
			if ready {
				return true
			}
		}
	}
}

func (s *stream) clock(start float64, n int64) float64 {
	rate := s.rate
	if rate <= 0 {
		rate = sampleRate
	}
	t := float64(max(0, n)) / float64(rate*s.stride())
	if s.intro.length > 0 {
		t += s.intro.shift * min(1, t/s.intro.length)
	}
	return start + t
}

// The outgoing player is always locked first. A successor has no outgoing
// link until it is promoted, so there is no reverse lock acquisition.
func (p *Player) updateTransition(s *stream, buffered int, rendered int64) {
	j := s.to
	if j == nil {
		return
	}
	pos := p.state.Position
	left := j.duration - pos
	if left > 22 {
		return
	}
	if !j.warming {
		j.warming = true
		s.watch.Store(&j.window)
		close(j.warm)
	}
	if left > 12 {
		return
	}
	if !j.measured {
		if s.tail.Load() == nil {
			s.tail.Store(&tailBuffer{})
		}
		if left > 9.6 {
			return
		}
		out, complete := s.tail.Load().summary(j.duration)
		if !complete {
			if left > 7 {
				return
			}
			// A slow network must not delay the mix. Estimate the beat grid
			// from playback, but never infer end silence from a partial window.
			out = j.window.scan(pos + float64(buffered)/float64(sampleRate*s.stride()))
			out.gap = 0
		}
		j.measured = true
		s.watch.Store(nil)
		j.measure <- out
	}
	next := j.next
	next.mu.Lock()
	defer next.mu.Unlock()
	if j.launched {
		if next.state.Error != "" || next.state.Ended {
			s.plan.Store(nil)
			p.state.Mixing = false
			p.state.Handoff = false
			s.to = nil
		} else if pos >= j.end && next.state.Playing {
			p.state.Handoff = true
		}
		return
	}
	if !next.state.Primed || next.active == nil || left < .35 {
		return
	}
	a := &next.active.intro
	if pos < a.cue.at {
		j.approaching = a.cue.at-pos < .22
		return
	}
	j.launched = true
	j.start = pos
	j.end = max(pos+min(.55, left*.85), a.cue.until)
	j.end = min(j.end, j.duration-min(.06, left*.1))
	j.shape = a.cue.shape
	outPlan := planBands(j.shape, j.start, j.end)
	inPlan := outPlan
	outPlan.start = rendered
	inPlan.incoming = true
	s.plan.Store(&outPlan)
	next.active.plan.Store(&inPlan)
	a.fade = j.end - j.start
	a.holding = false
	next.state.Primed = false
	next.state.Loading = true
	p.state.Mixing = true
	next.notify()
}

// Broadband estimate for the visualizer and the faster transport tick.
// The audible handoff runs per band at device submission, in PCM frames.
func (p *Player) gain(s *stream) (float64, bool) {
	if j := s.to; j != nil && j.launched {
		x := (p.state.Position - j.start) / (j.end - j.start)
		v, _ := j.shape.pair(x, volumeGain(p.volume))
		return v, true
	}
	if a := s.intro; a.fade > 0 {
		elapsed := p.state.Position - a.cue.skip
		if a.length > 0 {
			if elapsed < a.length+a.shift {
				elapsed /= 1 + a.shift/a.length
			} else {
				elapsed -= a.shift
			}
		}
		if elapsed < a.fade {
			_, v := a.cue.shape.pair(elapsed/a.fade, volumeGain(p.volume))
			return v, true
		}
	}
	return 1, s.to != nil && s.to.approaching
}

func (p *Player) FullGain() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.active != nil {
		p.active.intro.fade = 0
		p.active.plan.Store(nil)
		p.notify()
	}
}
