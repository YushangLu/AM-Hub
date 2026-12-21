package desktop

import (
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// Render pages from anonymous public catalog fixtures when a local fixture directory is specified.
func TestEditorialFrames(t *testing.T) {
	dir := os.Getenv("MUSICDL_EDITORIAL_TEST")
	if dir == "" {
		t.Skip("requires public metadata fixtures")
	}
	u := newUI(dir, func() {})
	defer u.shutdown()
	u.readOnly = true
	u.db.ReduceMotion = true
	w, e := headless.NewWindow(1360, 880)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Release()
	var ops op.Ops
	var router input.Router
	draw := func() {
		ops.Reset()
		u.draw(layout.Context{Constraints: layout.Exact(image.Pt(1360, 880)), Now: time.Now(), Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}})
		router.Frame(&ops)
	}
	for _, item := range [][3]string{{"usdiscover", "discover", "songs"}, {"uscharts", "charts", "overview"}, {"ussearch", "categories", "songs"}, {"cnsearch", "categories", "songs"}, {"cncategory", "category", "songs"}, {"cndiscover", "discover", "songs"}} {
		data, e := os.ReadFile(filepath.Join(dir, item[0]+".fixture"))
		if e != nil {
			t.Fatal(e)
		}
		u.screen = screen{Key: item[1], Tab: item[2]}
		if e = json.Unmarshal(data, &u.screen.Data); e != nil {
			t.Fatal(e)
		}
		draw()
		until := time.Now().Add(24 * time.Second)
		for time.Now().Before(until) {
			pending := 0
			for _, a := range u.imgs.items {
				if a.pic.Size().X == 0 && a.failed.IsZero() {
					pending++
				}
			}
			if pending == 0 && u.imgs.disc.Size().X != 0 {
				break
			}
			time.Sleep(60 * time.Millisecond)
			draw()
		}
		draw()
		if item[1] == "categories" {
			for _, cd := range u.screen.Data.Categories {
				if a := u.imgs.items[cd.Cover]; a != nil && a.pic.Size().X == 0 {
					t.Log("Cover not ready", cd.Title, !a.failed.IsZero())
				}
			}
		}
		if e := w.Frame(&ops); e != nil {
			t.Fatal(e)
		}
		img := image.NewRGBA(image.Rect(0, 0, 1360, 880))
		if e := w.Screenshot(img); e != nil {
			t.Fatal(e)
		}
		f, e := os.Create(filepath.Join(dir, item[0]+".png"))
		if e != nil {
			t.Fatal(e)
		}
		if e = png.Encode(f, img); e != nil {
			t.Fatal(e)
		}
		f.Close()
		t.Log(item[0])
	}
}
