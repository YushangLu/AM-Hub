package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type upstream func(*http.Request) (*http.Response, error)

func (f upstream) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestSingleAccountRoutes(t *testing.T) {
	calls := 0
	c := &http.Client{Transport: upstream(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Scheme != "https" || r.Host != "api.music.apple.com" || r.Header.Get("X-MusicDL-Session") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Music-User-Token") != "test-user" {
			t.Fatal("incorrect credential boundary")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[]}`)), Header: http.Header{"Set-Cookie": {"private"}}}, nil
	})}
	h := handler{"test-capability", c, func(r *http.Request) bool { r.Header.Set("Music-User-Token", "test-user"); return true }}
	for _, sample := range []struct {
		method, path, cap string
		status            int
	}{
		{"GET", "/v1/me/storefront", "test-capability", 200},
		{"GET", "/v1/me/library/playlists/p.one/tracks?include=catalog&limit=16", "test-capability", 200},
		{"GET", "/v1/me/library/artists/i.x/albums", "test-capability", 200},
		{"GET", "/v1/me/recent/played/tracks", "test-capability", 200},
		{"POST", "/v1/me/library/playlists/p.one/tracks", "test-capability", 200},
		{"GET", "/v1/me/storefront", "wrong", 403},
		{"GET", "/v1/me/library/../../test", "test-capability", 403},
		{"GET", "/v1/me/library/songs?redirect=x", "test-capability", 403},
		{"GET", "/v1/me/account", "test-capability", 403},
		{"DELETE", "/v1/me/library/playlists/p.one", "test-capability", 403},
	} {
		r := httptest.NewRequest(sample.method, sample.path, nil)
		r.Header.Set("X-MusicDL-Session", sample.cap)
		r.Header.Set("Cookie", "discard")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != sample.status || w.Header().Get("Set-Cookie") != "" {
			t.Fatal(sample.path, w.Code)
		}
	}
	if calls != 5 {
		t.Fatal("unexpected API requests", calls)
	}
}
