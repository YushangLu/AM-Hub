package desktop

import (
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"image"
	"math"
	"testing"
	"time"
)

func TestSpringConsistency(t *testing.T) {
	for _, rate := range []float64{28, 33, 41, 60} {
		var one spring
		one.advance(1, rate, .15)
		for _, hz := range []int{60, 120, 144} {
			var many spring
			for step := range hz {
				many.advance(1, rate, .15/float64(hz))
				if step > 0 && many.x > 1 {
					t.Fatal("overshoot")
				}
			}
			if math.Abs(many.x-one.x) > 1e-10 || math.Abs(many.v-one.v) > 1e-10 {
				t.Fatal(rate, hz, one, many)
			}
		}
	}
}
func TestLiftMotion(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.db.OfflineLyrics = true
	u.screen = screen{Key: "discover", Tab: "songs"}
	for i := range 14 {
		u.screen.Data.Albums = append(u.screen.Data.Albums, Card{ID: string(rune('a' + i)), Title: "专辑", Kind: "album"})
	}
	u.screen.Data.Playlists = []Card{{Title: "歌单一"}, {Title: "歌单二"}}
	u.db.Queue = []T{{ID: "1", Title: "第一首"}, {ID: "2", Title: "第二首"}, {ID: "3", Title: "第三首"}}
	u.db.Current = 0
	u.lyrTrack = "1"
	var router input.Router
	var ops op.Ops
	at := time.Now()
	frame := func(ms int) {
		at = at.Add(time.Duration(ms) * time.Millisecond)
		ops.Reset()
		u.draw(layout.Context{Ops: &ops, Now: at, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1.5, PxPerSp: 1.5}, Constraints: layout.Exact(image.Pt(1500, 1050))})
		router.Frame(&ops)
		u.commit()
	}
	send := func(kind pointer.Kind, x, y float32) {
		e := pointer.Event{Source: pointer.Mouse, Kind: kind, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)}
		if kind == pointer.Release {
			e.Buttons = 0
		}
		router.Queue(e)
		frame(16)
	}
	frame(1)
	x, y := centerHit(t, u, "now")
	send(pointer.Press, x, y)
	send(pointer.Move, x, y-309)
	if p := u.deck.openProgress; math.Abs(p-206./float64(u.H-transportH)) > .002 {
		t.Fatalf("lift lag %.3f", p)
	}
	send(pointer.Move, x, y-4)
	send(pointer.Release, x, y)
	frame(420)
	if u.full || u.deck.openProgress != 0 || u.started {
		t.Fatal("cancelled lift opened player")
	}
	send(pointer.Press, x, y)
	send(pointer.Move, x, y-567)
	send(pointer.Release, x, y-567)
	frame(420)
	if !u.full || u.deck.openProgress != 1 {
		t.Fatalf("opening failed %+v %.3f", u.deck.gesture, u.deck.openProgress)
	}
	send(pointer.Press, 290, 54)
	send(pointer.Move, 290, 633)
	send(pointer.Release, 290, 633)
	frame(420)
	if u.full || u.deck.openProgress != 0 {
		t.Fatalf("collapse failed %+v %.3f", u.deck.gesture, u.deck.openProgress)
	}
	x, y = centerHit(t, u, "swipealbums")
	for range 5 {
		router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(x, y), Scroll: f32.Pt(6, 0)})
		frame(8)
	}
	if pos := u.deck.shelves[0].position; pos <= 0 || pos > .2 {
		t.Fatal("small horizontal scroll jumped", pos)
	}
	frame(140)
	frame(350)
	if u.deck.shelves[0].position != 0 {
		t.Fatal("shelf snap")
	}
	u.pop("settings")
	frame(1)
	frame(100)
	if u.panel.reveal.x <= 0 || u.panel.reveal.x >= 1 {
		t.Fatal("settings transition")
	}
	u.dismissPanel()
	frame(16)
	frame(275)
	if u.drawer != "" {
		t.Fatal("dismiss")
	}
	u.queueMenu(2, u.db.Queue[2])
	_, choices := u.actions()
	for _, a := range choices {
		if a.icon == "nextup" {
			a.fn()
			break
		}
	}
	if len(u.db.Queue) != 3 || u.db.Queue[1].ID != "3" || u.now().ID != "1" {
		t.Fatal("queue item duplicated or current replaced")
	}
}
func TestClockIsBoundedByAudio(t *testing.T) {
	var clock rotationClock
	now := time.Now()
	if clock.read(now, 11, true) != 11 {
		t.Fatal("first sample")
	}
	p := clock.read(now.Add(16*time.Millisecond), 11, true)
	if p <= 11 || p >= 11.032 {
		t.Fatal("rotation skipped time between samples", p)
	}
	for j := 2; j < 16; j++ {
		p = clock.read(now.Add(time.Duration(j)*16*time.Millisecond), 11, true)
	}
	if p != 11.04 {
		t.Fatal("advanced during stall", p)
	}
	if clock.read(now.Add(260*time.Millisecond), 11, false) != 11 {
		t.Fatal("pause")
	}
	if clock.read(now.Add(270*time.Millisecond), 41, true) != 41 || clock.read(now.Add(278*time.Millisecond), 7, true) != 7 {
		t.Fatal("seek")
	}
}
