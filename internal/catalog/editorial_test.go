package catalog

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type browseTransport func(*http.Request) string

func (f browseTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(f(r))), Request: r}, nil
}
func browseClient(t *testing.T, f browseTransport) *Client {
	t.Helper()
	c := New()
	c.publicKey, c.until = "public-test", time.Now().Add(time.Hour)
	c.auth = session{storefront: "cn", library: playlistTransport(func(*http.Request) (int, string) {
		t.Error("public shelf reached the private service")
		return 403, ""
	})}
	c.http.Transport = browseTransport(func(r *http.Request) string {
		if r.URL.Host != "amp-api.music.apple.com" || r.Method != "GET" || r.Header.Get("Music-User-Token") != "" || r.Header.Get("Cookie") != "" ||
			r.Header.Get("Authorization") != "Bearer public-test" || r.Header.Get("Origin") != appleWeb {
			t.Error("unexpected request for public shelf")
		}
		return f(r)
	})
	return c
}
func TestRegionalCharts(t *testing.T) {
	c := browseClient(t, func(r *http.Request) string {
		q := r.URL.Query()
		if r.URL.Path != "/v1/catalog/us/charts" {
			t.Error(r.URL.Path)
		}
		if q.Get("genre") != "" && q.Get("chart") != "most-played" {
			t.Error("city chart filtered by genre")
		}
		switch q.Get("chart") {
		case "city-top":
			return `{"results":{"cityCharts":[{"data":[{"type":"playlists","id":"pl.city"}]}]}}`
		case "daily-global-top":
			return `{"results":{"dailyGlobalTopCharts":[{"data":[{"type":"playlists","id":"pl.daily"}]}]}}`
		case "most-played":
			if q.Get("limit") != "100" {
				t.Error(q.Get("limit"))
			}
			if q.Get("types") == "albums" {
				if q.Get("offset") != "101" || q.Get("genre") != "14" {
					t.Error("lost cursor or genre")
				}
				return `{"results":{"albums":[{"data":[{"type":"albums","id":"300"}]}]}}`
			}
			return `{"results":{"songs":[{"data":[{"type":"songs","id":"1"}]}],"albums":[{"next":"/v1/catalog/us/charts?offset=101","data":[{"type":"albums","id":"2"}]}],"playlists":[{"data":[{"type":"playlists","id":"pl.3"}]}],"music-videos":[{"data":[{"type":"music-videos","id":"4"}]}]}}`
		}
		t.Error("unexpected chart")
		return "{}"
	})
	ctx := context.Background()
	p, e := c.Charts(ctx, "us")
	if e != nil || len(p.Songs) != 1 || len(p.Videos) != 1 || len(p.Albums) != 1 || len(p.Playlists) != 1 || len(p.Cities) != 1 || len(p.Daily) != 1 || p.Next["albums"] != 101 {
		t.Fatal(e, p)
	}
	p, e = c.ChartPage(ctx, "us", "albums", 101, "14")
	if e != nil || len(p.Albums) != 1 || len(p.Songs)+len(p.Daily)+len(p.Cities) > 0 {
		t.Fatal(e, p)
	}
	p, e = c.ChartPage(ctx, "us", "", 0, "14")
	if e != nil || len(p.Songs) != 1 || len(p.Daily)+len(p.Cities) != 0 {
		t.Fatal(e, p)
	}
	if _, e = c.ChartPage(ctx, "us", "", 0, "../"); e == nil {
		t.Error("invalid genre accepted")
	}
}
func TestPublicLandingAndRooms(t *testing.T) {
	c := browseClient(t, func(r *http.Request) string {
		switch r.URL.Path {
		case "/v1/recommendations/us/personal-recommendation":
			if r.URL.Query().Get("name") != "search-landing" {
				t.Error("wrong search landing")
			}
			return `{"data":[{"relationships":{"contents":{"data":[
    {"type":"apple-curators","id":"5","attributes":{"shortName":"爵士乐"}},
    {"type":"apple-curators","id":"5","attributes":{"name":"duplicate"}},
    {"type":"editorial-items","id":"7","attributes":{"name":"排行榜","link":{"feature":"top-charts"}}},
    {"type":"editorial-items","id":"8","attributes":{"name":"untrusted","url":"https://music.apple.com.invalid/"}},
    {"type":"editorial-items","id":"9","attributes":{"name":"音乐视频"}}
   ]}}}]}`
		case "/v1/catalog/us/apple-curators/5":
			return `{"data":[{"attributes":{"name":"爵士乐"},"relationships":{"grouping":{"data":[{"id":"6"}]}}}]}`
		case "/v1/editorial/us/groupings/6":
			return `{"data":[{"relationships":{"tabs":{"data":[{"relationships":{"children":{"data":[
    {"type":"editorial-elements","relationships":{"contents":{"data":[{"type":"stations","id":"ra.2","attributes":{"name":"Radio","url":"https://music.apple.com/us/station/1"}}]}}},
    {"type":"editorial-elements","attributes":{"name":"新品"},"relationships":{"room":{"data":[{"id":"12"}]},"children":{"data":[{"type":"editorial-elements","relationships":{"contents":{"data":[
      {"type":"songs","id":"15"},{"type":"albums","id":"16"},{"type":"albums","id":"16"},
      {"type":"stations","id":"ra.2","attributes":{"name":"Radio","url":"https://music.apple.com/us/station/1"}}
    ]}}}]}}}
   ]}}}]}}}]}`
		case "/v1/editorial/us/rooms/12/contents":
			return `{"data":[{"type":"albums","id":"3"},{"type":"songs","id":"7"}],"next":"/v1/editorial/us/rooms/12/contents?offset=100"}`
		}
		t.Error("unexpected public path", r.URL.Path)
		return "{}"
	})
	ctx := context.Background()
	p, e := c.Categories(ctx, "us")
	if e != nil || len(p.Categories) != 3 || p.Categories[0].Title != "爵士乐" || p.Categories[1].Kind != "charts" || p.Categories[2].Kind != "videoCharts" {
		t.Fatal(e, p)
	}
	p, e = c.Discover(ctx, "us", p.Categories[0].ID)
	if e != nil || p.Title != "爵士乐" || len(p.Shelves) != 1 || len(p.Shelves[0].Cards) != 2 || len(p.Songs) != 1 || p.Shelves[0].ID != "12" {
		t.Fatal(e, p)
	}
	p, e = c.Room(ctx, "us", "12", 0)
	if e != nil || len(p.Songs) != 1 || len(p.Collection) != 1 || p.Next["collection"] != 100 || p.Next["songs"] != 100 {
		t.Fatal(e, p)
	}
	if _, e = c.Room(ctx, "us", "../me", 0); e == nil {
		t.Error("invalid room accepted")
	}
}
