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

func TestEnglishStatusesAndHeadings(t *testing.T) {
	locale.Set("en")
	defer locale.Set("auto")
	for source, expected := range map[string]string{
		"正在接收音频":                                "Receiving audio",
		"暂时无法连接到本机服务":                           "Local service temporarily unavailable",
		"已保存 3 项 · ALAC · 24 位 / 96 kHz · 自动适配": "Saved 3 items · ALAC · 24-bit / 96 kHz · Adaptive",
		"本地 · ALAC · 16 位 · 44.1 kHz":           "Local · ALAC · 16-bit · 44.1 kHz",
		"独占 · ALAC":                             "Exclusive · ALAC",
		"2026 热门歌曲":                             "Top Songs of 2026",
		"90 年代":                                 "90s",
		"国语流行":                                  "Mandopop",
		"混入  ·  下载":                             "Mixing  ·  下载",
		"仅从此歌单移出「下载」。保留资料库和下载文件。":  "Remove “下载” from this playlist only. Keep library and downloads.",
		"已导出 歌词 · 下载.lrc":          "Exported 歌词 · 下载.lrc",
		"已提交 2 首，其余未完成。请求频繁，请稍后重试": "2 submitted. Remaining items failed. " + tr("请求频繁，请稍后重试"),
	} {
		if got := tr(source); got != expected {
			t.Errorf("%q: got %q, want %q", source, got, expected)
		}
	}
	if got := detailSubtitle("下载  ·  收录 8 项，当前地区返回 7 首"); got != "下载  ·  8 items, 7 songs in this region" {
		t.Fatal(got)
	}
}

func TestEnglishControlWidths(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	locale.Set("en")
	defer locale.Set("auto")
	u.db.ReduceMotion = true
	u.db.Jobs = []Task{{Status: "进行中"}, {Status: "已暂停"}}
	u.db.Queue = []T{{Title: "Test", Cover: "embedded:1"}}
	u.db.Current = 0
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, width := range []int{820, 902, 1040, 1320} {
			var ops op.Ops
			var router input.Router
			frame := func() {
				ops.Reset()
				u.draw(layout.Context{Ops: &ops, Now: time.Now(), Source: router.Source(), Constraints: layout.Exact(image.Pt(int(float32(width)*scale), int(560*scale))), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}})
				router.Frame(&ops)
			}
			fit := func(labels ...string) {
				t.Helper()
				for _, s := range labels {
					found := false
					for k, rec := range u.types {
						if rec.frame != u.frame || k.value != s {
							continue
						}
						found = true
						if need := u.labelWidth(s, k.size, k.style); need > k.width+1 {
							t.Errorf("%d @ %g: %s needs %d, got %d", width, scale, s, need, k.width)
						}
					}
					if !found {
						t.Errorf("%d @ %g: missing %s", width, scale, s)
					}
				}
			}
			u.full = false
			u.showQueue(false)
			u.deck.slide = queueSlide{}
			u.screen = screen{Key: "jobs"}
			frame()
			fit("Downloads", "Sign in", "Paste links", "Resume")
			badge := u.hits["engine"].bounds
			if badge.x < u.margin+u.labelWidth("Downloads", 30, displayText) || badge.x+badge.w > u.hits["goJobs"].bounds.x {
				t.Fatalf("%d @ %g: downloads badge %v, resume %v", width, scale, badge, u.hits["goJobs"].bounds)
			}
			u.screen = screen{Key: "charts", Data: Page{Kind: "charts", Region: "us", Songs: u.db.Queue}, Tab: "songs"}
			frame()
			fit("Top Charts", "US", "Overview")
			u.showQueue(true)
			frame()
			fit("Play Queue")
			u.showQueue(false)
			u.full = true
			u.playerTab = "queue"
			frame()
			fit("Lyrics", "Queue")
			left, right := u.hits["panellyrics"].bounds, u.hits["panelqueue"].bounds
			if left.x+left.w > right.x {
				t.Fatal("overlapping player tabs")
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
