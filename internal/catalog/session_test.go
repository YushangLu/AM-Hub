package catalog

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

func TestLibraryRequiresLocalService(t *testing.T) {
	c := New()
	c.http.Transport = playlistTransport(func(*http.Request) (int, string) {
		t.Fatal("a disconnected library must not use the public client")
		return 403, ""
	})
	if err := c.call(context.Background(), http.MethodGet, libPath, nil, nil, nil); !errors.Is(err, ErrSignIn) {
		t.Fatalf("disconnected library: %v", err)
	}
}

func TestUnifiedLogin(t *testing.T) {
	ctx := context.Background()
	c := New()
	requests := 0
	link := playlistTransport(func(r *http.Request) (int, string) {
		requests++
		if r.URL.Host != "api.music.apple.com" || r.Header.Get("Authorization") != "" || r.Header.Get("Music-User-Token") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("unexpected credentials")
		}
		switch r.URL.Path {
		case "/v1/me/storefront":
			return 200, `{"data":[{"id":"us"}]}`
		case "/v1/me/library/playlists":
			return 200, `{"data":[` + privateList + `]}`
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		return 500, ""
	})
	reject := playlistTransport(func(*http.Request) (int, string) { return 403, "" })
	if err := c.ConnectService(ctx, reject); err == nil || c.Signed() {
		t.Fatal("denied account became active")
	}
	if err := c.ConnectService(ctx, link); err != nil || !c.Signed() {
		t.Fatal("link", err)
	}
	if p, err := c.Cloud(ctx, "playlists", 0); err != nil || len(p.Playlists) != 1 || requests != 2 {
		t.Fatal("cloud", err)
	}
	ver, ok := c.LibrarySession()
	if !ok {
		t.Fatal("playlist session missing")
	}
	c.Logout()
	if _, err := c.PlaylistArtwork(ctx, "p.f", ver); err == nil || c.Signed() || requests != 2 {
		t.Fatal("logout failed")
	}
	stale := playlistTransport(func(*http.Request) (int, string) { c.Logout(); return 200, `{"data":[{"id":"us"}]}` })
	if err := c.ConnectService(ctx, stale); err == nil || c.Signed() {
		t.Fatal("late handshake restored account")
	}
}
