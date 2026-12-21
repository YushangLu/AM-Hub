package player

import (
	"bytes"
	"context"
	"io"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func drums(period, lead float64) []byte {
	b := make([]byte, introBytes)
	for i := 0; i < len(b)/frameBytes; i++ {
		t := float64(i) / sampleRate
		if t < lead {
			continue
		}
		phase := math.Mod(t-lead+1e-8, period)
		z := .08 * math.Sin(t*2*math.Pi*440)
		if phase < .06 {
			z += .54 * math.Sin(t*2*math.Pi*100)
		}
		put32(b[i*8:], z)
		put32(b[i*8+4:], z*.87)
	}
	return b
}

func TestRhythmAndAlignment(t *testing.T) {
	var a, b envelope
	beat := drums(.50, .12)
	for len(beat) > 0 {
		n := min(len(beat), 8177)
		a.feed(beat[:n])
		beat = beat[n:]
	}
	introPCM := drums(.52, .35)
	b.feed(introPCM)
	out, in := a.scan(173), b.scan(7)
	c := planCue(out, in, 180)
	if math.Abs(out.period-.5) > .003 || math.Abs(in.period-.52) > .003 || math.Abs(c.rate-1.04) > .005 || c.skip < .30 || c.skip > .36 {
		t.Fatalf("incorrect grids %+v + %+v, %+v", out, in, c)
	}
	if d := math.Remainder(c.at+(in.phase-c.skip)/c.rate-out.phase, out.period); math.Abs(d) > .002 || math.Abs(176-c.at) > .26 {
		t.Fatalf("phase drift %.5f", d)
	}
	for _, rate := range []float64{.95, c.rate} {
		edited, shift := matchIntro(introPCM, rate)
		if !bytes.Equal(edited[len(edited)-4096:], introPCM[len(introPCM)-4096:]) || math.Abs(shift-(rate-1)*6.5) > .045 {
			t.Fatalf("bad splice rate %.3f, shift %.3f", rate, shift)
		}
		var result envelope
		result.feed(edited[:4*bytesPerSecond])
		if r := result.scan(4); math.Abs(r.period-in.period/rate) > .013 {
			t.Fatalf("tempo %.3f got %+v", rate, r)
		}
		if !bytes.Equal(edited[:128], introPCM[:128]) {
			t.Fatal("attack damaged")
		}
		s := stream{intro: intro{length: float64(len(edited)) / bytesPerSecond, shift: shift}}
		if math.Abs(s.clock(0, int64(len(edited))+bytesPerSecond)-8) > .00001 {
			t.Fatal("lyric clock drifted")
		}
	}
	far := in
	far.period = .76
	quick := planCue(out, far, 180)
	if quick.rate != 1 || quick.at <= c.at {
		t.Fatal("forced incompatible beats")
	}
	quiet := planCue(rhythm{}, rhythm{}, 180)
	if quiet.at >= quick.at {
		t.Fatal("fixed crossfade")
	}
	for i := 0; i <= 100; i++ {
		x := float64(i) / 100
		if a, b := gain(x), gain(1-x); a*a+b*b < .78 || a*a+b*b > 1.0001 {
			t.Fatal("loudness", x, a, b)
		}
	}
	t.Logf("grids %.3f / %.3f s, cue %.3f s, introPCM %.2fx, silence %.3fs", out.period, in.period, c.at, c.rate, c.skip)
}

type fragmentSource []byte

func (f fragmentSource) Open(ctx context.Context, sec float64) (io.ReadCloser, float64, error) {
	return io.NopCloser(bytes.NewReader(f)), 0, nil
}

func audioFixture(t *testing.T) (string, fragmentSource) {
	t.Helper()
	if _, err := exec.LookPath(tool("ffmpeg")); err != nil {
		t.Skip(err)
	}
	file := filepath.Join(t.TempDir(), "mix.m4a")
	cmd := exec.Command(tool("ffmpeg"), "-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=330:duration=13", "-vn", "-ar", "48000", "-ac", "2", "-c:a", "aac", "-movflags", "empty_moov+frag_keyframe+default_base_moof", "-frag_duration", "500000", "-f", "mp4", "pipe:1")
	hide(cmd)
	mp4, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command(tool("ffmpeg"), "-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", "sine=frequency=222:duration=13", "-c:a", "alac", file)
	hide(cmd)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return file, mp4
}

func TestAutoMixDecoder(t *testing.T) {
	file, mp4 := audioFixture(t)
	current, next := testPlayer(t), testPlayer(t)
	if err := current.Play(file, 4, 13); err != nil {
		t.Fatal(err)
	}
	link := current.Arm(next)
	if link == nil {
		t.Fatal("arm")
	}
	select {
	case <-link.Warm():
	case <-time.After(4 * time.Second):
		t.Fatal("warmup")
	}
	if err := link.Prepare("", mp4, 13); err != nil {
		t.Fatal(err)
	}
	wait(t, next, func(s State) bool { return s.Primed })
	current.Pause()
	time.Sleep(100 * time.Millisecond)
	if s := next.State(); s.Position != 0 || s.Playing || !s.Primed {
		t.Fatal("prefetch played early", s)
	}
	current.Resume()
	wait(t, current, func(s State) bool { return s.Mixing })
	wait(t, next, func(s State) bool { return s.Playing && s.Position > .15 })
	if s := current.State(); !s.Playing || !s.Mixing {
		t.Fatal("no overlap", s)
	}
	current.Pause()
	next.Pause()
	a, b := current.State(), next.State()
	time.Sleep(time.Millisecond * 100)
	if a != current.State() || b != next.State() {
		t.Fatal("advanced while paused")
	}
	current.Resume()
	next.Resume()
	wait(t, current, func(s State) bool { return s.Ended })
	s := next.State()
	if !s.Playing || s.Position < 1 || s.Position > 6 {
		t.Fatal("successor did not continue", s)
	}
	t.Logf("local ALAC to fragmented AAC, incoming position at handoff %.3f", s.Position)
}

func TestAutoMixDetach(t *testing.T) {
	file, _ := audioFixture(t)
	current, next := testPlayer(t), testPlayer(t)
	if err := current.Play(file, 5, 13); err != nil {
		t.Fatal(err)
	}
	j := current.Arm(next)
	if err := j.Prepare(file, nil, 13); err != nil {
		t.Fatal(err)
	}
	wait(t, next, func(s State) bool { return s.Primed })
	current.Detach()
	next.Close()
	current.Seek(12.25)
	s := wait(t, current, func(s State) bool { return s.Ended })
	if s.Mixing || next.State() != (State{}) {
		t.Fatal("stale fade after seek")
	}
}
