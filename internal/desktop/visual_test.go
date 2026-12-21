package desktop

import (
	"context"
	"encoding/json"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/YushangLu/AM-Hub/internal/locale"
	"github.com/YushangLu/AM-Hub/internal/model"
	"github.com/YushangLu/AM-Hub/internal/player"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRender(t *testing.T) {
	out := os.Getenv("MUSICDL_DESIGN_TEST")
	if out == "" {
		t.Skip("optional desktop GPU test")
	}
	out, _ = filepath.Abs(out)
	u := newUI(out, func() {})
	u.readOnly = true
	defer u.shutdown()
	if u.client.Signed() {
		t.Fatal("only public metadata permitted")
	}
	var p Page
	if b, e := os.ReadFile(filepath.Join(out, "chart.json")); e == nil {
		if json.Unmarshal(b, &p) != nil {
			t.Fatal("fixture")
		}
	} else {
		ctx, c := context.WithTimeout(context.Background(), 18*time.Second)
		defer c()
		p, e = u.client.Charts(ctx, "us")
		if e != nil {
			t.Fatal(e)
		}
		b, _ := json.Marshal(p)
		os.WriteFile(filepath.Join(out, "chart.json"), b, 0600)
	}
	u.screen = screen{Key: "discover", Data: p, Tab: "songs"}
	u.db.Queue = p.Songs
	u.db.Current = 0
	u.db.ReduceMotion = true
	if lang := os.Getenv("AMHUB_RENDER_LANG"); lang != "" {
		locale.Set(lang)
		u.db.Language = lang
	}
	u.db.Preferences.Folder = "Music/AM Hub"
	if len(p.Playlists) == 0 || len(p.Songs) == 0 {
		t.Fatal("empty public chart fixture")
	}
	for _, c := range p.Playlists[:min(3, len(p.Playlists))] {
		u.imgs.get(c.Cover)
	}
	for _, c := range p.Albums[:min(7, len(p.Albums))] {
		u.imgs.get(c.Cover)
	}
	for _, c := range p.Songs[:min(12, len(p.Songs))] {
		u.imgs.get(c.Cover)
	}
	limit := time.Now().Add(12 * time.Second)
	for len(u.pending) < len(u.imgs.items)+2 && time.Now().Before(limit) {
		time.Sleep(50 * time.Millisecond)
	}
	for len(u.pending) > 0 {
		(<-u.pending)()
	}
	// Screenshots only use the fixture. Never make an HD request while rendering.
	u.db.Queue = append([]T(nil), p.Songs...)
	u.imgs.items["embedded:show"] = u.imgs.items[p.Songs[0].Cover]
	u.db.Queue[0].Cover = "embedded:show"
	for _, size := range []image.Point{{1340, 848}, {902, 632}, {1230, 840}} {
		w, e := headless.NewWindow(size.X, size.Y)
		if e != nil {
			t.Fatal(e)
		}
		var ops op.Ops
		var router input.Router
		save := func(name string) {
			layoutOnly := name == ""
			scale := float32(1)
			if size.X == 1230 {
				scale = 1.5
				name += "-dpi"
			}
			if size.X < 1000 {
				name += "-small"
			}
			ops.Reset()
			gtx := layout.Context{Constraints: layout.Exact(size), Now: time.Now(), Source: router.Source(), Ops: &ops, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
			if u.now().ID == "sample" {
				u.g = gtx
				u.frame++
				u.progress = player.State{Playing: true, Duration: 195, Position: 40, Signal: player.Signal{Codec: "ALAC", Rate: 44100, Bits: 24, Mode: "WASAPI 共享", OutputRate: 48000}}
				if u.db.StreamMode == "atmos" {
					u.progress.Signal = player.Signal{Codec: "E-AC-3", Atmos: true, Channels: 2, Rate: 48000, Kbps: 768, Mode: "WASAPI 共享", OutputRate: 48000}
				}
				u.present(gtx)
			} else {
				u.draw(gtx)
			}
			router.Frame(&ops)
			if layoutOnly {
				return
			}
			if e := w.Frame(&ops); e != nil {
				t.Fatal(e)
			}
			img := image.NewRGBA(image.Rectangle{Max: size})
			if e := w.Screenshot(img); e != nil {
				t.Fatal(e)
			}
			f, e := os.Create(filepath.Join(out, name+".png"))
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			if e = png.Encode(f, img); e != nil {
				t.Fatal(e)
			}
		}
		u.full = false
		u.drawer = ""
		u.screen = screen{Key: "discover", Loading: true, Tab: "songs"}
		save("loading")
		u.screen = screen{Key: "discover", Data: p, Tab: "songs"}
		save("discover")
		u.hero = 2
		save("long")
		u.hero = 0
		u.showQueue(true)
		save("sheet")
		u.db.AutoMix = true
		u.db.Shuffle = true
		save("modes")
		u.db.AutoMix = false
		u.db.Shuffle = false
		u.showQueue(false)
		u.screen = screen{Key: "favs", Tab: "songs"}
		save("library")
		renderPlaylistPreview(t, u, p, save)
		u.screen = screen{Key: "jobs", Tab: "songs"}
		save("downloads")
		for i, status := range []string{"进行中", "已暂停", "失败", "已完成"} {
			t := p.Songs[i%len(p.Songs)]
			u.db.Jobs = append(u.db.Jobs, Task{Job: model.Job{ID: t.ID, Track: t, Settings: u.db.Preferences}, Status: status, Message: []string{"正在接收音频", "等待手动恢复", "暂时无法连接到本机服务", "ALAC 24 位 / 44.1 kHz"}[i]})
		}
		save("tasks")
		u.db.Jobs = nil
		u.screen = screen{Key: "search", Tab: "songs", Data: Page{Kind: "playlist", Title: p.Playlists[0].Title, Region: p.Region, Cover: p.Playlists[0].Cover, Subtitle: p.Playlists[0].Artist, Songs: p.Songs}}
		save("detail")
		u.screen.Data.Kind = "album"
		u.screen.Data.Title = "专辑示例"
		u.screen.Data.Songs = p.Songs[:min(9, len(p.Songs))]
		u.inspect = albumCheck{done: 4}
		for i, song := range u.screen.Data.Songs {
			row := action{"disc", song.Title, "等待读取", nil}
			if i < 4 {
				row.icon = "audio"
				row.detail = "ALAC 24 位 / 44.1 kHz · AAC 256 kbps"
				if i == 2 {
					row.detail = "ALAC 24 位 / 96 kHz · 24 位 / 48 kHz · AAC 256 kbps"
				}
			}
			u.inspect.rows = append(u.inspect.rows, row)
		}
		u.pop("inspect")
		save("inspect")
		u.closePop()
		u.screen.Data.Kind = "playlist"
		u.screen.Data.Title = "我的歌单"
		u.screen.Data.Editable = true
		u.anchor = R{u.W - u.margin - 24, 235, 26, 30}
		song := u.screen.Data.Songs[0]
		song.LibraryID = "i.sample"
		u.rowMenu(song)
		save("remove")
		u.closePop()
		u.screen = screen{Key: "discover", Data: p, Tab: "songs"}
		u.pop("sound")
		save("sound")
		prevMode := u.db.StreamMode
		u.db.StreamMode = "atmos"
		save("sound-atmos")
		u.db.StreamMode = prevMode
		u.closePop()
		u.pop("settings")
		save("settings")
		u.closePop()
		installed := u.serviceInstalled
		u.serviceInstalled = true
		u.drawer = "account"
		save("account")
		u.confirmGuest(true, false)
		save("signin")
		u.login.verifying = true
		u.login.busy = true
		save("verification")
		u.closePop()
		u.serviceInstalled = installed
		u.full = true
		u.playerTab = "queue"
		save("playing")
		u.playerTab = "lyrics"
		u.lyricOffset = -1
		u.lines = []player.Line{{At: 0, Text: "第一行  ·  字体与对齐测试"}, {At: 2, Text: "第二行比较长，用来检查小窗口下的自动换行与间距是否合适"}, {At: 4, Text: "第三行  ·  手动滚动后自动回到当前行"}, {At: 8, Text: "End of the rendering test"}}
		save("text-test")
		full := u.db.Queue
		u.db.Queue = []T{{ID: "sample", Title: "穿过凌晨的海", Artist: "AM Hub  ·  同步歌词演示", Album: "沿海列车", Seconds: 195, Path: "sample.m4a"}}
		u.lines = nil
		for n, s := range []string{"灯火没入远山", "谁把夜色对折", "收进你的口袋", "我听见窗外的风", "吹过空白的站台", "穿过凌晨的海", "天光落在你肩上", "车窗里有一座城", "一半睡着，一半醒来", "听海浪一声声", "把昨天推向远方"} {
			u.lines = append(u.lines, player.Line{At: float64(n*7 + 3), Text: s})
		}
		u.lyricSynced = true
		u.lyricSource = "本地"
		u.lyricOffset = -1
		u.db.Vinyl = true
		save("vinyl")
		u.db.Vinyl = false
		save("lyrics")
		u.theatre.active = true
		u.deck.openProgress = 1
		u.db.TheatreStyle = "tide"
		u.started, u.streaming = true, true
		u.db.Queue[0].Artist = "旷野电台"
		u.theatre.meshTone = rgb(0x416978)
		u.theatre.mesh = tideField(u.theatre.meshTone)
		save("tide")
		u.switchTheatre()
		save("press")
		u.playerTab = "queue"
		save("press-queue")
		u.playerTab = "lyrics"
		u.db.Queue[0].Artist = "AM Hub  ·  同步歌词演示"
		u.theatre.active = false
		u.db.TheatreStyle = ""
		u.stage.flow = verseLayout{}
		u.stage.modeValue = 0
		u.stage.modeAt = time.Time{}

		u.pop("sound")
		save("sound-playing")
		u.db.StreamMode = "atmos"
		save("atmos-playing")
		u.db.StreamMode = prevMode
		u.closePop()
		u.started, u.streaming = false, false
		u.db.Queue = full
		u.lyricSource = ""
		u.lyricSynced = false
		u.lines = nil
		u.full = false
		u.screen = screen{Key: "charts", Data: p, Tab: "songs"}
		save("charts")
		u.anchor = R{u.W - u.margin - 24, 235, 26, 30}
		u.trackMenu(p.Songs[0])
		save("context")
		u.closePop()
		u.pop("quality")
		save("quality")
		w.Release()
	}
}
