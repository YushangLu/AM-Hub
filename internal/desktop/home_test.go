package desktop

import (
	"fmt"
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func centerHit(t *testing.T, u *UI, id string) (float32, float32) {
	t.Helper()
	h := u.hits[id]
	if h == nil || h.frame != u.frame {
		t.Fatalf("inactive control %s on %s/%s; overlay %s, frame %d", id, u.screen.Key, u.screen.Tab, u.drawer, u.frame)
	}
	b := h.bounds
	return float32(u.p(b.x + b.w/2)), float32(u.p(b.y + b.h/2))
}

// Use the real router and hit areas so child controls cannot accidentally
// trigger the underlying card or open a subscription session.
func TestDiscovery(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.quit()
	u.db.ReduceMotion = true
	u.screen = screen{Key: "discover", Tab: "songs"}
	u.screen.Data.Playlists = []Card{
		{ID: "1", Title: "先听这一张", Kind: "playlist", URL: "test:first"},
		{ID: "2", Title: "第二张", Kind: "playlist", URL: "test:second"},
	}
	u.screen.Data.Albums = []Card{{ID: "3", Title: "新专辑", Kind: "album", URL: "test:album"}}
	var ops op.Ops
	var router input.Router
	frame := func() {
		ops.Reset()
		u.draw(layout.Context{Constraints: layout.Exact(image.Pt(1340, 848)), Now: time.Now(), Source: router.Source(), Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}})
		router.Frame(&ops)
		u.commit()
	}
	send := func(kind pointer.Kind, x, y float32) {
		ev := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: f32.Pt(x, y)}
		if kind == pointer.Press || kind == pointer.Drag {
			ev.Buttons = pointer.ButtonPrimary
		}
		if kind == pointer.Drag {
			ev.Kind = pointer.Move
		}
		router.Queue(ev)
		frame()
		frame()
	}
	click := func(x, y float32) { send(pointer.Move, x, y); send(pointer.Press, x, y); send(pointer.Release, x, y) }
	frame()
	click(centerHit(t, u, "nextSlide"))
	if u.hero != 1 {
		t.Fatal("next slide", u.hero)
	}
	send(pointer.Move, 340, 223)
	send(pointer.Press, 340, 223)
	send(pointer.Drag, 431, 223)
	send(pointer.Release, 431, 223)
	if u.hero != 0 || u.screen.Key != "discover" {
		t.Fatal("drag should change selection without opening it", u.hero, u.screen.Key)
	}
	checkCancel := func(x, y float32, url string) {
		t.Helper()
		cancelled := false
		u.albumRequest = &albumLookup{url: url, cancel: func() { cancelled = true }}
		frame()
		click(x, y)
		if !cancelled || u.albumRequest != nil || u.screen.Key != "discover" {
			t.Fatal("play hotspot did not cancel", url, u.screen.Key)
		}
	}
	x, y := centerHit(t, u, "heroPlay")
	checkCancel(x, y, "test:first")
	x, y = centerHit(t, u, "card:0:3")
	send(pointer.Move, x, y)
	px, py := centerHit(t, u, "card:0:3play")
	send(pointer.Move, px, py)
	if h := u.hits["card:0:3play"]; h == nil || !h.over {
		t.Fatal("nested album play lost hover")
	}
	checkCancel(px, py, "test:album")
	for j := range 10 {
		u.screen.Data.Albums = append(u.screen.Data.Albums, Card{ID: fmt.Sprintf("shelf%d", j), Kind: "album", Title: "Test", URL: "test:local"})
	}
	frame()
	send(pointer.Move, 492, 576)
	send(pointer.Press, 492, 576)
	send(pointer.Drag, 272, 576)
	send(pointer.Release, 272, 576)
	if u.screen.Key != "discover" || u.deck.shelves[0].target != 1 {
		t.Fatalf("shelf drag %s %+v", u.screen.Key, u.deck.shelves[0])
	}
	click(centerHit(t, u, "rightalbums"))
	if u.deck.shelves[0].target != 5 {
		t.Fatal("shelf end")
	}
	x, y = centerHit(t, u, "card:5:shelf4")
	send(pointer.Move, x, y)
	px, py = centerHit(t, u, "card:5:shelf4play")
	checkCancel(px, py, "test:local")
	click(centerHit(t, u, "chartJumpalbums"))
	if u.screen.Key != "charts" || u.screen.Tab != "albums" || len(u.history) != 1 {
		t.Fatal("album chart shortcut")
	}
	u.navigate("back", "")
	if u.screen.Key != "discover" {
		t.Fatal("restore discovery")
	}
}
