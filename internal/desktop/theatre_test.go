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
	if !u.theatre.active || !u.full {
		t.Fatal("F11 did not open the theatre")
	}
	if u.hits["scene1"] != nil {
		t.Fatal("obsolete style selector")
	}
	checkChrome := func(visible bool) {
		t.Helper()
		for _, id := range []string{"toggle", "endFull", "barseek", "sceneQueue", "prev", "next", "volume"} {
			h := u.hits[id]
			if (h != nil && h.frame == u.frame) != visible {
				t.Errorf("%s active after reveal=%t", id, visible)
			}
		}
	}
	checkChrome(true)
	frame(3400)
	checkChrome(false)
	router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: f32.Pt(700, 480)})
	frame(16)
	checkChrome(true)
	frame(3400)
	checkChrome(false)
	router.Queue(pointer.Event{Source: pointer.Touch, Kind: pointer.Press, Position: f32.Pt(614, 774), PointerID: 2})
	frame(16)
	router.Queue(pointer.Event{Source: pointer.Touch, Kind: pointer.Release, Position: f32.Pt(614, 774), PointerID: 2})
	frame(16)
	checkChrome(true)
	if u.started || u.buffering || u.drawer != "" {
		t.Fatal("wake touch operated a hidden control")
	}
	frame(3400)
	checkChrome(false)
	press("A", 0)
	checkChrome(true)
	frame(3400)
	checkChrome(false)
	press("Q", key.ModCtrl)
	checkChrome(true)
	if u.playerTab != "queue" {
		t.Fatal("queue hotkey")
	}
	press("L", key.ModCtrl)
	if u.playerTab != "lyrics" || !u.theatre.active {
		t.Fatal("lyrics shortcut")
	}
	frame(3500)
	checkChrome(false)
	beforeWheel := u.lyricOffset
	router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Scroll, Position: f32.Pt(785, 300), Scroll: f32.Pt(0, 60)})
	frame(16)
	frame(16)
	if !u.lyricManual.After(at) || u.lyricOffset <= beforeWheel {
		t.Fatal("manual scroll did not suspend lyric follow")
	}
	checkChrome(true)
	afterWheel := u.lyricOffset
	router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Scroll, Position: f32.Pt(785, 300), Scroll: f32.Pt(0, -36)})
	frame(16)
	if u.lyricOffset >= afterWheel {
		t.Fatal("upward scroll lost")
	}
	tap("sceneFollow")
	if !u.lyricManual.IsZero() {
		t.Fatal("failed to resume lyric follow")
	}
	beforeDrag := u.lyricOffset
	for _, event := range []pointer.Event{
		{Kind: pointer.Press, Position: f32.Pt(795, 400), Buttons: pointer.ButtonPrimary},
		{Kind: pointer.Move, Position: f32.Pt(795, 336), Buttons: pointer.ButtonPrimary},
		{Kind: pointer.Release, Position: f32.Pt(795, 336)},
	} {
		router.Queue(event)
		frame(16)
	}
	if u.lyricOffset <= beforeDrag || !u.lyricManual.After(at) || u.started || u.buffering {
		t.Fatal("drag was lost or interpreted as seek", u.lyricOffset, u.lyricManual)
	}
	frame(4200)
	if u.lyricOffset != beforeDrag {
		t.Fatal("did not resume after manual scroll", u.lyricOffset)
	}
	press("A", 0)
	tap("endFull")
	if u.full || u.theatre.active || u.screen.Tab != "overview" {
		t.Fatal("exit did not restore browsing")
	}
	u.full = true
	u.playerTab = "queue"
	frame(16)
	press(key.NameF11, 0)
	if !u.theatre.active || u.playerTab != "lyrics" {
		t.Fatal("lyrics did not reopen")
	}
	frame(3400)
	checkChrome(false)
	press(key.NameEscape, 0)
	if u.theatre.active || !u.full || u.playerTab != "queue" {
		t.Fatal("previous player not restored")
	}
	u.save()
	rec, err := readRecord(dir)
	if err != nil || rec.Vinyl {
		t.Fatal("windowed player setting", err)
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
func TestTheatreSongAndMotion(t *testing.T) {
	redSleeve := sampleSleeve(image.NewUniform(rgb(0xea3822)))
	blueSleeve := sampleSleeve(image.NewUniform(rgb(0x2255da)))
	if redSleeve.accent.R <= redSleeve.accent.B || blueSleeve.accent.B <= blueSleeve.accent.R {
		t.Fatalf("cover accents %+v %+v", redSleeve, blueSleeve)
	}
	u := new(UI)
	if u.sleeveColors(nil) != defaultLight {
		t.Fatal("missing art should use default palette")
	}
	u.detail.palette = blueSleeve
	if u.sleeveColors(nil) != blueSleeve || u.sleeveColors(&art{palette: redSleeve}) != redSleeve {
		t.Fatal("current cover did not supply the palette")
	}
	f := &u.theatre.field
	f.resetTrack()
	u.progress = player.State{Playing: true, Duration: 100, Position: 25}
	f.update(u)
	if f.phase != 0 {
		t.Fatal("silent frames moved the sheet")
	}
	u.progress.Position += .033
	u.progress.Levels = player.Levels{Energy: .6, Bass: .7, Treble: .15, Attack: .9}
	f.update(u)
	phase := f.phase
	if phase <= 0 || f.waveform[64] == 0 || f.levels.Attack <= 0 || f.levels.Attack >= u.progress.Levels.Attack {
		t.Fatal("missed transient or rail sample")
	}
	f.update(u)
	u.progress.Paused = true
	u.progress.Position += .033
	f.update(u)
	u.progress.Paused, u.buffering = false, true
	f.update(u)
	if f.phase != phase {
		t.Fatal("animation ran ahead of playback")
	}
	u.buffering = false
	u.db.ReduceMotion = true
	f.update(u)
	if f.phase != 0 || f.levels != (player.Levels{}) {
		t.Fatal("reduce motion ignored")
	}
	f.resetTrack()
	if f.waveform != ([256]uint8{}) {
		t.Fatal("previous song retained")
	}
}

func TestTheatreLyricLight(t *testing.T) {
	line := player.Line{At: 2, Text: "月光穿过"}
	if sungPosition(line, 4, 4, 6) != 2 || sungPosition(line, 4, 6.5, 6) != 4 {
		t.Fatal("line progression")
	}
	line.Cues = []player.Cue{{Rune: 0, At: 2.5}, {Rune: 1, At: 3}, {Rune: 3, At: 3.5}, {Rune: 4, At: 4}}
	for _, s := range [][2]float64{{2, 0}, {2.75, .5}, {3.25, 2}, {3.75, 3.5}, {5, 4}, {2.5, 0}} {
		if got := sungPosition(line, 4, s[0], 6); got != s[1] {
			t.Errorf("time %.2f got %.2f want %.2f", s[0], got, s[1])
		}
	}
}

func TestTheatreMotionContinuity(t *testing.T) {
	u := new(UI)
	u.progress.Playing = true
	u.g.Now = time.Now()
	f := &u.theatre.field
	f.resetTrack()
	f.update(u)
	var last [2][41]float64
	for i := 0; i < 300; i++ {
		u.g.Now = u.g.Now.Add(time.Second / 30)
		u.progress.Position += 1. / 30
		if i == 150 {
			u.progress.Position += 100
		}
		u.progress.Levels = player.Levels{}
		if i%12 < 4 {
			u.progress.Levels = player.Levels{Bass: 1, Treble: 1, Energy: 1, Attack: 1}
		}
		f.update(u)
		for n := range last {
			for k := range last[n] {
				p := f.lift(float64(k)/40, n == 1)
				d := (p - last[n][k]) * .59 * 1440
				if i > 0 && (d > 5 || d < -5) {
					t.Fatalf("visible jump at frame %d: %f pixels", i, d)
				}
				last[n][k] = p
			}
		}
	}
}

func TestSoundPulses(t *testing.T) {
	u := new(UI)
	f := &u.theatre.field
	f.resetTrack()
	u.g.Now = time.Now()
	frame := func(l player.Levels) {
		u.progress.Playing = true
		u.progress.Position += 1. / 30
		u.progress.Levels = l
		u.g.Now = u.g.Now.Add(time.Second / 30)
		f.update(u)
	}
	frame(player.Levels{Energy: .8, Treble: .9, Attack: .8})
	if f.pulses[0].weight != 0 {
		t.Fatal("treble fired a kick")
	}
	drum := player.Levels{Energy: .8, Bass: .92, Kick: 1, Attack: 1}
	frame(drum)
	x, _ := f.pulses[0].travel(true)
	for range 12 {
		frame(drum)
	}
	y, light := f.pulses[0].travel(true)
	if y <= x || light == 0 || f.pulses[1].weight != 0 {
		t.Fatal("pulse missing or repeatedly triggered by level")
	}
	u.progress.Paused = true
	before := f.pulses
	frame(drum)
	if before != f.pulses {
		t.Fatal("motion continued while paused")
	}
	u.progress.Paused = false
	u.db.ReduceMotion = true
	frame(drum)
	if f.pulses[0].weight != 0 || f.phase != 0 {
		t.Fatal("motion under reduced motion")
	}
}
func TestLetterTurn(t *testing.T) {
	u := new(UI)
	u.progress.Playing = true
	a, _ := u.letterTurn(4, 4.18, 8, .1)
	b, _ := u.letterTurn(4, 4.18, 8, .9)
	if a >= b {
		t.Fatal("letters moved as one block")
	}
	u.db.ReduceMotion = true
	if x, y := u.letterTurn(4, 4.18, 8, .9); x != 0 || y != 0 {
		t.Fatal("reduced motion")
	}
}

func TestTheatreRects(t *testing.T) {
	for _, sz := range [][2]int{{820, 560}, {1152, 648}, {1920, 1080}, {2560, 1080}, {3840, 2160}, {900, 1200}, {540, 960}, {1024, 1024}} {
		w, h := sz[0], sz[1]
		for _, solo := range []bool{true, false} {
			for _, art := range []bool{true, false} {
				l := theatreGeometry(w, h, solo, art)
				for _, r := range []R{l.cover, l.info, l.reading, l.title} {
					if r == l.cover && !art {
						continue
					}
					if r.x < 0 || r.w <= 0 || r.y < l.header || r.h <= 0 || r.x+r.w > w || r.y+r.h > l.foot {
						t.Fatalf("%v solo=%v art=%v: %+v", sz, solo, art, l)
					}
				}
				if l.solo || l.stacked {
					if l.info.y+l.info.h > l.reading.y {
						t.Fatalf("metadata overlaps lyrics: %+v", l)
					}
				} else if l.info.x+l.info.w >= l.reading.x || art && l.cover.y+l.cover.h/2 != l.reading.y+l.reading.h/2 {
					t.Fatalf("misaligned: %+v", l)
				}
			}
		}
	}
}
