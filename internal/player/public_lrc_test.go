package player

import (
	"context"
	"github.com/YushangLu/AM-Hub/internal/model"
	"os"
	"testing"
	"time"
)

func TestPublicLRC(t *testing.T) {
	if os.Getenv("MUSICDL_TEST_LRC") != "1" {
		t.Skip("optional anonymous lyric check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	track := model.Track{Title: "Yellow", Artist: "Coldplay", Album: "Parachutes", Seconds: 267}
	opts := LyricOptions{Dir: t.TempDir()}
	r, e := LoadLyrics(ctx, track, opts)
	if e != nil || !r.Synced || len(r.Lines) < 5 || r.Path == "" {
		t.Fatalf("synced=%v, count=%d, err=%v", r.Synced, len(r.Lines), e)
	}
	t.Logf("source=%s timestamps=%d", r.Source, len(r.Lines))
	opts.Offline = true
	cached, e := LoadLyrics(ctx, track, opts)
	if e != nil || len(cached.Lines) != len(r.Lines) || !cached.Synced {
		t.Fatal("offline replay")
	}
}
