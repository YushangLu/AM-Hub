package desktop

import (
	"bytes"
	"context"
	"image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"gioui.org/op/paint"
	"github.com/YushangLu/AM-Hub/internal/catalog"
	"github.com/YushangLu/AM-Hub/internal/locale"
)

func TestPublicDetailCovers(t *testing.T) {
	if os.Getenv("MUSICDL_TEST_PUBLIC_ART") != "1" {
		t.Skip("anonymous catalog integration")
	}
	locale.Set("en")
	defer locale.Set("auto")
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	client := catalog.New()
	results, err := client.Browse(ctx, "Coldplay", "us", "", 0)
	if err != nil || len(results.Artists) == 0 || len(results.Albums) == 0 || len(results.Playlists) == 0 {
		t.Fatalf("anonymous search: %v", err)
	}
	imgs := Artwork{dir: t.TempDir()}
	for _, card := range []Card{results.Artists[0], results.Albums[0], results.Playlists[0]} {
		t.Run(card.Kind, func(t *testing.T) {
			page, err := client.Browse(ctx, card.URL, "us", "", 0)
			if err != nil {
				t.Fatal(err)
			}
			im, _ := imgs.readContext(ctx, first(page.Cover, card.Cover), true)
			if im == nil {
				t.Fatal("missing detail image")
			}
			t.Logf("%s: %v", page.Title, im.Bounds().Size())
		})
	}
}

type coverTransport func(*http.Request) (*http.Response, error)

func (f coverTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestArtworkRenditionsAndCache(t *testing.T) {
	const root = "https://is1-ssl.mzstatic.com/image/thumb/a%2Fb/"
	const src = root + "640x640SC.DN02.jpg?l=en"
	hd := sleeveSources(T{Cover: src, ArtWidth: 2000, ArtHeight: 2000})
	if len(hd) < 3 || hd[0] != root+"2000x2000SC.DN02.jpg?l=en" {
		t.Fatal(hd)
	}
	var buf bytes.Buffer
	im, _ := colorTile("a")
	if err := png.Encode(&buf, im); err != nil {
		t.Fatal(err)
	}
	want := []string{src, root + "512x512SC.DN02.jpg?l=en", root + "400x400bb.jpg?l=en"}
	n := 0
	client := &http.Client{Transport: coverTransport(func(r *http.Request) (*http.Response, error) {
		if n >= len(want) || r.URL.String() != want[n] {
			t.Fatalf("unexpected request %d: %s", n, r.URL)
		}
		n++
		status, body := http.StatusOK, "broken"
		if n == 1 {
			status = http.StatusNotFound
		}
		if n == 3 {
			body = buf.String()
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	a := Artwork{dir: t.TempDir()}
	for _, cache := range []bool{false, true, true} {
		if im, _ := a.readFrom(context.Background(), client, src, cache); im == nil {
			t.Fatal("missing cover")
		}
		if !cache {
			if list, _ := os.ReadDir(a.dir); len(list) != 0 {
				t.Fatal("cached private artwork")
			}
			n = 0
		}
	}
	if n != 3 {
		t.Fatal(n)
	}
}

func TestArtworkRetryAndDetail(t *testing.T) {
	now := time.Now()
	var retry time.Time
	pic, _ := colorTile("a")
	ready := &art{pic: paint.NewImageOp(pic)}
	a := &Artwork{items: map[string]*art{"bad": {failed: now}, "ok": ready}, later: func(at time.Time) { retry = at }}
	u := UI{imgs: a}
	for _, p := range []Page{
		{Kind: "album", Cover: "bad", Songs: []T{{Cover: "ok"}}},
		{Kind: "playlist", Songs: []T{{Cover: "ok"}}},
		{Kind: "artist", Albums: []Card{{Cover: "ok"}}},
	} {
		if u.detailCover(p) != ready {
			t.Fatal(p.Kind)
		}
	}
	if !retry.Equal(now.Add(time.Minute)) {
		t.Fatal("idle view will not retry")
	}
	u.screen.CardCover = "ok"
	if u.detailCover(Page{Kind: "artist", Cover: "bad"}) != ready {
		t.Fatal("lost card portrait")
	}
}
