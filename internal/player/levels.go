package player

import (
	"math"
	"sync/atomic"
)

// Levels describes the sound at the output playhead, before the user's
// volume control. The visualizer doesn't change audio, seek or decode again.
type Levels struct {
	Energy, Bass, Treble, Attack, Kick float64
}

// Only the PCM reader writes the filters. Each 10 ms window is published in
// a single word. The output clock can sample it without blocking either thread.
type levelMeter struct {
	slots                             [128]atomic.Uint64
	partial                           [24]byte
	used                              int
	next                              int64
	low, smooth                       [6]float64
	power, bass, treble               float64
	peak, prior, priorBass, priorHigh float64
	bassFloor                         float64
}

func (p *Player) Visualize(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.visual == on {
		return
	}
	p.visual = on
	if p.active != nil {
		if on {
			p.active.meter.Store(new(levelMeter))
		} else {
			p.active.meter.Store(nil)
		}
	}
	if !on {
		p.state.Levels = Levels{}
	}
}

// A newly attached reader may start partway through a sample or a window.
// Keep the absolute frame index, including partial reads from the decoder.
func (m *levelMeter) feed(data []byte, offset int64, rate, stride int) {
	if len(data) == 0 {
		return
	}
	if m.next != offset {
		m.used = 0
		m.next = offset + (int64(stride)-offset%int64(stride))%int64(stride)
	}
	if m.next > offset {
		skip := min(len(data), int(m.next-offset))
		data = data[skip:]
		offset += int64(skip)
	}
	if len(data) == 0 {
		return
	}
	frame := (offset - int64(m.used)) / int64(stride)
	m.next = offset + int64(len(data))
	window := max(1, rate/100)
	remain := window - int(frame%int64(window))
	// One-pole filters follow the actual output sample rate, including exclusive playback.
	lowK := 1 - math.Exp(-2*math.Pi*155/float64(rate))
	highK := 1 - math.Exp(-2*math.Pi*2700/float64(rate))
	for len(data) > 0 {
		var f []byte
		if m.used != 0 || len(data) < stride {
			n := copy(m.partial[m.used:stride], data)
			m.used += n
			data = data[n:]
			if m.used < stride {
				return
			}
			m.used = 0
			f = m.partial[:stride]
		} else {
			f, data = data[:stride], data[stride:]
		}
		for i := 0; i < stride/4; i++ {
			v := sample32(f[i*4:])
			if !finite(v) {
				v = 0
			}
			m.low[i] += lowK * (v - m.low[i])
			m.smooth[i] += highK * (v - m.smooth[i])
			hi := v - m.smooth[i]
			m.power += v * v
			m.bass += m.low[i] * m.low[i]
			m.treble += hi * hi
		}
		frame++
		remain--
		if remain == 0 {
			m.publish(frame/int64(window), float64(window*(stride/4)))
			remain = window
		}
	}
}

func (m *levelMeter) publish(id int64, samples float64) {
	energy, bass, high := math.Sqrt(m.power/samples), math.Sqrt(m.bass/samples), math.Sqrt(m.treble/samples)
	m.power, m.bass, m.treble = 0, 0, 0
	// Slow gain recovery keeps quiet recordings lively without amplifying silence.
	m.peak = max(.035, m.peak*.995, energy)
	attack := max(0., energy-m.prior, (bass-m.priorBass)*1.45, (high-m.priorHigh)*2.1)
	// Distinguish a low-end onset from short high-frequency transients.
	// A slower baseline lets a kick spanning multiple windows register once.
	kick := max(0., bass-m.bassFloor) * 2.15
	m.bassFloor += .18 * (bass - m.bassFloor)
	m.prior, m.priorBass, m.priorHigh = energy, bass, high
	q := func(v float64) uint64 { return uint64(255*min(1., v/m.peak) + .5) }
	word := uint64(id)<<40 | q(kick)<<32 | q(energy)<<24 | q(bass*1.2)<<16 | q(high*2.1)<<8 | q(attack*2.25)
	m.slots[id%int64(len(m.slots))].Store(word)
}

// Sample completed blocks only. Include short peaks between two display
// updates, with a fast attack and a short decaying tail.
func (m *levelMeter) at(rendered int64, rate, stride int) Levels {
	var l Levels
	id := rendered / int64(stride*max(1, rate/100))
	decay := 1.
	for i := int64(0); i < 12 && id > i; i++ {
		v := m.slots[(id-i)%int64(len(m.slots))].Load()
		if v>>40 == uint64(id-i)&0xffffff {
			l.Kick = max(l.Kick, float64(byte(v>>32))*decay/255)
			l.Energy = max(l.Energy, float64(byte(v>>24))*decay/255)
			l.Bass = max(l.Bass, float64(byte(v>>16))*decay/255)
			l.Treble = max(l.Treble, float64(byte(v>>8))*decay/255)
			l.Attack = max(l.Attack, float64(byte(v))*decay/255)
		}
		if i >= 2 {
			decay *= .78
		}
	}
	return l
}

func (l Levels) Mix(other Levels, gain float64) Levels {
	add := func(a, b float64) float64 { return min(1., a+gain*b) }
	return Levels{add(l.Energy, other.Energy), add(l.Bass, other.Bass), add(l.Treble, other.Treble), add(l.Attack, other.Attack), add(l.Kick, other.Kick)}
}
