package desktop

import (
	"context"
	"testing"
	"time"

	"github.com/YushangLu/AM-Hub/internal/model"
)

// Only public chart fixtures. Feed synthetic library responses through the
// same visibility, artwork workers and renderer as the interactive app.
type previewLibrary map[string]*model.PlaylistArt

func (previewLibrary) LibrarySession() (uint64, bool) { return 1, true }
func (p previewLibrary) PlaylistArtwork(_ context.Context, id string, _ uint64) (*model.PlaylistArt, error) {
	return p[id], nil
}
func (p previewLibrary) PlaylistSamples(_ context.Context, id string, _ uint64) ([]string, error) {
	return nil, nil
}

func renderPlaylistPreview(t *testing.T, u *UI, charts Page, frame func(string)) {
	t.Helper()
	var covers []string
	seen := map[string]bool{}
	for _, list := range [][]Card{charts.Albums, charts.Playlists} {
		for _, c := range list {
			a := u.imgs.items[c.Cover]
			if a != nil && a.pic.Size().X > 0 && !seen[c.Cover] {
				covers = append(covers, c.Cover)
				seen[c.Cover] = true
			}
		}
	}
	for _, c := range charts.Songs {
		a := u.imgs.items[c.Cover]
		if a != nil && a.pic.Size().X > 0 && !seen[c.Cover] {
			covers = append(covers, c.Cover)
			seen[c.Cover] = true
		}
	}
	if len(covers) < 11 {
		t.Fatal("not enough public covers for playlist preview")
	}
	src := previewLibrary{
		"p.1": {Samples: covers[:4]},
		"p.2": {Direct: []string{charts.Playlists[0].Cover}},
		"p.3": {Samples: covers[4:6]},
		"p.4": {Samples: covers[8:11]},
		"p.5": {Samples: covers[10:11]},
		"p.6": {Samples: covers[11:min(15, len(covers))]},
	}
	if len(src["p.6"].Samples) == 0 {
		src["p.6"].Samples = covers[1:5]
	}
	u.playlistImages = playlistCovers{source: src}
	defer func() { u.playlistImages.reset(0); u.playlistImages = playlistCovers{} }()
	p := Page{Kind: "playlists"}
	for i, title := range []string{"周五夜晚", "圣诞精选", "On the Road", "冬日散步", "单曲循环", "Christmas Classics"} {
		id := []string{"p.1", "p.2", "p.3", "p.4", "p.5", "p.6"}[i]
		p.Playlists = append(p.Playlists, Card{ID: id, Title: title, Kind: "playlist", PlaylistArt: &model.PlaylistArt{ID: id}})
	}
	u.screen = screen{Key: "cloud:playlists", Tab: "playlists", Data: p}
	deadline := time.Now().Add(8 * time.Second)
	for {
		frame("")
		done := 0
		for _, entry := range u.playlistImages.items {
			if entry.done {
				if entry.pic.Size().X == 0 {
					t.Fatal("missing playlist image")
				}
				done++
			}
		}
		if done > 0 && done == len(u.playlistImages.items) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("playlist grid did not settle")
		}
		time.Sleep(15 * time.Millisecond)
	}
	frame("playlist-check")
}
