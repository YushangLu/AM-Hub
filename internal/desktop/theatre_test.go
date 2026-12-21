package desktop

import (
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/YushangLu/AM-Hub/internal/player"
	"image"
	"testing"
	"time"
)

func TestTheatreActions(t *testing.T) {
	dir := t.TempDir()
	u := newUI(dir, func() {})
	defer u.shutdown()
	u.db.ReduceMotion = true
	u.db.OfflineLyrics = true
	u.screen = screen{Key: "charts", Tab: "overview", Data: Page{Kind: "charts", Region: "us", Title: "排行榜", Songs: []T{{ID: "1", Title: "A", Seconds: 195}}, Cities: []Card{{ID: "pl.2", Title: "B", Kind: "playlist"}}, Albums: []Card{{ID: "3", Title: "C", Kind: "album"}}}}
	u.db.Queue = append([]T(nil), u.screen.Data.Songs...)
	u.db.Current = 0
	u.lyrTrack = u.now().ID
	u.lines = []player.Line{{At: 0, Text: "第一句"}, {At: 22, Text: "第二句"}}
	u.lyricSynced = true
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

	press := func(name key.Name, mods key.Modifiers) {
		router.Queue(key.Event{Name: name, State: key.Press, Modifiers: mods})
		frame(16)
		frame(16)
	}
	frame(0)
	tap("tabcities")
	if u.screen.Tab != "cities" {
		t.Fatal("cities tab", u.screen.Tab)
	}
	tap("chartHome")
	if u.screen.Tab != "overview" {
		t.Fatal("overview", u.screen.Tab)
	}
	tap("chartGenre")
	if u.drawer != "options" || len(u.choices) < 10 {
		t.Fatal("genre chooser")
	}
	press(key.NameEscape, 0)
	press(key.NameF11, 0)
	if !u.theatre.active || !u.isNight() || !u.full {
		t.Fatal("F11 did not open the theatre")
	}
	tap("scene1")
	if u.isNight() || u.db.TheatreStyle != "press" || u.db.Current != 0 || u.db.Vinyl {
		t.Fatal("switch changed the queue or the windowed player")
	}
	press("Q", key.ModCtrl)
	if u.playerTab != "queue" {
		t.Fatal("queue hotkey")
	}
	press(key.NameEscape, 0)
	if u.playerTab != "lyrics" || !u.theatre.active {
		t.Fatal("queue did not close independently")
	}
	tap("sleeve")
	if !u.isNight() {
		t.Fatal("tap to swap styles")
	}
	tap("scene1")
	tap("endFull")
	if u.full || u.theatre.active || u.screen.Tab != "overview" {
		t.Fatal("exit did not restore browsing")
	}
	u.full = true
	u.playerTab = "queue"
	frame(16)
	press(key.NameF11, 0)
	if !u.theatre.active || u.isNight() {
		t.Fatal("style not remembered")
	}
	press(key.NameEscape, 0)
	if u.theatre.active || !u.full || u.playerTab != "queue" {
		t.Fatal("previous player not restored")
	}
	u.save()
	rec, err := readRecord(dir)
	if err != nil || rec.TheatreStyle != "press" {
		t.Fatal("saved style", err)
	}
	u.quit() // cancel catalog IO before testing public navigation
	u.full = false
	frame(64)
	tap("browseCategories")
	if u.screen.Key != "categories" {
		t.Fatal("search landing not opened", u.screen.Key)
	}
	u.serial++
	u.screen = screen{Key: "categories", Data: Page{Region: "us", Categories: []Card{{ID: "42", Title: "流行", Kind: "category"}}}}
	frame(16)
	frame(16)
	tap("category:42")
	frame(16)
	if u.screen.Key != "category" || u.screen.Query != "42" {
		t.Fatal("category navigation or focus", u.screen.Key, u.screen.Query)
	}
}
func TestTheatreRects(t *testing.T) {
	for _, size := range [][2]int{{820, 560}, {1152, 648}, {1920, 1080}, {2560, 1080}, {3840, 2160}} {
		for _, press := range []bool{true, false} {
			l := theatreGeometry(size[0], size[1], press)
			for _, r := range []R{l.cover, l.reading, l.info} {
				if r.x < 0 || r.w <= 0 || r.y < l.header || r.h <= 0 || r.x+r.w > size[0] || r.y+r.h > l.foot {
					t.Fatal(size, press, r, l)
				}
			}
			if press && l.reading.x+l.reading.w >= l.cover.x || !press && l.cover.x+l.cover.w >= l.reading.x {
				t.Fatal("lyrics overlap artwork", size, press)
			}
		}
	}
}
