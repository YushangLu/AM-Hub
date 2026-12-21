package main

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
)

func TestLanguagePreference(t *testing.T) {
	dir := t.TempDir()
	u := newUI(dir, func() {})
	defer u.shutdown()
	defer locale.Set("auto")
	u.screen = screen{Key: "favs"}
	if u.db.Language != "" && u.db.Language != "auto" {
		t.Fatal("must follow system by default")
	}
	region := u.db.Preferences.Region
	for _, test := range []struct {
		option      int
		value, want string
	}{{2, "en", "Settings"}, {1, "zh", "设置"}, {2, "en", "Settings"}} {
		u.drawer = "settings"
		_, actions := u.actions()
		found := false
		for _, a := range actions {
			if a.title == "语言" {
				found = true
				a.fn()
				if len(u.choices) != 3 {
					t.Fatal("language options")
				}
				u.choices[test.option].fn()
				break
			}
		}
		if !found || u.db.Language != test.value || tr("设置") != test.want || u.db.Preferences.Region != region {
			t.Fatal("language change failed", u.db.Language)
		}
	}
	u.save()
	db, err := readRecord(dir)
	if err != nil || db.Language != "en" {
		t.Fatal("language not saved", err)
	}
	if tr("添加 2 首歌曲到「下载」") != "Add 2 songs to “下载”" {
		t.Fatal("playlist title changed")
	}
	if normalizeSpacing("每日\u00a0Top\u202f100") != "每日 Top 100" {
		t.Fatal("unexpected spacing")
	}
}
func TestLocalizedLibraryFits(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	defer locale.Set("auto")
	u.screen = screen{Key: "favs"}
	u.db.ReduceMotion = true
	for _, lang := range []string{"en", "zh"} {
		locale.Set(lang)
		for _, scale := range []float32{1, 1.25, 1.5, 2} {
			var ops op.Ops
			var router input.Router
			u.draw(layout.Context{Ops: &ops, Now: time.Now(), Source: router.Source(), Constraints: layout.Exact(image.Pt(int(820*scale), int(560*scale))), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}})
			last := u.hits["source:cloud:recent"]
			if last == nil || last.frame != u.frame || last.bounds.x+last.bounds.w > u.W-u.margin {
				t.Fatalf("%s @ %g invalid last tab %#v", lang, scale, last)
			}
		}
	}
}

func TestBilingualHeadings(t *testing.T) {
	dir := os.Getenv("AMHUB_HEADINGS")
	if dir == "" {
		t.Skip("optional rendering at 150% scale")
	}
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	defer locale.Set("auto")
	u.db.ReduceMotion = true
	w, err := headless.NewWindow(1000, 450)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Release()
	var router input.Router
	var ops op.Ops
	u.g = layout.Context{Ops: &ops, Now: time.Now(), Source: router.Source(), Constraints: layout.Exact(image.Pt(1000, 450)), Metric: unit.Metric{PxPerDp: 1.5, PxPerSp: 1.5}}
	u.scale = 1.5
	u.W = 1600
	u.H = 950
	u.box(R{0, 0, 668, 300}, 0, bg)
	for i, s := range []string{"每日 Top 100", "每周热门 100 首", "Apple Music 独家", "R&B / 灵魂乐", "播放列表"} {
		for j, lang := range []string{"zh", "en"} {
			locale.Set(lang)
			u.sectionLink(R{20 + 320*j, 8 + i*55, 295, 50}, lang+s, s, func() {})
		}
	}
	if err := w.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	im := image.NewRGBA(image.Rect(0, 0, 1000, 450))
	if e := w.Screenshot(im); e != nil {
		t.Fatal(e)
	}
	f, e := os.Create(filepath.Join(dir, "headings.png"))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e := png.Encode(f, im); e != nil {
		t.Fatal(e)
	}
}
