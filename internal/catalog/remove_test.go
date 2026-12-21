package catalog

import (
	"context"
	"github.com/YushangLu/AM-Hub/internal/model"
	"net/http"
	"strings"
	"testing"
)

func TestRemovePlaylistSong(t *testing.T) {
	for _, test := range []string{"last", "duplicate", "retained", "missing-parent", "changed", "session", "denied"} {
		t.Run(test, func(t *testing.T) {
			deletes := 0
			fetched := 0
			parent := `{"id":"p.f","type":"library-playlists","attributes":{"name":"private","canEdit":true}}`
			srv := fakeLibrary(func(r *http.Request) (int, string) {
				switch r.URL.Path {
				case libPath + "/p.f":
					if r.Method != "GET" {
						t.Fatal("container mutation")
					}
					if deletes > 0 && test == "missing-parent" {
						return 404, ""
					}
					if r.URL.Query().Get("include") == "tracks" {
						return 200, `{"data":[{"id":"p.f","type":"library-playlists","relationships":{"tracks":{"data":[]}}}]}`
					}
					return 200, `{"data":[` + parent + `]}`
				case libPath + "/p.f/tracks":
					if r.Method == "DELETE" {
						deletes++
						q := r.URL.Query()
						if r.URL.Host != "api.music.apple.com" || len(q) != 2 || q.Get("ids[library-songs]") != "i.2" || q.Get("mode") != "all" {
							t.Fatal("unscoped mutation")
						}
						if test == "denied" {
							return 403, ""
						}
						return 204, ""
					}
					if r.Method != "GET" {
						t.Fatal("unexpected operation")
					}
					fetched++
					if deletes > 0 && test != "denied" {
						if test == "retained" {
							return 200, `{"data":[` + strings.ReplaceAll(artTrack, "i.2", "i.3") + `]}`
						}
						return 404, ""
					}
					rows := artTrack
					if test == "duplicate" || test == "changed" && fetched > 1 {
						rows += "," + artTrack
					}
					if test == "retained" {
						rows += "," + strings.ReplaceAll(artTrack, "i.2", "i.3")
					}
					return 200, `{"data":[` + rows + `]}`
				}
				t.Fatal("unexpected route")
				return 0, ""
			})
			ctx := context.Background()
			p, e := srv.Browse(ctx, "https://music.apple.com/us/library/playlist/p.f", "us", "", 0)
			if e != nil || !p.Editable || p.Songs[0].ID != "23" || p.Songs[0].LibraryID != "i.2" {
				t.Fatal("library identity", e)
			}
			if test == "session" {
				srv.Logout()
			}
			q, e := srv.RemovePlaylistTracks(ctx, p, []model.Track{p.Songs[0]})
			switch test {
			case "session", "changed":
				if e == nil || deletes != 0 {
					t.Fatal("stale selection executed")
				}
			case "denied", "missing-parent":
				if e == nil || deletes != 1 {
					t.Fatal("false success or retry")
				}
			case "retained":
				if e != nil || deletes != 1 || len(q.Songs) != 1 || q.Songs[0].LibraryID != "i.3" {
					t.Fatal("other copy affected", e)
				}
			default:
				if e != nil || deletes != 1 || len(q.Songs) != 0 || q.PlaylistArt == nil {
					t.Fatal("not verified", e)
				}
			}
		})
	}
}
func TestRefuseUnscopedRemoval(t *testing.T) {
	p := model.Page{URL: "https://music.apple.com/us/library/playlist/p.test", PlaylistArt: &model.PlaylistArt{ID: "p.test"}, Songs: []model.Track{{ID: "123", LibraryID: "i.test"}}}
	if _, _, e := RemovalCounts(p, p.Songs); e == nil {
		t.Fatal("not editable")
	}
	p.Editable = true
	for _, id := range []string{"123", "", "i.a,b", "i../", "p.bad"} {
		p.Songs[0].LibraryID = id
		if _, _, e := RemovalCounts(p, p.Songs); e == nil {
			t.Fatal("invalid id")
		}
	}
}
