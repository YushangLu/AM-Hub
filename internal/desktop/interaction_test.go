package desktop

import (
	"fmt"
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"image"
	"testing"
	"time"
)

// Exercise the normal animation path with deterministic frame times. No sleeps,
// credentials, requests, decoding or changes to the system volume are needed.
func TestMotion(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.db.OfflineLyrics = true
	u.screen = screen{Key: "charts", Tab: "songs", Data: Page{Albums: []Card{{ID: "2", Title: "专辑"}}}}
	for j := range 40 {
		u.screen.Data.Songs = append(u.screen.Data.Songs, T{Title: "歌", ID: fmt.Sprint(j + 1)})
	}
	u.db.Queue = append([]T(nil), u.screen.Data.Songs[:8]...)
	u.db.Current = 2
	u.lyrTrack = u.now().ID
	var router input.Router
	var ops op.Ops
	at := time.Now()
	frame := func(ms int) {
		at = at.Add(time.Duration(ms) * time.Millisecond)
		ops.Reset()
		u.draw(layout.Context{Ops: &ops, Now: at, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1.5, PxPerSp: 1.5}, Constraints: layout.Exact(image.Pt(1230, 840))})
		router.Frame(&ops)
		u.commit()
	}
	tap := func(id string) {
		t.Helper()
		x, y := centerHit(t, u, id)
		p := f32.Pt(x, y)
		router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: p}, pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: p, Buttons: pointer.ButtonPrimary}, pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: p})
		frame(16)
		frame(16)
	}
	frame(0)
	initial := u.hits["tabalbums"].bounds
	router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(380, 430), Scroll: f32.Pt(0, 300)})
	frame(15)
	frame(42)
	if u.screen.Offset <= 0 || u.screen.Offset >= 200 {
		t.Fatal("no intermediate scroll", u.screen.Offset)
	}
	frame(200)
	if u.screen.Offset != 200 || initial != u.hits["tabalbums"].bounds {
		t.Fatal("header moved while scrolling", u.screen.Offset)
	}
	x, y := centerHit(t, u, "barvolume")
	old := u.db.Volume
	router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(x, y), Scroll: f32.Pt(0, 105)})
	frame(16)
	frame(16)
	if u.db.Volume >= old || u.screen.Offset != 200 {
		t.Fatalf("wheel crossed boundaries %f %d", u.db.Volume, u.screen.Offset)
	}
	tap("now")
	frame(90)
	halfway := u.deck.openProgress
	if halfway <= 0 || halfway >= 1 {
		t.Fatalf("transition stalled %f", halfway)
	}
	router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame(16)
	frame(120)
	if u.full || u.deck.openProgress >= halfway {
		t.Fatal("cannot reverse a transition")
	}
	frame(230)
	frame(16)
	if u.deck.openProgress != 0 || u.screen.Offset != 200 {
		t.Fatal("lost position")
	}
	tap("now")
	frame(325)
	if u.deck.openProgress != 1 {
		t.Fatal("player reveal incomplete")
	}
	// Holding a high-resolution sleeve at high DPI must consume release
	// even if the gesture ends more than a track-swipe away.
	u.detail.original = image.NewRGBA(image.Rect(0, 0, 1471, 1471))
	cx, cy := centerHit(t, u, "sleeve")
	point := func(kind pointer.Kind, x float32) {
		ev := pointer.Event{Position: f32.Pt(x, cy), Source: pointer.Mouse, Kind: kind}
		if kind != pointer.Release {
			ev.Buttons = pointer.ButtonPrimary
		}
		router.Queue(ev)
		frame(16)
	}
	point(pointer.Press, cx)
	frame(290)
	if u.detail.magnify {
		t.Fatal("lens before hold deadline")
	}
	frame(30)
	point(pointer.Move, cx+129)
	if !u.detail.magnify || len(u.detail.tiles) == 0 {
		t.Fatal("lens at 150%")
	}
	point(pointer.Release, cx+129)
	if u.detail.magnify || u.db.Current != 2 || u.db.Vinyl {
		t.Fatal("lens release triggered a swipe or tap")
	}
	tap("sleeve")
	if !u.db.Vinyl {
		t.Fatal("short press should toggle vinyl")
	}
	tap("sleeve")
	if u.db.Vinyl {
		t.Fatal("short press should restore cover")
	}
	u.detail.original = nil
	tap("panelqueue")
	frame(300)
	if u.playerTab != "queue" || u.hits["q:2"].frame != u.frame {
		t.Fatal("full queue")
	}
	tap("exit")
	frame(330)
	tap("tabalbums")
	if u.screen.Tab != "albums" || u.screen.Offset != 0 {
		t.Fatal("category after scroll")
	}
	tap("nav:library")
	frame(265)
	for _, name := range []string{"local", "cloud:songs", "cloud:recent", "history", "favs"} {
		b := u.hits["source:"+name].bounds
		if b.x < 0 || b.x+b.w > u.W {
			t.Fatalf("inaccessible %s %v", name, b)
		}
		tap("source:" + name)
		if u.screen.Key != name {
			t.Fatalf("source %q not accessible", name)
		}
	}
	u.db.ReduceMotion = true
	tap("now")
	if u.deck.openProgress != 1 {
		t.Fatal("reduced motion")
	}
	tap("exit")
	if u.deck.openProgress != 0 {
		t.Fatal("reduced exit")
	}
}
func TestBackgroundSaveAndExit(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	u.db.Queue = []T{{ID: "before"}}
	u.db.Current = 0
	u.db.LyricOffsets = map[string]int{"id": 100}
	u.dirty = true
	u.flushChanges()
	u.db.Queue[0].ID = "after"
	u.db.LyricOffsets["id"] = 200
	u.save()
	r, err := readRecord(u.dir)
	if err != nil || len(r.Queue) != 1 || r.Queue[0].ID != "before" || r.LyricOffsets["id"] != 100 {
		t.Fatalf("mutable snapshot %v", err)
	}
	u.dirty = true
	u.flushChanges()
	u.db.Queue[0].ID = "last"
	u.change()
	u.shutdown()
	r, err = readRecord(u.dir)
	if err != nil || len(r.Queue) != 1 || r.Queue[0].ID != "last" || r.LyricOffsets["id"] != 200 {
		t.Fatalf("dirty state lost during exit %v", err)
	}
}

func TestMenuFit(t *testing.T) {
	for _, a := range []R{{0, 0, 1, 1}, {812, 558, 42, 42}, {340, 380, 22, 22}, {1000, 900, 21, 21}} {
		b := menuBounds(a, R{0, 0, 820, 560}, 731)
		if b.y < 0 || b.x < 0 || b.x+b.w > 820 || b.y+b.h > 560 {
			t.Fatalf("clipped %v", b)
		}
	}
}
func TestQueueOrder(t *testing.T) {
	for from := range 6 {
		for to := range 6 {
			for current := range 6 {
				var u UI
				u.wake = func() {}
				for j := range 6 {
					u.db.Queue = append(u.db.Queue, T{ID: fmt.Sprint(j)})
				}
				u.db.Current = current
				id := u.now().ID
				u.moveQueue(from, to)
				if u.now().ID != id || u.db.Queue[to].ID != fmt.Sprint(from) {
					t.Fatalf("%d to %d while playing %d", from, to, current)
				}
			}
		}
	}
}
