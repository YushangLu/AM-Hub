package desktop

import (
	"encoding/json"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"image"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

// The clock advances by 1/60 s. Wall time includes building the frame, routing
// input and submitting GPU work. This is not a display refresh rate benchmark.
func TestFrameCost(t *testing.T) {
	dir := os.Getenv("MUSICDL_FRAME_FIXTURE")
	if dir == "" {
		t.Skip("requires the public charts fixture")
	}
	data, e := os.ReadFile(filepath.Join(dir, "chart.json"))
	if e != nil {
		t.Fatal(e)
	}
	var p Page
	if json.Unmarshal(data, &p) != nil || len(p.Songs) < 8 || len(p.Playlists) < 3 || len(p.Albums) < 6 {
		t.Fatal("fixture")
	}
	size := image.Pt(1340, 848)
	w, e := headless.NewWindow(size.X, size.Y)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Release()
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.readOnly = true
	// Use the same decoded in-memory cover for each row; isolate the cost
	// of layout and painting from network fetches and the disk cache.
	art := image.NewRGBA(image.Rect(0, 0, 432, 432))
	for j := 3; j < len(art.Pix); j += 4 {
		art.Pix[j] = 255
	}
	for i := range p.Songs {
		p.Songs[i].Cover = "embedded:perf"
	}
	for i := range p.Albums {
		p.Albums[i].Cover = "embedded:perf"
	}
	for i := range p.Playlists {
		p.Playlists[i].Cover = "embedded:perf"
	}
	u.imgs.store("embedded:perf", art, accent)
	u.screen = screen{Key: "discover", Tab: "songs", Data: p}
	u.db.Queue = p.Songs
	u.db.Current = 0
	var ops op.Ops
	var router input.Router
	clock := time.Now()
	frame := func() time.Duration {
		start := time.Now()
		clock = clock.Add(time.Second / 60)
		ops.Reset()
		g := layout.Context{Constraints: layout.Exact(size), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: router.Source(), Ops: &ops, Now: clock}
		u.draw(g)
		router.Frame(&ops)
		if e := w.Frame(&ops); e != nil {
			t.Fatal(e)
		}
		u.commit()
		return time.Since(start)
	}
	t.Log("first discovery", frame())
	for range 15 {
		frame()
	}
	var samples []time.Duration
	for i := 0; i < 360; i++ {
		switch i % 120 {
		case 0:
			u.showQueue(true)
		case 17:
			u.showQueue(false)
		case 34:
			u.full = true
			u.playerTab = "queue"
		case 55:
			u.stage.modeFrom = 0
			u.db.Vinyl = true
			u.stage.modeAt = clock
		case 76:
			u.stage.modeFrom = 1
			u.db.Vinyl = false
			u.stage.modeAt = clock
		case 97:
			u.full = false
		}
		d := frame()
		if i == 55 {
			t.Log("first vinyl", d)
		}
		samples = append(samples, d)
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	t.Logf("360 frames: median=%v p95=%v max=%v over16.67ms=%d", samples[179], samples[341], samples[359], 360-sort.Search(360, func(i int) bool { return samples[i] > time.Second/60 }))
}
