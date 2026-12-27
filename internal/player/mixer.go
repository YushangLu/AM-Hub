package player

import (
	"io"
	"math"
)

// Immutable, published to both outputs at the cue. Positions are PCM frames
// on each device, independent of decoder read ahead and lyric time stretching.
type mixPlan struct {
	shape        blendShape
	start        int64
	length       float64
	incoming     bool
	swap, spread float64
}

func planBands(shape blendShape, start, end float64) mixPlan {
	length := max(.001, end-start)
	p := mixPlan{shape: shape, length: length * sampleRate, swap: .5 - shape.early, spread: .23}
	if shape.beat > 0 {
		// Complete the hand-off just before the next kick. Do not stack
		// two bass drums, even when both masters are heavily compressed.
		p.swap = min(.76, max(.24, (shape.pivot-start)/length))
		p.spread = min(.16, max(.045, shape.beat*.55/length))
	}
	return p
}

type bands struct{ low, mid, high float64 }

var unity = bands{1, 1, 1}

func (p *mixPlan) gains(frame int64, master float64) bands {
	x := float64(frame-p.start) / p.length
	if x <= 0 || x >= 1 {
		if (x >= 1) == p.incoming {
			return unity
		}
		return bands{}
	}
	// The incoming percussion gets space first. Let just one deck carry
	// the fundamental, and shorten the vocal overlap for two dense masters.
	s := p.shape
	body := .78
	if s.dense {
		body = .49
	}
	pivot := p.swap
	if s.beat > 0 {
		pivot -= p.spread * .51
	}
	low := min(1., max(0., .5+(x-pivot)/p.spread))
	mid := min(1., max(0., .5+(x-max(.5*body, .55-s.early))/body))
	high := min(1., x/.71)
	a, b := s.pair(mid, master)
	c, d := s.pair(high, master)
	// Constant-sum crossover is particularly important on correlated kicks.
	low *= low * (3 - 2*low)
	if p.incoming {
		return bands{low, b, d}
	}
	return bands{1 - low, a, c}
}

// First-order complementary crossovers at 185 Hz and 2.8 kHz. Their sum is
// exactly the original waveform. The two delay states are per channel, never
// shared across stereo pairs or with the LFE. No allocation on the render path.
type deckEQ struct {
	bass, body [6]float64
	last       bands
	live       bool
}

func corner(hz float64) float64 {
	k := math.Tan(math.Pi * hz / sampleRate)
	return k / (1 + k)
}

var bassK, bodyK = corner(185), corner(2800)

func (q *deckEQ) render(data []byte, frame int64, stride int, p *mixPlan, master float64) {
	if !q.live && (p == nil || p.incoming && float64(frame-p.start) >= p.length) {
		return
	}
	if !q.live {
		q.live = true
		q.last = unity
		if p.incoming {
			q.last = bands{}
		}
	}
	for len(data) >= stride {
		n := min(64, len(data)/stride)
		target := unity
		if p != nil {
			target = p.gains(frame+int64(n), master)
		} else if q.last != unity {
			// Cancelling or losing the successor releases the filter over
			// several render quanta, without a gain step.
			restore := func(x float64) float64 { return min(1., x+float64(n)/(sampleRate*.018)) }
			target = bands{restore(q.last.low), restore(q.last.mid), restore(q.last.high)}
		}
		if target == unity && q.last == unity && (p == nil || p.incoming) {
			*q = deckEQ{}
			return
		}
		g := q.last
		a := 1 / float64(n)
		dl, dm, dh := (target.low-g.low)*a, (target.mid-g.mid)*a, (target.high-g.high)*a
		for j := 0; j < n; j++ {
			g.low += dl
			g.mid += dm
			g.high += dh
			for ch := 0; ch < stride/4; ch++ {
				sample := data[ch*4:]
				x := sample32(sample)
				if !finite(x) {
					x = 0
				}
				low := q.bass[ch] + bassK*(x-q.bass[ch])
				body := q.body[ch] + bodyK*(x-q.body[ch])
				q.bass[ch] = 2*low - q.bass[ch]
				q.body[ch] = 2*body - q.body[ch]
				y := low*g.low + (body-low)*g.mid + (x-body)*g.high
				put32(sample, max(-1., min(1., y)))
			}
			data = data[stride:]
		}
		frame += int64(n)
		q.last = target
		for ch := 0; ch < stride/4; ch++ {
			if math.Abs(q.bass[ch]) < 1e-22 {
				q.bass[ch] = 0
			}
			if math.Abs(q.body[ch]) < 1e-22 {
				q.body[ch] = 0
			}
		}
	}
}

// Oto fallback uses an aligned reader. WASAPI applies the same DSP later,
// when blocks leave its prefetch queue and are submitted to the device.
type mixReader struct {
	source *metered
	eq     deckEQ
}

func (r *mixReader) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	m := r.source
	stride := m.stream.stride()
	n := len(b) / stride * stride
	if n == 0 {
		return 0, io.ErrShortBuffer
	}
	frame := m.n.Load() / int64(stride)
	n, err := io.ReadFull(m, b[:n])
	if err == io.ErrUnexpectedEOF {
		err = io.EOF
	}
	r.eq.render(b[:n], frame, stride, m.stream.plan.Load(), math.Float64frombits(m.stream.master.Load()))
	return n, err
}
