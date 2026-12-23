package desktop

import (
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
	"github.com/YushangLu/AM-Hub/internal/locale"
	"github.com/YushangLu/AM-Hub/internal/player"
)

// Use the player's own landscape plates, with no network or signed-in profile.
func listeningSample(u *UI, color int) {
	u.db.OfflineLyrics = true
	u.db.Current = 0
	u.db.Queue = []T{{ID: "coast", Title: "穿过凌晨的海", Artist: "旷野电台", Album: "沿海列车", Seconds: 235, Cover: "embedded:coast"}}
	if color >= 0 {
		im := coast(color)
		art := im.SubImage(image.Rect(391, 0, 1031, 640)).(*image.RGBA)
		u.imgs.store("embedded:coast", art, coverTone(art))
	} else {
		u.db.Queue[0].Cover = ""
	}
	u.lines = nil
	for i, s := range []string{"灯火没入远山", "谁把夜色对折", "收进你的口袋", "我听见窗外的风", "吹过空白的站台", "穿过凌晨的海", "天光落在你肩上", "车窗里有一座城", "一半睡着，一半醒来", "听海浪一声声", "把昨天推向远方"} {
		u.lines = append(u.lines, player.Line{At: float64(3 + i*14), Text: s})
	}
	u.lyricSynced = true
	u.lyricOffset = -1
	u.lyrTrack = "coast"
	u.progress = player.State{Playing: true, Duration: 235, Position: 81, Signal: player.Signal{Codec: "ALAC", Rate: 44100, Bits: 24}}
}
func TestTheatreScreens(t *testing.T) {
	dir := os.Getenv("AMHUB_SCENES")
	if dir == "" {
		t.Skip("optional fullscreen renders")
	}
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	defer locale.Set("auto")
	u.db.ReduceMotion = true
	u.readOnly = true
	u.full = true
	u.theatre.active = true
	u.deck.openProgress = 1
	u.started = true
	for _, spec := range []struct {
		name        string
		w, h, plate int
		scale       float32
		controls    bool
	}{
		{"listening", 1600, 900, 0, 1, false},
		{"controls", 1600, 900, 0, 1, true},
		{"words", 1280, 800, -1, 1, false},
		{"instrumental", 1440, 900, 1, 1, false},
		{"portrait", 820, 1180, 2, 1, true},
		{"wide", 2160, 900, 1, 1, false},
		{"queue", 1340, 848, 0, 1, true},
		{"long", 1230, 840, 1, 1.5, true},
		{"empty", 820, 560, -1, 1, true},
		{"no-lyrics", 820, 560, 1, 1, true},
	} {
		t.Run(spec.name, func(t *testing.T) {
			locale.Set("zh")
			listeningSample(u, spec.plate)
			u.playerTab = "lyrics"
			switch spec.name {
			case "instrumental":
				u.lines = []player.Line{{At: -1, Text: "纯音乐"}}
				u.db.Queue[0].Title = "日暮未央"
			case "words":
				u.db.Queue[0].Title = "不知名的海岸"
				u.lines[5].Text = "不知名的海岸"
			case "queue":
				u.playerTab = "queue"
				for i, line := range u.lines[1:] {
					item := u.db.Queue[0]
					item.ID = line.Text
					item.Title = line.Text
					item.Seconds += float64(3 * i)
					u.db.Queue = append(u.db.Queue, item)
				}
			case "long", "wide":
				locale.Set("en")
				u.db.Queue[0].Title = "The Last Train to the Coast (Live at the Observatory)"
				u.db.Queue[0].Artist = "The Paper Lanterns & June Harper"
				for i, s := range []string{"In a window full of stars", "You wrote a name in the dark", "Every quiet street", "And we waited for the light", "Across the violet sky", "Meet me where the sea begins", "All the lights along the coast", "Falling into blue", "You and I will find our way back home"} {
					u.lines[i].Text = s
				}
				if spec.name == "long" {
					u.lines[5].Text = "Meet me where the sea begins and the last light falls on the water"
				}
			case "empty":
				u.db.Queue = nil
				u.db.Current = -1
				u.lines = nil
				u.progress = player.State{}
			case "no-lyrics":
				u.lines = nil
			}
			now := time.Now()
			u.theatre.lastInput = now
			if !spec.controls {
				u.theatre.lastInput = now.Add(-6 * time.Second)
			}
			w, err := headless.NewWindow(spec.w, spec.h)
			if err != nil {
				t.Fatal(err)
			}
			defer w.Release()
			var router input.Router
			var ops op.Ops
			size := image.Pt(spec.w, spec.h)
			g := layout.Context{Constraints: layout.Exact(size), Ops: &ops, Now: now, Metric: unit.Metric{PxPerDp: spec.scale, PxPerSp: spec.scale}, Source: router.Source()}
			u.g = g
			u.W, u.H = int(float32(spec.w)/spec.scale), int(float32(spec.h)/spec.scale)
			u.scale = spec.scale
			u.frame++
			u.present(g)
			router.Frame(&ops)
			if err = w.Frame(&ops); err != nil {
				t.Fatal(err)
			}
			im := image.NewRGBA(image.Rectangle{Max: size})
			if err = w.Screenshot(im); err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(filepath.Join(dir, spec.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err = png.Encode(f, im); err != nil {
				t.Fatal(err)
			}
		})
	}
}
