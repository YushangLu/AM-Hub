package desktop

import (
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/YushangLu/AM-Hub/internal/player"
	"image"
	"math"
	"testing"
	"time"
)

func TestTimeline(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.db.ReduceMotion = true
	u.db.OfflineLyrics = true
	u.db.Queue = []T{{ID: "sample", Title: "测试音轨", Seconds: 120}}
	u.db.Current = 0
	u.full = true
	u.playerTab = "lyrics"
	u.buffering = true
	u.lines = []player.Line{{At: 0, Text: "A"}, {At: 30, Text: "B"}, {At: 60, Text: "C"}, {At: 90, Text: "D"}}
	u.lyricSynced = true
	u.lyrTrack = "sample"
	var ops op.Ops
	var router input.Router
	frame := func() {
		ops.Reset()
		u.draw(layout.Context{Constraints: layout.Exact(image.Pt(1340, 848)), Now: time.Now(), Source: router.Source(), Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}})
		router.Frame(&ops)
		u.commit()
	}
	send := func(kind pointer.Kind, x, y float32, held bool) {
		ev := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: f32.Pt(x, y)}
		if held {
			ev.Buttons = pointer.ButtonPrimary
		}
		router.Queue(ev)
		frame()
		frame()
	}
	click := func(x, y float32) {
		send(pointer.Move, x, y, false)
		send(pointer.Press, x, y, true)
		send(pointer.Release, x, y, false)
	}
	frame()
	rail := u.hits["barseek"].bounds
	x, y := float32(rail.x+40), float32(rail.y+10)
	end := float32(rail.x) + float32(rail.w)*.525
	send(pointer.Move, x, y, false)
	send(pointer.Press, x, y, true)
	send(pointer.Move, end, y-32, true)
	if !u.stage.scrubbing || u.stage.lastLine != 2 || u.pendingSeek != 0 {
		t.Fatalf("preview %+v %v %v", u.stage.lastLine, u.stage.scrubbing, u.pendingSeek)
	}
	send(pointer.Release, end, y-32, false)
	if u.pendingSeek < 62 || u.pendingSeek > 64 || u.stage.scrubbing {
		t.Fatal("drag release outside rail", u.pendingSeek)
	}
	cx, cy := centerHit(t, u, "sleeve")
	click(cx, cy)
	if !u.db.Vinyl {
		t.Fatal("tap to switch")
	}
	send(pointer.Move, cx, cy-185, false)
	send(pointer.Press, cx, cy-185, true)
	send(pointer.Move, cx+185, cy, true)
	if !u.stage.scrubbing || math.Abs(u.stage.preview-30) > .5 {
		t.Fatal("platter angle", u.stage.preview)
	}
	send(pointer.Release, cx+185, cy, false)
	if math.Abs(u.pendingSeek-30) > .5 {
		t.Fatal("turn to seek", u.pendingSeek)
	}
	u.jump(30)
	frame()
	click(centerHit(t, u, "lyric2"))
	if u.pendingSeek != 60 {
		t.Fatal("jump to timestamp", u.pendingSeek)
	}
	_, items := u.lyricMenu()
	for _, v := range items {
		if v.title == "歌词延后" {
			v.fn()
			break
		}
	}
	if u.lineAt(60.1) != 1 || u.lineAt(60.25) != 2 || u.db.LyricOffsets["sample"] != 200 {
		t.Fatal("lyrics calibration", u.lyricShift)
	}
	u.clearLyrics()
	if u.lyricShift != 0 || len(u.lines) != 0 {
		t.Fatal("late state left behind")
	}
}
