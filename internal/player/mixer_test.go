package player

import (
	"bytes"
	"math"
	"testing"
)

func TestBandHandoff(t *testing.T) {
	p := planBands(blendShape{beat: .5, pivot: 2, dense: true}, 0, 4)
	// Measure the output PCM, not just the shape controls. Low and high
	// are intentionally on different channels to catch filter state leaks.
	for _, stride := range []int{8, 24} {
		for _, incoming := range []bool{true, false} {
			p.incoming = incoming
			var eq deckEQ
			var early, late [2]float64
			buf := make([]byte, blockFrames*stride)
			for block := range 420 {
				for j := range blockFrames {
					t := float64(block*blockFrames+j) / sampleRate
					put32(buf[j*stride:], .35*math.Sin(2*math.Pi*50*t))
					put32(buf[j*stride+4:], .35*math.Sin(2*math.Pi*9000*t))
				}
				eq.render(buf, int64(block*blockFrames), stride, &p, 1)
				for j := range blockFrames {
					for ch := range stride / 4 {
						v := sample32(buf[j*stride+ch*4:])
						if !finite(v) || math.Abs(v) > 1 || ch > 1 && v != 0 {
							t.Fatalf("channel leak %d: %f", ch, v)
						}
						if ch > 1 {
							continue
						}
						if block >= 112 && block < 124 {
							early[ch] += v * v
						}
						if block >= 268 && block < 280 {
							late[ch] += v * v
						}
						if !incoming && block > 400 && v != 0 {
							t.Fatal("outgoing leak")
						}
						if incoming && block >= 402 {
							hz := []float64{50, 9000}[ch]
							want := .35 * math.Sin(2*math.Pi*hz*float64(block*blockFrames+j)/sampleRate)
							if math.Abs(want-v) > 1e-6 {
								t.Fatal("intro did not return to unity")
							}
						}
					}
				}
			}
			clean := .35 * .35 * blockFrames * 12 / 2
			for j := 0; j < 2; j++ {
				early[j] = math.Sqrt(early[j] / clean)
				late[j] = math.Sqrt(late[j] / clean)
			}
			t.Logf("%dch incoming=%t, early bass/treble %.3f/%.3f, late %.3f/%.3f", stride/4, incoming, early[0], early[1], late[0], late[1])
			if incoming && (early[0] > .12 || early[1] < .49 || late[0] < .94 || late[1] < .95) ||
				!incoming && (early[0] < .94 || late[0] > .22 || late[1] > .21) {
				t.Fatal("expected frequency-selective exchange")
			}
		}
	}
}

func TestBandCancel(t *testing.T) {
	p := planBands(blendShape{}, 0, 4)
	var eq deckEQ
	b := toneBlocks(48000, 8, 0, 4, 84)
	ref := bytes.Clone(b)
	eq.render(b[:blockFrames*8], sampleRate*3, 8, &p, 1)
	eq.render(b[blockFrames*8:], sampleRate*3+blockFrames, 8, nil, 1)
	if !bytes.Equal(b[blockFrames*8*3:], ref[blockFrames*8*3:]) || eq.live {
		t.Fatal("gain did not recover on detach")
	}
}

func TestBeatGroupsAndTempo(t *testing.T) {
	// Fractional beat length with an accent on every fourth onset.
	const period = 60. / 123
	pcm := drums(period, .1)
	for j := range len(pcm) / frameBytes {
		beat := int(math.Floor((float64(j)/sampleRate - .1) / period))
		if beat%4 != 0 {
			for _, ch := range []int{0, 4} {
				b := pcm[j*frameBytes+ch:]
				put32(b, sample32(b)*.59)
			}
		}
	}
	var e envelope
	e.feed(pcm)
	r := e.scan(7)
	t.Logf("estimated %.2f BPM; accent %.3f", 60/r.period, r.accent)
	if !r.bar || math.Abs(period-r.period) > .004 {
		t.Fatalf("grid %+v", r)
	}
	out := r
	out.phase += 170.4
	out.accent += 170.4
	c := planCue(out, r, 180)
	if d := math.Remainder(c.at+r.accent-c.skip-out.accent, 4*period); math.Abs(d) > .04 || c.shape.beat == 0 {
		t.Fatal("lost bar phase", d, c)
	}
	r.period = .40
	out.period = .8
	c = planCue(out, r, 180)
	if c.rate != 1 || c.shape.beat == 0 {
		t.Fatal("half-time interpretation", c)
	}
	r.period = .61
	if c = planCue(out, r, 180); c.rate != 1 || c.shape.beat != 0 {
		t.Fatal("forced tempo", c)
	}
}
func BenchmarkBandMix(b *testing.B) {
	src := toneBlocks(48000, 8, 0, 1, 100)
	buf := bytes.Clone(src)
	plan := planBands(blendShape{beat: .5, pivot: 2}, 0, 4)
	var eq deckEQ
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		copy(buf, src)
		eq.render(buf, int64(i%400)*blockFrames, 8, &plan, .8)
	}
}
