package player

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestNativeRateDecoder(t *testing.T) {
	if !ExclusiveAvailable {
		t.Skip("native output unavailable")
	}
	for _, rate := range []int{44100, 48000, 96000, 192000} {
		file := filepath.Join(t.TempDir(), "generated.m4a")
		cmd := exec.Command(tool("ffmpeg"), "-nostdin", "-v", "error", "-f", "lavfi", "-i", fmt.Sprintf("anullsrc=r=%d:cl=stereo", rate), "-t", "1", "-c:a", "alac", "-sample_fmt", "s32p", file)
		hide(cmd)
		if e := cmd.Run(); e != nil {
			t.Fatal(e)
		}
		p := testPlayer(t)
		p.SetExclusive(true)
		var samples int
		p.makeOutput = func(r io.Reader) (output, error) {
			m := r.(*metered)
			if !m.stream.exclusive || m.stream.rate != rate {
				return nil, fmt.Errorf("incorrect native rate %d", m.stream.rate)
			}
			samples = m.stream.rate
			return &discardSink{reader: r}, nil
		}
		if e := p.Play(file, 0, 60); e != nil {
			t.Fatal(e)
		}
		if p.Arm(New()) != nil {
			t.Fatal("exclusive mode permitted a mix")
		}
		state := wait(t, p, func(s State) bool { return s.Ended })
		if math.Abs(state.Position-1) > .005 || state.Signal.Rate != rate || samples != rate || state.Signal.Bits != 24 || state.Signal.Codec != "ALAC" {
			t.Fatalf("decoded %+v", state)
		}
		t.Logf("24 bit ALAC, %d Hz -> %d Hz, %.3f s", rate, samples, state.Position)
	}
}
func TestSignalParser(t *testing.T) {
	var a audioInfo
	for _, s := range []string{"  Stream #0:0(eng): Au", "dio: alac (alac / 0x63616C61), 44100 Hz, stereo, s32p (24 bit), 1 kb/s\n", "Output #0, wav, to pipe:1:\n Stream #0:0: Audio: pcm_f32le, 48000 Hz, stereo\n"} {
		a.Write([]byte(s))
	}
	var f Signal
	a.fill(&f)
	if f.Rate != 44100 || f.Bits != 24 || f.Codec != "ALAC" {
		t.Fatal(f)
	}
	for _, s := range []string{"", "RIFF0000WAVEdata0000", "RIFF0000WAVEfmt 9999", "XXXX0000WAVE"} {
		if _, err := readWave(bytes.NewBufferString(s)); err == nil {
			t.Fatal("unvalidated PCM")
		}
	}
}
