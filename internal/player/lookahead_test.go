package player

import (
	"bytes"
	"io"
	"math"
	"testing"
	"time"
)

func TestTailPassthrough(t *testing.T) {
	// Decoder duration metadata can be short. Exhausting the bounded lookahead
	// must not cut or replay a frame.
	src := bytes.Repeat([]byte{0, 0, 0, 0x3d, 0, 0, 0, 0xbd}, tailLimit/frameBytes+913)
	var b tailBuffer
	b.start(bytes.NewReader(src), 5)
	got, err := io.ReadAll(&b)
	if err != nil || !bytes.Equal(got, src) {
		t.Fatal("PCM changed at boundary", len(got), err)
	}
}
func TestTailStall(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	var b tailBuffer
	b.start(r, 8)
	block := make([]byte, frameBytes*480)
	done := make(chan error, 1)
	go func() { _, e := io.ReadFull(&b, block); done <- e }()
	if _, err := w.Write(make([]byte, len(block))); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("lookahead stalled playback")
	}
	w.Close()
	if _, err := io.ReadAll(&b); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.summary(22); ok {
		t.Fatal("unreliable duration should not be used")
	}
}

func TestTailPlanning(t *testing.T) {
	// Decaying reverb into a quiet but nonzero noise floor. A threshold that
	// searches only for zero samples leaves a long hole between tracks.
	pcm := make([]byte, bytesPerSecond*11)
	for i := 0; i < len(pcm)/8; i++ {
		t := float64(i) / sampleRate
		v := .0006 + .32*math.Exp(-2*max(t-3, 0))
		put32(pcm[i*8:], v)
		put32(pcm[i*8+4:], -v)
	}
	var tail tailBuffer
	tail.start(bytes.NewReader(pcm), 169)
	if _, err := io.Copy(io.Discard, &tail); err != nil {
		t.Fatal(err)
	}
	out, ok := tail.summary(180)
	if !ok || out.gap < 4.9 {
		t.Fatalf("quiet outro missed: %+v", out)
	}
	var head envelope
	head.feed(drums(.5, 2.26))
	in := head.scan(7)
	c := planCue(out, in, 180)
	if c.at > 171.7 || c.skip < 2.2 || c.skip > 2.26 || c.until > 175.1 || c.at >= c.until {
		t.Fatal(c)
	}
	// A late return of music after a quiet section is not an outro.
	tail.env.feed(drums(.5, .25)[0:bytesPerSecond])
	if r := tail.env.scan(181); r.gap > .2 {
		t.Fatal("discarded last phrase", r.gap)
	}
}
func TestBlendEnvelope(t *testing.T) {
	for _, s := range []blendShape{
		{peakOut: 1, peakIn: 1}, {peakOut: .92, peakIn: 1, early: .185}, {peakOut: 1, peakIn: .8, trimIn: .185}, {peakIn: 1, peakOut: 1, trimOut: .125},
	} {
		for _, master := range []float64{0, .2, .9, 1} {
			prevA, prevB := 1., 0.
			for i := 0; i <= 1000; i++ {
				a, b := s.pair(float64(i)/1000, master)
				if a < 0 || b < 0 || a > 1 || b > 1 || math.Abs(a-prevA) > .004 || math.Abs(b-prevB) > .004 || master*(s.peakOut*a+s.peakIn*b) > 1.000001 {
					t.Fatal("gain or headroom", i, a, b)
				}
				if i == 0 && (a != 1 || b != 0) || i == 1000 && (a != 0 || b != 1) {
					t.Fatal("bad endpoint")
				}
				prevA, prevB = a, b
			}
		}
	}
}
func TestBlendStretchClock(t *testing.T) {
	for _, shift := range []float64{-.23, .23} {
		s := stream{intro: intro{cue: cue{skip: .6}, length: 6, shift: shift, fade: 4}}
		var p Player
		p.state.Position = s.clock(.6, int64(bytesPerSecond*2))
		v, _ := p.gain(&s)
		if math.Abs(v-gain(.5)) > 1e-6 {
			t.Fatal("fade followed lyric clock")
		}
	}
}
