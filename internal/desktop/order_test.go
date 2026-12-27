package desktop

import (
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"image"
	"testing"
	"time"
)

func TestViewOrders(t *testing.T) {
	u := &UI{}
	s := &u.screen
	s.Tab = "albums"
	s.Data.Albums = []Card{{Title: "盘 10", Count: 12, Released: "2020-07-09"}, {Title: "盘 2", Count: 3, Released: "2024-01-01"}, {Title: "盘 3"}}
	s.Data.Playlists = []Card{{Title: "First", Artist: "B", Modified: "2019"}, {Title: "Second", Artist: "A", Modified: "2026"}}
	s.Data.Songs = []T{{Title: "X", Seconds: 15, Number: 2}, {Title: "Y", Seconds: 63, Number: 1}, {Title: "Z", Seconds: 63, Number: 3}}
	s.Offset = 200
	u.setOrder(listOrder{byName, false})
	v := u.orderedCards(s.Data.Albums)
	if s.Offset != 0 || v[0].Title != "盘 2" || v[2].Title != "盘 10" || &u.orderedCards(s.Data.Albums)[0] != &v[0] {
		t.Fatal("natural sort/cache", v)
	}
	u.setOrder(listOrder{byReleased, true})
	v = u.orderedCards(s.Data.Albums)
	if v[0].Count != 3 || v[2].Count != 0 || s.Data.Albums[0].Count != 12 {
		t.Fatal(v)
	}
	s.Data.Albums = append(s.Data.Albums, Card{Count: 1, Released: "2026"})
	if u.orderedCards(s.Data.Albums)[0].Count != 1 {
		t.Fatal("pagination")
	}
	s.Tab = "playlists"
	for _, r := range u.orderActions() {
		if r.title == "按更新日期" && r.detail == "最新在前" {
			r.fn()
		}
	}
	if u.orderedCards(s.Data.Playlists)[0].Title != "Second" {
		t.Fatal("playlist menu")
	}
	s.Tab = "songs"
	u.setOrder(listOrder{byDuration, true})
	if v := u.playbackList(); v[0].Title != "Y" || v[1].Title != "Z" || s.Data.Songs[0].Title != "X" {
		t.Fatal(v)
	}
	u.setOrder(listOrder{original, true})
	if u.visibleSongs("")[0].Title != "Z" {
		t.Fatal("reverse")
	}
	u.setOrder(listOrder{})
	if u.visibleSongs("")[0].Title != "X" {
		t.Fatal("reset")
	}
	s.Tab = "albums"
	if u.orderedCards(s.Data.Albums)[0].Count != 1 {
		t.Fatal("order lost on tab switch")
	}
}

func TestAlbumSortGesture(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.db.ReduceMotion = true
	u.screen = screen{Key: "search", Query: "Example", Tab: "albums", Data: Page{Albums: []Card{{Title: "Wind", ID: "one", Kind: "album"}, {Title: "Air", ID: "two", Kind: "album"}}, Playlists: []Card{{Title: "Summer", ID: "3", Kind: "playlist"}, {Title: "Autumn", ID: "4", Kind: "playlist"}}}}
	var rt input.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		u.draw(layout.Context{Ops: &ops, Source: rt.Source(), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(820, 560))})
		rt.Frame(&ops)
		u.commit()
	}
	tap := func(id string) {
		x, y := centerHit(t, u, id)
		pt := f32.Pt(x, y)
		rt.Queue(pointer.Event{Kind: pointer.Move, Position: pt}, pointer.Event{Kind: pointer.Press, Position: pt, Buttons: pointer.ButtonPrimary}, pointer.Event{Kind: pointer.Release, Position: pt})
		frame()
		frame()
	}
	frame()
	tap("sort")
	tap("sort-item2")
	if u.orderedCards(u.screen.Data.Albums)[0].Title != "Air" {
		t.Fatal("album sort action")
	}
	tap("tabplaylists")
	tap("sort")
	tap("sort-item1")
	if u.orderedCards(u.screen.Data.Playlists)[0].Title != "Autumn" {
		t.Fatal("playlist reverse")
	}
	tap("tabalbums")
	if u.orderedCards(u.screen.Data.Albums)[0].Title != "Air" {
		t.Fatal("tab order lost")
	}
}
