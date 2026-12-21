package desktop

import (
	"context"
	"errors"
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/YushangLu/AM-Hub/internal/catalog"
	"github.com/YushangLu/AM-Hub/internal/model"
	"image"
	"math"
	"testing"
	"time"
)

func TestReconnectBackoff(t *testing.T) {
	for _, test := range []struct {
		e error
		n int
	}{{catalog.ErrRateLimited, 1}, {context.Canceled, 1}, {catalog.ErrUnauthorized, 2}, {errors.New("not ready"), 3}} {
		n := 0
		e := connectLibrary(context.Background(), func() error {
			n++
			if n == 3 {
				return nil
			}
			return test.e
		}, []time.Duration{0, 0, 0})
		if n != test.n || (n == 3) != (e == nil) {
			t.Fatal(test, n, e)
		}
	}
}
func TestVolumeWheel(t *testing.T) {
	for _, delta := range []float64{-120, -75, 75, 120, 600} {
		if math.Abs(wheelVolume(.06, delta)-.06) > .010001 {
			t.Fatal("low-level step")
		}
	}
	if wheelVolume(0, 120) != 0 || wheelVolume(1, -120) != 1 {
		t.Fatal("limits")
	}
}
func TestInspectMenuAndPlaylist(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.db.ReduceMotion = true
	u.screen = screen{Key: "search", Tab: "songs", Data: Page{Kind: "album", Title: "test", URL: "https://music.apple.com/us/library/album/l.sample", Songs: []T{{ID: "unpublished", Title: "第一首"}}}}
	var ops op.Ops
	var router input.Router
	frame := func() {
		ops.Reset()
		u.draw(layout.Context{Constraints: layout.Exact(image.Pt(1320, 840)), Now: time.Now(), Source: router.Source(), Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}})
		router.Frame(&ops)
		u.commit()
	}
	tap := func(id string) {
		t.Helper()
		x, y := centerHit(t, u, id)
		p := f32.Pt(x, y)
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p}, pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		frame()
		frame()
	}
	frame()
	tap("pageMenu")
	if u.drawer != "detail" {
		t.Fatal("album actions")
	}
	tap("detail-item0")
	if u.drawer != "inspect" || len(u.inspect.rows) != 1 || u.inspect.rows[0].detail == "" {
		t.Fatal("no response", u.drawer)
	}
	end := time.Now().Add(time.Second)
	for time.Now().Before(end) && u.inspect.done == 0 {
		frame()
		time.Sleep(time.Millisecond)
	}
	if u.inspect.failed != 1 {
		t.Fatal("missing error for unreleased song")
	}
	frame()
	tap("inspect-item0")
	if u.drawer != "inspect" {
		t.Fatal("retry dismissed panel")
	}
	tap("panel-back")
	if u.drawer != "detail" || u.inspect.cancel != nil {
		t.Fatal("stale inspection")
	}
	u.closePop()
	p := Page{URL: "https://music.apple.com/us/library/playlist/p.test", Editable: true, Kind: "playlist", Songs: []T{{ID: "123", Title: "Song", LibraryID: "i.test"}}, PlaylistArt: &model.PlaylistArt{ID: "p.test", Complete: true}}
	u.screen.Data = p
	frame()
	u.rowMenu(p.Songs[0])
	has := func() bool {
		_, rows := u.actions()
		for _, r := range rows {
			if r.title == "从此歌单移出" {
				return true
			}
		}
		return false
	}
	if !has() {
		t.Fatal("missing removal")
	}
	u.queueMenu(0, p.Songs[0])
	if has() {
		t.Fatal("queue may not remove from library")
	}
	u.screen.Data.Editable = false
	u.rowMenu(p.Songs[0])
	if has() {
		t.Fatal("read only")
	}
}
