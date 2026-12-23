package player

import (
	"bytes"
	"math"
	"testing"
)

func toneBlocks(rate, width, start, end, hz int) []byte {
	buf := make([]byte, end*(rate/100)*width)
	for i := start * (rate / 100); i < len(buf)/width; i++ {
		for j := 0; j < width; j += 4 {
			v := .38 * math.Sin(2*math.Pi*float64(hz*i)/float64(rate))
			if j == 4 {
				v = -v
			}
			put32(buf[i*width+j:], v)
		}
	}
	return buf
}
func TestLevelMeter(t *testing.T) {
	for _, rate := range []int{44100, 48000, 96000, 192000} {
		for _, width := range []int{8, 24} {
			size := rate / 100 * width
			pcm := toneBlocks(rate, width, 6, 30, 82)
			var m levelMeter
			m.feed(pcm, 0, rate, width)
			if m.at(int64(6*size), rate, width) != (Levels{}) {
				t.Fatal("prebuffer moved before speaker")
			}
			l := m.at(int64(7*size), rate, width)
			if l.Attack < .8 || l.Bass < .8 || l.Treble > .15 {
				t.Fatalf("low attack %d %d: %+v", rate, width, l)
			}
			var fragments levelMeter
			for off := 3; off < len(pcm); {
				n := min(139, len(pcm)-off)
				fragments.feed(pcm[off:off+n], int64(off), rate, width)
				off += n
			}
			for i := 6; i <= 30; i++ {
				if a, b := m.at(int64(i*size), rate, width), fragments.at(int64(i*size), rate, width); a != b {
					t.Fatalf("partial PCM %d/%d: %+v vs %+v", rate, i, a, b)
				}
			}
			m.feed(toneBlocks(rate, width, 0, 24, 9700), int64(len(pcm)), rate, width)
			l = m.at(int64(54*size), rate, width)
			if l.Treble < .7 || l.Bass > .15 {
				t.Fatalf("highs: %+v", l)
			}
			m.feed(make([]byte, 150*size), int64(54*size), rate, width)
			if m.at(int64(204*size), rate, width) != (Levels{}) || m.at(int64(30*size), rate, width) != (Levels{}) {
				t.Fatal("stale level")
			}
		}
	}
}
func TestLevelMeterOptIn(t *testing.T) {
	b := toneBlocks(48000, 8, 0, 16, 120)
	out := make([]byte, len(b))
	p := New()
	s := &stream{rate: 48000}
	p.active = s
	if s.meter.Load() != nil {
		t.Fatal("background meter")
	}
	p.Visualize(true)
	m := metered{stream: s, source: bytes.NewReader(b)}
	if n, e := m.Read(out); n != len(b) || e != nil || !bytes.Equal(out, b) {
		t.Fatal("changed PCM")
	}
	if s.meter.Load().at(m.n.Load(), 48000, 8).Bass < .7 {
		t.Fatal("no signal")
	}
	p.Visualize(false)
	if s.meter.Load() != nil {
		t.Fatal("didn't release meter")
	}
}
func BenchmarkLevelMeter(b *testing.B) {
	var m levelMeter
	pcm := toneBlocks(48000, 8, 0, 1, 120)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		m.feed(pcm, int64(i*len(pcm)), 48000, 8)
		m.at(int64(i+1)*int64(len(pcm)), 48000, 8)
	}
}
