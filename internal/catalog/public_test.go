package catalog

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestAnonymousPublic(t *testing.T) {
	if os.Getenv("MUSICDL_TEST_PUBLIC") != "1" {
		t.Skip("requires anonymous public catalog")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	c := New()
	if c.Signed() {
		t.Fatal("test must be anonymous")
	}
	p, e := c.Charts(ctx, "us")
	if e != nil {
		t.Fatal(e)
	}
	t.Log("charts", len(p.Albums), len(p.Songs), len(p.Playlists))
	if len(p.Albums) == 0 || len(p.Songs) == 0 || len(p.Playlists) == 0 {
		t.Fatal("empty charts")
	}
	q, e := c.Browse(ctx, "Coldplay", "us", "", 0)
	if e != nil {
		t.Fatal(e)
	}
	t.Log("search", len(q.Albums), len(q.Artists), len(q.Songs), len(q.Playlists), len(q.Videos), q.Next)
	if len(q.Songs) == 0 || len(q.Albums) == 0 || len(q.Artists) == 0 || len(q.Videos) == 0 || len(q.Playlists) == 0 {
		t.Fatal("empty categories")
	}
	if n := q.Next["songs"]; n != 0 {
		more, e := c.Browse(ctx, "Coldplay", "us", "songs", n)
		if e != nil || len(more.Songs) == 0 {
			t.Fatalf("more %v", e)
		}
	}
	for _, card := range []struct{ kind, url string }{{"album", p.Albums[0].URL}, {"playlist", p.Playlists[0].URL}, {"artist", q.Artists[0].URL}, {"song", p.Songs[0].URL}, {"music-video", q.Videos[0].URL}} {
		t.Run(card.kind, func(t *testing.T) {
			d, e := c.Browse(ctx, card.url, "auto", "", 0)
			if e != nil {
				t.Fatal(e)
			}
			t.Log(d.Kind, len(d.Albums), len(d.Songs), len(d.Videos), d.Next)
			if d.Kind != card.kind || len(d.Songs)+len(d.Albums)+len(d.Videos) == 0 {
				t.Fatal("empty detail")
			}
		})
	}
}
