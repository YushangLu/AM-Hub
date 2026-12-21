package player

import (
	"bytes"
	"context"
	"io"
	"math"
	"os/exec"
	"testing"
	"time"
)

type spatialFixture struct{ audio []byte }

func (f spatialFixture) Open(ctx context.Context, at float64) (io.ReadCloser, float64, error) {
	return io.NopCloser(bytes.NewReader(f.audio)), at, nil
}
func (f spatialFixture) Format() (int, int, bool)   { return 48000, 0, false }
func (f spatialFixture) Spatial() (bool, bool, int) { return true, true, 768 }
func TestAtmosPCM(t *testing.T) {
	// Synthetic 5.1 E-AC-3 checks the compatible channel bed and clock only.
	// JOC detection itself is tested separately in the manifest worker.
	if _, e := exec.LookPath(tool("ffmpeg")); e != nil {
		t.Skip(e)
	}
	cmd := exec.Command(tool("ffmpeg"), "-nostdin", "-v", "error", "-f", "lavfi", "-i", "aevalsrc=0.05*sin(2*PI*320*t)|0.05*sin(2*PI*330*t)|0.05*sin(2*PI*340*t)|0.025*sin(2*PI*70*t)|0.05*sin(2*PI*350*t)|0.05*sin(2*PI*360*t):s=48000:d=4:c=5.1(side)", "-c:a", "eac3", "-b:a", "768k", "-movflags", "delay_moov+frag_keyframe+default_base_moof", "-frag_duration", "500000", "-f", "mp4", "pipe:1")
	hide(cmd)
	data, e := cmd.Output()
	if exit, ok := e.(*exec.ExitError); ok {
		t.Fatalf("%v %s", e, exit.Stderr)
	}
	if e != nil {
		t.Fatal(e)
	}
	for _, mask := range []uint32{0x60f, 0} {
		p := testPlayer(t)
		p.outputLayout = func() uint32 { return mask }
		if e := p.Stream(spatialFixture{data}, 0, 4); e != nil {
			t.Fatal(e)
		}
		s := wait(t, p, func(s State) bool { return s.Playing && s.Position > .12 })
		expected := 2
		if mask != 0 {
			expected = 6
		}
		if !s.Signal.Atmos || s.Signal.Codec != "E-AC-3" || s.Signal.Bits != 0 || s.Signal.Kbps != 768 || s.Signal.Channels != expected {
			t.Fatal(s.Signal)
		}
		p.Pause()
		time.Sleep(time.Millisecond * 50)
		p.Seek(3.2)
		p.Resume()
		s = wait(t, p, func(s State) bool { return s.Ended })
		if math.Abs(s.Duration-4) > .08 {
			t.Fatal("clock", s)
		}
		t.Log("E-AC-3 decoded, seek ok", expected, "channels")
	}
}
func TestAtmosMixClock(t *testing.T) {
	const stride = 24
	b := make([]byte, 3*sampleRate*stride)
	for i := 0; i < len(b); i += stride {
		for j := 0; j < 6; j++ {
			put32(b[i+j*4:], float64(j+1)*.04)
		}
	}
	var e envelope
	e.feedFrames(b[:17], stride)
	e.feedFrames(b[17:], stride)
	if r := e.scan(3); r.peak < .23 || r.level < .147 || r.level > .16 {
		t.Fatal("six channel analysis", r)
	}
	edited, shift := matchFrames(b, 1.03, stride)
	if len(edited)%stride != 0 || math.Abs(shift-.075) > .02 {
		t.Fatal("splicing")
	}
	for i := 0; i < len(edited); i += stride * 101 {
		for j := range 6 {
			if math.Abs(sample32(edited[i+j*4:])-float64(j+1)*.04) > .0001 {
				t.Fatal("channels were interchanged")
			}
		}
	}
	s := stream{channels: 6, intro: intro{length: float64(len(edited)) / (sampleRate * stride), shift: shift}}
	if math.Abs(s.clock(0, int64(len(edited)))-3) > 1e-5 {
		t.Fatal("timing")
	}
}
