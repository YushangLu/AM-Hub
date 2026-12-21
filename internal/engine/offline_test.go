package engine

import (
	"context"
	"github.com/YushangLu/AM-Hub/internal/model"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCeilings(t *testing.T) {
	s, e := parse("https://music.apple.com/us/album/test/12345?i=23456")
	if e != nil || s.kind != "song" || s.id != "23456" {
		t.Fatal(s, e)
	}
	if _, e = parse("https://music.apple.com.attacker.invalid/us/song/123"); e == nil {
		t.Fatal("untrusted host")
	}
	p := model.Defaults()
	for _, q := range []string{"hires", "alac", "aac-lc", "aac", "aac-binaural", "aac-downmix", "atmos"} {
		p.Quality = q
		cfg, _, err := build(s, p)
		if err != nil {
			t.Fatal(q, err)
		}
		if q == "hires" || q == "alac" {
			m := cfg["media"].(config)
			if m["alac-max"] != maxHz(p) || m["get-m3u8-mode"] != "all" {
				t.Fatal("ALAC config")
			}
		}
	}
}
func TestFallback(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg missing")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe missing")
	}
	path := filepath.Join(t.TempDir(), "24bit.m4a")
	gen := func(codec, hz string) {
		args := []string{"-nostdin", "-v", "error", "-y", "-f", "lavfi", "-i", "sine=duration=1", "-ar", hz, "-ac", "2", "-c:a", codec}
		if codec == "alac" {
			args = append(args, "-sample_fmt", "s32p")
		}
		if b, err := exec.Command("ffmpeg", append(args, path)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	}
	gen("alac", "44100")
	p := model.Defaults()
	check := func(want bool) {
		t.Helper()
		a, err := inspectFile(context.Background(), path, model.Track{Seconds: 1}, p, false)
		if (err == nil) != want {
			t.Fatal(p.Quality, p.MaxHz, a.Info, err)
		}
		if want && (!strings.Contains(a.Info, "24 位 / 44.1 kHz") || a.Quality != "alac") {
			t.Fatal(a.Info, a.Quality)
		}
	}
	for _, hz := range []int{192000, 96000, 48000} {
		p.MaxHz = hz
		check(true)
	}
	p.Quality = "alac"
	check(true)
	gen("alac", "96000")
	check(false)
	gen("aac", "44100")
	check(false)
}
