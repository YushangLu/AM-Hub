package desktop

import (
	"encoding/json"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"github.com/YushangLu/AM-Hub/internal/player"
)

// Optional silent preview, rendered by the app with a controlled music clock.
// Uses the public chart fixture and an original test verse. Never calls Play.
func TestMotionPreview(t *testing.T) {
	out := os.Getenv("MUSICDL_MOTION_PREVIEW")
	fixture := os.Getenv("MUSICDL_DESIGN_TEST")
	if out == "" || fixture == "" {
		t.Skip("optional preview")
	}
	temp := t.TempDir()
	if e := os.CopyFS(filepath.Join(temp, "covers"), os.DirFS(filepath.Join(fixture, "covers"))); e != nil {
		t.Fatal(e)
	}
	u := newUI(temp, func() {})
	u.readOnly = true
	defer u.shutdown()

	data, e := os.ReadFile(filepath.Join(fixture, "chart.json"))
	if e != nil {
		t.Fatal(e)
	}
	var p Page
	if json.Unmarshal(data, &p) != nil || len(p.Songs) == 0 {
		t.Fatal("fixture")
	}
	u.screen = screen{Key: "discover", Loading: true, Tab: "songs"}
	for _, t := range p.Songs[:min(10, len(p.Songs))] {
		u.imgs.get(t.Cover)
	}
	for _, a := range p.Albums[:min(7, len(p.Albums))] {
		u.imgs.get(a.Cover)
	}
	for _, a := range p.Playlists[:min(3, len(p.Playlists))] {
		u.imgs.get(a.Cover)
	}
	limit := time.Now().Add(6 * time.Second)
	for len(u.pending) < len(u.imgs.items)+2 && time.Now().Before(limit) {
		time.Sleep(25 * time.Millisecond)
	}
	for len(u.pending) > 0 {
		(<-u.pending)()
	}
	u.db.Queue = append([]T{{ID: "sample", Title: "穿过凌晨的海", Artist: "AM Hub  ·  同步歌词演示", Album: "沿海列车", Seconds: 195, Path: "sample.m4a", Cover: "embedded:demo"}}, p.Songs[:min(10, len(p.Songs))]...)
	art := image.NewRGBA(image.Rect(0, 0, 640, 640))
	scenery := coast(0)
	for y := range 640 {
		for x := range 640 {
			art.SetRGBA(x, y, scenery.RGBAAt(415+x, y))
		}
	}
	u.imgs.store("embedded:demo", art, accent)
	u.db.Current = 0
	u.lyrTrack = "sample"
	u.lyricSource = "本地"
	u.lyricSynced = true
	for j, text := range []string{"灯火没入远山", "谁把夜色对折", "收进你的口袋", "我听见窗外的风", "吹过空白的站台", "穿过凌晨的海", "天光落在你肩上", "车窗里有一座城", "一半睡着，一半醒来", "听海浪一声声", "把昨天推向远方"} {
		u.lines = append(u.lines, player.Line{At: float64(j*2 + 30), Text: text})
	}
	const W, H = 1340, 848
	win, e := headless.NewWindow(W, H)
	if e != nil {
		t.Fatal(e)
	}
	defer win.Release()
	proc := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-f", "rawvideo", "-pix_fmt", "rgba", "-video_size", "1340x848", "-framerate", "60", "-i", "pipe:0", "-an", "-vcodec", "libx264", "-threads", "3", "-preset", "fast", "-crf", "17", "-pix_fmt", "yuv420p", "-movflags", "+faststart", out)
	proc.Stderr = os.Stderr
	in, e := proc.StdinPipe()
	if e != nil {
		t.Fatal(e)
	}
	if e = proc.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() {
		in.Close()
		if e := proc.Wait(); e != nil {
			t.Error(e)
		}
	}()
	var router input.Router
	var ops op.Ops
	imageBuffer := image.NewRGBA(image.Rect(0, 0, W, H))
	u.W = W
	u.H = H
	u.scale = 1
	start := time.Now()
	for frame := range 720 {
		ops.Reset()
		now := start.Add(time.Duration(frame) * time.Second / 60)
		g := layout.Context{Constraints: layout.Exact(image.Pt(W, H)), Now: now, Source: router.Source(), Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
		u.g = g
		u.frame++
		u.overlay = false
		u.progress = player.State{Playing: true, Duration: 195, Position: 35.5 + float64(frame)/60}
		u.tip = ""
		pointerAt := func(kind pointer.Kind, x, y int) {
			ev := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: f32.Pt(float32(x), float32(y)), Time: now.Sub(start)}
			if kind != pointer.Release {
				ev.Buttons = pointer.ButtonPrimary
			}
			router.Queue(ev)
		}
		switch frame {
		case 36:
			u.screen = screen{Key: "discover", Data: p, Tab: "songs"}
		case 88:
			u.navigate("charts", "")
			u.deck.navAt = now
		case 138:
			u.navigate("back", "")
			u.deck.navAt = now
		case 167:
			pointerAt(pointer.Press, 500, 226)
		case 200:
			pointerAt(pointer.Release, 203, 226)
		case 235:
			u.showQueue(true)
		case 287:
			u.showQueue(false)
		case 306:
			pointerAt(pointer.Press, 86, 805)
		case 332:
			pointerAt(pointer.Release, 86, 262)
		case 334:
			u.acceptSleeve(u.detail.serial, art, paint.NewImageOp(art))
		case 358:
			pointerAt(pointer.Press, 232, 333)
		case 434:
			pointerAt(pointer.Release, 338, 280)
		case 450:
			router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(615, 560), Time: now.Sub(start)})
		case 462:
			u.toggleVinyl()
			u.stage.modeAt = now
		case 590:
			u.toggleVinyl()
			u.stage.modeAt = now
		case 640:
			pointerAt(pointer.Press, 214, 47)
		case 668:
			pointerAt(pointer.Release, 214, 652)
		}
		if frame > 306 && frame < 332 {
			f := float64(frame-306) / 26
			pointerAt(pointer.Move, 86, 805-int(543*f*f*(3-2*f)))
		}
		if frame > 640 && frame < 668 {
			f := float64(frame-640) / 28
			pointerAt(pointer.Move, 214, 47+int(605*f*f*(3-2*f)))
		}
		if frame > 167 && frame < 200 {
			pointerAt(pointer.Move, 500-(frame-167)*9, 226)
		}
		if frame >= 381 && frame < 434 {
			pointerAt(pointer.Move, 232+(frame-380)*2, 333-(frame-380))
		}
		u.present(g)
		router.Frame(&ops)
		u.commit()
		if frame == 200 {
			if u.hero != 1 {
				t.Fatal("poster did not follow drag")
			}

		}
		if frame == 319 && (u.deck.openProgress < .34 || u.deck.openProgress > .38) {
			t.Fatalf("lift: %v", u.deck.openProgress)
		}
		if frame == 711 && (u.full || u.deck.openProgress != 0) {
			t.Fatal("player did not close")
		}
		if frame == 400 && !u.detail.magnify {
			t.Fatal("long press did not show detail")
		}
		if frame == 437 && (u.db.Vinyl || u.detail.magnify) {
			t.Fatal("release changed the player mode")
		}
		if e = win.Frame(&ops); e != nil {
			t.Fatal(e)
		}
		if e = win.Screenshot(imageBuffer); e != nil {
			t.Fatal(e)
		}
		if frame == 193 && imageBuffer.RGBAAt(691, 313) == imageBuffer.RGBAAt(27, 313) {
			t.Fatal("empty space during poster drag")
		}
		if _, e = in.Write(imageBuffer.Pix); e != nil {
			t.Fatal(e)
		}
	}
}
