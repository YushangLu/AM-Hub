package player

import (
	"context"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/YushangLu/AM-Hub/internal/model"
)

// A deterministic sink exercises the actual decoder and never opens speakers.
type discardSink struct {
	reader io.Reader
	active bool
	volume float64
}

func (d *discardSink) Pause()              { d.active = false }
func (d *discardSink) Play()               { d.active = true }
func (d *discardSink) SetVolume(v float64) { d.volume = v }
func (d *discardSink) BufferedSize() int   { return 0 }
func (d *discardSink) Err() error          { return nil }
func (d *discardSink) Close() error        { return nil }
func (d *discardSink) IsPlaying() bool {
	if !d.active {
		return false
	}
	_, err := io.CopyN(io.Discard, d.reader, bytesPerSecond/10)
	return err == nil
}
func testPlayer(t *testing.T) *Player {
	t.Helper()
	p := New()
	p.makeOutput = func(r io.Reader) (output, error) { return &discardSink{reader: r}, nil }
	t.Cleanup(p.Close)
	return p
}
func sample(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool(name)); err != nil {
			t.Skip("missing " + name)
		}
	}
	path := filepath.Join(t.TempDir(), "夜曲 01.m4a")
	cmd := exec.Command(tool("ffmpeg"), "-nostdin", "-v", "error", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo", "-t", "2", "-metadata", "artist=样例", "-metadata", "title=测试", "-metadata", "album=专辑", "-metadata", "track=3/11", "-metadata", "disc=2/3", "-c:a", "alac", "-sample_fmt", "s32p", path)
	hide(cmd)
	if result, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate ALAC: %v %s", err, result)
	}
	return path
}
func wait(t *testing.T, p *Player, fn func(State) bool) State {
	t.Helper()
	until := time.Now().Add(8 * time.Second)
	for time.Now().Before(until) {
		s := p.State()
		if fn(s) {
			return s
		}
		if s.Error != "" {
			t.Fatalf("unexpected error: %s", s.Error)
		}
		time.Sleep(8 * time.Millisecond)
	}
	t.Fatalf("timeout %+v", p.State())
	return State{}
}
func TestInspect24(t *testing.T) {
	path := sample(t)
	track, err := Inspect(path)
	if err != nil {
		t.Fatal(err)
	}
	if track.Title != "测试" || track.Artist != "样例" || track.Album != "专辑" || track.Number != 3 || track.Disc != 2 || track.Quality != "alac" || !strings.Contains(track.Info, "24 位 · 44.1 kHz") || math.Abs(track.Seconds-2) > .01 || track.ID == "" {
		t.Fatalf("wrong tags %+v", track)
	}
	if _, err := Inspect(path + ".missing"); err == nil {
		t.Error("missing file accepted")
	}
}
func TestSystemAudio(t *testing.T) {
	if os.Getenv("MUSICDL_TEST_OUTPUT") != "1" {
		t.Skip("optional device test using generated silence")
	}
	path := sample(t)
	p := New()
	defer p.Close()
	p.SetVolume(0)
	if err := p.Play(path, 0, 2); err != nil {
		t.Fatal(err)
	}
	playing := wait(t, p, func(s State) bool { return s.Playing && s.Position > 0.16 })
	t.Logf("shared device %+v", playing.Signal)
	if playing.Signal.Exclusive || playing.Signal.OutputRate == 0 || playing.Signal.Rate != 44100 {
		t.Fatal(playing.Signal)
	}
	p.Pause()
	p.Seek(1)
	p.Resume()
	s := wait(t, p, func(s State) bool { return s.Ended })
	if math.Abs(s.Position-2) > .03 {
		t.Fatal(s)
	}
	t.Logf("device rendered generated silence through %.2fs", s.Position)
}
func TestPlayback(t *testing.T) {
	path := sample(t)
	p := testPlayer(t)
	if err := p.Play(path, 0, 2); err != nil {
		t.Fatal(err)
	}
	wait(t, p, func(s State) bool { return s.Playing && s.Position > .05 })
	p.Pause()
	paused := p.State()
	time.Sleep(130 * time.Millisecond)
	if s := p.State(); s.Playing || !s.Paused || paused.Position != s.Position {
		t.Fatalf("not paused %+v", s)
	}
	p.Seek(1.5)
	if s := p.State(); !s.Paused || s.Position != 1.5 {
		t.Fatalf("paused seek %+v", s)
	}
	p.SetVolume(2)
	if p.volume != 1 {
		t.Fatal("volume not clamped")
	}
	p.Resume()
	s := wait(t, p, func(s State) bool { return s.Ended })
	if math.Abs(s.Position-2) > .01 || s.Playing || s.Paused {
		t.Fatalf("wrong completion %+v", s)
	}
	p.Seek(0)
	p.Seek(1)
	p.Stop()
	if s := p.State(); s != (State{}) {
		t.Fatalf("stop %+v", s)
	}
	p.Close()
	if p.Play(path, 0, 2) == nil {
		t.Fatal("closed player accepted play")
	}
}
func TestPlayerError(t *testing.T) {
	p := testPlayer(t)
	for _, invalid := range []string{"", "ftp://invalid", "http://example.invalid", "https://a:b@example.invalid"} {
		if p.Play(invalid, 0, 2) == nil {
			t.Fatalf("accepted %s", invalid)
		}
	}
	if p.Play(filepath.Join(t.TempDir(), "missing.m4a"), 0, 2) != nil {
		t.Fatal("expected asynchronous decode error")
	}
	s := wait(t, p, func(s State) bool { return s.Error != "" })
	if s.Loading || s.Playing || s.Ended {
		t.Fatalf("bad error state %+v", s)
	}
}
func TestSidecar(t *testing.T) {
	track := model.Track{Path: filepath.Join(t.TempDir(), "专辑.m4a")}
	stem := strings.TrimSuffix(track.Path, ".m4a")
	if err := os.WriteFile(stem+".lrc", []byte("\ufeff[ar:Demo]\n[offset:-50]\n[00:02.03][00:00.55]朝<00:00.60>阳\n[01:32.921]夜色"), 0600); err != nil {
		t.Fatal(err)
	}
	rows, err := Lyrics(context.Background(), track)
	if err != nil || len(rows) != 3 || rows[0].At != 0.5 || rows[0].Text != "朝阳" || math.Abs(rows[2].At-92.871) > .001 {
		t.Fatalf("lyrics %v %v", rows, err)
	}
	rows = parseTTML(`<tt xmlns="http://www.w3.org/ns/ttml"><body><p begin="01:02.5"><span>给</span><span>你</span></p><p begin="65120ms">风</p></body></tt>`)
	if len(rows) != 2 || rows[0].At != 62.5 || rows[0].Text != "给你" || rows[1].At != 65.12 {
		t.Fatalf("ttml %+v", rows)
	}
	plain := parseLRC("One\nTwo\n")
	if len(plain) != 2 || plain[0].At != -1 {
		t.Fatal("plain lyrics")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Lyrics(ctx, track); err != context.Canceled {
		t.Fatal("expected context cancellation")
	}
}
