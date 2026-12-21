package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRemoveScope(t *testing.T) {
	const path = "/v1/me/library/playlists/p.test/tracks"
	const query = "?ids%5Blibrary-songs%5D=i.abc&mode=all"
	sent := 0
	h := handler{"cap", &http.Client{Transport: upstream(func(r *http.Request) (*http.Response, error) {
		sent++
		if r.Method != "DELETE" || r.URL.Scheme != "https" || r.URL.Host != "amp-api.music.apple.com" || r.URL.Path != path || r.URL.Query().Get("ids[library-songs]") != "i.abc" || r.Header.Get("X-MusicDL-Session") != "" {
			t.Fatal("scope")
		}
		return &http.Response{StatusCode: 204, Body: http.NoBody}, nil
	})}, func(r *http.Request) bool { return true }}
	for _, url := range []string{path + query, path, "/v1/me/library/playlists/p.test" + query, "/v1/me/library/songs/i.abc" + query, path + query + "&mode=all", path + "?mode=all&ids[library-songs]=1", path + "?mode=all&ids[library-songs]=i.a,i.b", path + query + "&other=1"} {
		req := httptest.NewRequest("DELETE", url, nil)
		req.Header.Set("X-MusicDL-Session", "cap")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if url == path+query && w.Code != 204 || url != path+query && w.Code != 403 {
			t.Fatal(url, w.Code)
		}
	}
	if sent != 1 {
		t.Fatal("incorrect count", sent)
	}
}
