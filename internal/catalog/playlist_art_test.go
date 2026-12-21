package catalog

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type playlistTransport func(*http.Request) (int, string)

func (f playlistTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	code, s := f(r)
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(s)), Header: http.Header{}, Request: r}, nil
}
func fakeLibrary(f playlistTransport) *Client {
	return &Client{auth: session{library: f, storefront: "us"}, epoch: 7, http: &http.Client{Transport: playlistTransport(func(*http.Request) (int, string) {
		panic("unexpected public request from a private library test")
	})}}
}

const libPath = "/v1/me/library/playlists"
const privateList = `{"id":"p.f","type":"library-playlists","attributes":{"name":"test","lastModifiedDate":"2026-03-10"},"relationships":{"catalog":{"data":[]}}}`
const artTrack = `{"id":"i.2","type":"library-songs","relationships":{"catalog":{"data":[{"id":"23","type":"songs","attributes":{"artwork":{"url":"https://a.mzstatic.com/x/{w}x{h}.{f}"}}}]}}}`

func TestLibraryPlaylistCovers(t *testing.T) {
	n := 0
	c := fakeLibrary(func(r *http.Request) (int, string) {
		n++
		if r.Method != "GET" || r.Host != "api.music.apple.com" || r.Header.Get("Music-User-Token") != "" || r.Header.Get("Authorization") != "" {
			t.Fatalf("unexpected request %s", r.URL.Path)
		}
		switch r.URL.Path {
		case libPath:
			return 200, `{"data":[` + privateList + `,{"id":"p.2","type":"library-playlists","relationships":{"catalog":{"data":[{"id":"pl.2","type":"playlists","attributes":{"artwork":{"url":"https://a.mzstatic.com/c.jpg"}}}]}}},{"id":"pl.3","type":"playlists","attributes":{"name":"public"}}]}`
		case libPath + "/p.f":
			if r.URL.Query().Get("include") == "catalog,tracks" {
				return 200, `{"data":[{"id":"p.f","type":"library-playlists","attributes":{"artwork":{"url":"https://a.mzstatic.com/custom/%7Bw%7Dx%7Bh%7D.{f}"}},"relationships":{"tracks":{"data":[` + artTrack + `]}}}]}`
			}
			return 200, `{"data":[` + privateList + `]}`
		case libPath + "/p.f/tracks":
			if r.URL.Query().Get("include") != "catalog" {
				t.Fatal("missing catalog relationship")
			}
			return 200, `{"data":[` + artTrack + `,` + artTrack + `]}`
		default:
			t.Fatalf("unexpected endpoint %q", r.URL.Path)
		}
		return 500, ""
	})
	ctx := context.Background()
	p, err := c.Cloud(ctx, "playlists", 0)
	if err != nil || len(p.Playlists) != 3 || n != 1 {
		t.Fatalf("page fetched more than list %d, %v", n, err)
	}
	private, linked, public := p.Playlists[0], p.Playlists[1], p.Playlists[2]
	if private.Cover != "" || private.PlaylistArt == nil || private.PlaylistArt.Revision != "2026-03-10" || private.PlaylistArt.ID != "p.f" {
		t.Fatal("lost private playlist")
	}
	if linked.Cover != "https://a.mzstatic.com/c.jpg" || linked.PlaylistArt.Direct[0] != linked.Cover || public.PlaylistArt != nil {
		t.Fatal("public/catalog regression")
	}
	a, err := c.PlaylistArtwork(ctx, private.ID, 7)
	if err != nil || len(a.Direct) != 1 || a.Direct[0] != "https://a.mzstatic.com/custom/640x640.jpg" || len(a.Samples) != 1 {
		t.Fatalf("detail artwork %#v %v", a, err)
	}
	d, err := c.Browse(ctx, private.URL, "auto", "", 0)
	if err != nil || d.PlaylistArt == nil || !d.PlaylistArt.Complete || len(d.PlaylistArt.Samples) != 1 || d.PlaylistArt.Samples[0] != "https://a.mzstatic.com/x/640x640.jpg" || len(d.Songs) != 2 {
		t.Fatalf("detail fallback %#v %v", d.PlaylistArt, err)
	}
}

func TestPlaylistSampleLimitAndSession(t *testing.T) {
	ctx := context.Background()
	n := 0
	c := fakeLibrary(func(r *http.Request) (int, string) {
		n++
		if r.URL.Path == libPath+"/p.f" {
			if r.URL.Query().Get("include") == "catalog,tracks" {
				return 400, ""
			}
			return 200, `{"data":[` + privateList + `]}`
		}
		if r.URL.Path != libPath+"/p.f/tracks" || r.URL.Query().Get("limit") != "16" {
			t.Fatal("unbounded request")
		}
		return 200, `{"next":"/v1/me/library/playlists/p.f/tracks?offset=16","data":[` + artTrack + `,` + artTrack + `]}`
	})
	if _, err := c.PlaylistArtwork(ctx, "p.f", 7); err != nil || n != 2 {
		t.Fatalf("fallback %d %v", n, err)
	}
	if a, err := c.PlaylistSamples(ctx, "p.f", 7); err != nil || len(a) != 1 || n != 3 {
		t.Fatalf("unbounded or duplicate sample %d %v", n, err)
	}
	for _, id := range []string{"", "x/../y", "p..x", "p?token"} {
		if _, e := c.PlaylistArtwork(ctx, id, 7); e == nil {
			t.Fatal("invalid id")
		}
	}
	if _, e := c.PlaylistSamples(ctx, "p.f", 6); !errors.Is(e, ErrSignIn) {
		t.Fatal("stale session")
	}
	c.Logout()
	if _, e := c.PlaylistArtwork(ctx, "p.f", 7); !errors.Is(e, ErrSignIn) || n != 3 {
		t.Fatal("request on signout")
	}
}
func TestPlaylistArtworkLogoutDuringLookup(t *testing.T) {
	var c *Client
	c = fakeLibrary(func(*http.Request) (int, string) {
		c.Logout()
		return 200, `{"data":[` + privateList + `]}`
	})
	if a, e := c.PlaylistArtwork(context.Background(), "p.f", 7); a != nil || !errors.Is(e, ErrSignIn) {
		t.Fatal("returned stale playlist")
	}
}
