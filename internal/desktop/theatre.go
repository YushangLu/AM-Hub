package desktop

import (
	"fmt"
	"math"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

type theatreState struct {
	window            *app.Window
	active, wasOpen   bool
	priorTab          string
	previous, restore app.WindowMode
	width, height     int
	changed           time.Time
	selector, arm     spring
	painting          bool
	meshReady         time.Time
	mesh              paint.ImageOp
	meshTone          C
}

func (u *UI) toggleTheatre() {
	t := &u.theatre
	if t.active {
		u.leaveTheatre()
		return
	}
	if u.drawer != "" {
		return
	}
	t.wasOpen, t.priorTab = u.full, u.playerTab
	u.stage.flow = verseLayout{}
	u.stage.scrubbing = false
	u.stage.releaseShift = 0
	u.detail.magnify = false
	t.width, t.height = u.W, u.H
	t.restore = t.previous
	t.active = true
	t.changed = u.g.Now
	t.selector = spring{}
	if u.db.TheatreStyle == "press" {
		t.selector.x = 1
	}
	u.full = true
	u.deck.lift = spring{x: 1}
	u.deck.openProgress = 1
	u.deck.gesture = liftGesture{}
	u.deck.queue = false
	u.deck.slide = queueSlide{}
	u.focus = ""
	if u.frame > 0 {
		u.g.Execute(key.FocusCmd{})
	}
	u.theatreTab("lyrics")
	if t.window != nil {
		t.window.Option(app.Fullscreen.Option())
	}
	u.wake()
}
func (u *UI) leaveTheatre() {
	t := &u.theatre
	if !t.active {
		return
	}
	t.active = false
	u.full = t.wasOpen
	u.playerTab = first(t.priorTab, "lyrics")
	u.deck.drag = queueDrag{}
	u.detail.magnify = false
	u.stage.flow = verseLayout{}
	u.stage.modeAt = time.Time{}
	u.stage.scrubbing = false
	u.lyricOffset = -1
	if !u.full {
		u.deck.openProgress = 0
		u.deck.lift = spring{}
	}
	t.mesh = paint.ImageOp{}
	t.meshReady = time.Time{}
	if t.window != nil {
		if t.restore == app.Maximized {
			t.window.Option(app.Maximized.Option())
		} else {
			t.window.Option(app.Windowed.Option(), app.Size(unit.Dp(max(820, t.width)), unit.Dp(max(560, t.height))))
		}
	}
	u.wake()
}
func (u *UI) theatreTab(tab string) {
	u.playerTab = tab
	u.stage.switchAt = u.g.Now
	u.deck.drag = queueDrag{}
	if tab == "queue" {
		u.queueScroll = max(0, u.db.Current*62-78)
	} else {
		u.lyricOffset = -1
		u.lyricManual = time.Time{}
		if u.started && !u.preview && u.lyrTrack != ident(u.now()) {
			u.fetchLyrics()
		}
	}
	u.wake()
}
func (u *UI) switchTheatre() {
	if u.db.TheatreStyle == "press" {
		u.db.TheatreStyle = "tide"
	} else {
		u.db.TheatreStyle = "press"
	}
	u.theatre.changed = u.g.Now
	u.stage.flow = verseLayout{}
	u.stage.scrubbing = false
	u.stage.releaseShift = 0
	u.stage.modeAt = time.Time{}
	u.detail.magnify = false
	u.lyricOffset = -1
	u.lyricManual = time.Time{}
	u.change()
}

func (u *UI) isNight() bool { return u.theatre.active && u.db.TheatreStyle != "press" }
func (u *UI) transportColors() (C, C, C, C, C) {
	if u.isNight() {
		return ink, rgb(0xd5e3ed), rgb(0xabf7e4), rgb(0x09202a), rgb(0x183039)
	}
	if u.theatre.active {
		return rgb(0x201d1a), rgb(0x534938), rgb(0xcd3c21), rgb(0xfffaf1), rgb(0xf7f2e9)
	}
	return fg, sub, accent, ink, side
}
func (u *UI) verseFace() textStyle {
	if u.isNight() {
		return bodyText
	}
	return verseText
}
func (u *UI) theatreFontSize(area R) int {
	if u.isNight() {
		return min(60, max(24, min(area.w/12, area.h/11)))
	}
	return min(38, max(19, min(area.w/15, area.h/7)))
}

type theatreLayout struct {
	margin, header, foot int
	cover, reading, info R
}

func theatreGeometry(w, h int, press bool) theatreLayout {
	m := max(27, min(104, w/21))
	header := min(115, max(65, h/9))
	foot := h - min(158, max(102, h/7))
	bh := foot - header
	mid := header + bh/2
	if press {
		n := min(w*445/1000, bh*87/100)
		left := m + w/50
		width := w/2 - left - w/30
		cut := mid + bh/16
		return theatreLayout{m, header, foot, R{w*735/1000 - n/2, mid - n/2, n, n}, R{left, cut + 16, width, foot - cut - 30}, R{left, header + 10, width, cut - header - 10}}
	}
	n := min(w*325/1000, bh*69/100)
	info := min(118, max(68, bh/6))
	x := w*26/100 - n/2
	y := mid - (n+info)/2
	left := w * 525 / 1000
	return theatreLayout{m, header, foot, R{x, y, n, n}, R{left, header + bh/20, w - left - m, bh * 9 / 10}, R{x, y + n + 8, n, info}}
}
func (u *UI) fullscreenPlayer() {
	l := theatreGeometry(u.W, u.H, !u.isNight())
	u.stage.scrubbing = false
	song := u.now()
	art := first(song.Cover, u.playArt)
	tone := rgb(0x416978)
	if a := u.imgs.get(art); a != nil && a.tone.A != 0 {
		tone = a.tone
	}
	if u.isNight() {
		u.tideBackground(l, tone)
	} else {
		u.printBackground(l)
	}
	u.theatreHead(l)
	u.theatreDeck(l, song)
	f := u.anim(u.theatre.changed, 430)
	dy := (1 - f) * 28
	off := u.floatBy(0, dy)
	if u.isNight() {
		u.nightTitle(l, song)
	} else {
		u.printTitle(l, song)
	}
	if u.playerTab == "queue" {
		if u.isNight() {
			u.platter(l.cover, art, tone)
		}
		u.theatreQueue(l)
	} else {
		u.platter(l.cover, art, tone)
		if !u.isNight() {
			u.pressNeedle(l.cover)
		}
		u.theatreReading(l)
	}
	off()
	if f < 1 {
		shade := rgb(0x0d1b26)
		if !u.isNight() {
			shade = rgb(0xf5f0e4)
		}
		u.box(R{0, l.header, u.W, l.foot - l.header}, 0, alpha(shade, byte(145*(1-f))))
	}
}
func (u *UI) theatreHead(l theatreLayout) {
	primary, quiet, mark, contrast, _ := u.transportColors()
	m, y := l.margin, l.header/2
	// The two views share the same controls, even on compact screens.
	if u.isNight() {
		for j := range 5 {
			b := []int{10, 19, 27, 17, 9}[j]
			if u.progress.Playing && !u.db.ReduceMotion {
				b = 6 + int((float64(b)-2)*(.52+.48*math.Sin(u.progress.Position*5+float64(j))))
			}
			u.box(R{m + j*6, y - b/2, 3, b}, 2, mark)
		}
		u.typeset(R{m + 41, y - 19, 141, 38}, "AM Hub", 22, ink, true, 1, displayText)
	} else {
		u.box(R{m, y - 14, 27, 28}, 1, mark)
		u.icon(R{m, y - 14, 27, 28}, "audio", 21, contrast)
		u.typeset(R{m + 38, y - 19, 160, 38}, "AM Hub", 23, primary, true, 1, displayText)
		u.line(m, l.header-5, u.W-m, l.header-5, primary)
	}
	r := R{u.W/2 - 95, y - 20, 190, 40}
	field := alpha(primary, 22)
	u.box(r, 21, field)
	to := 0.
	if !u.isNight() {
		to = 1
	}
	v := u.follow(&u.theatre.selector, to, 29, .003)
	u.box(R{r.x + 4 + int(math.Round(v*91)), r.y + 4, 91, 32}, 17, primary)
	for j, label := range []string{"潮汐", "唱片志"} {
		b := R{r.x + 4 + 91*j, r.y + 2, 91, 36}
		h := u.hot(fmt.Sprint("scene", j), b, "切换全屏风格")
		c := quiet
		if float64(j) == to {
			c = contrast
		} else if h.over {
			c = primary
		}
		u.icon(R{b.x + 10, b.y, 21, b.h}, []string{"audio", "disc"}[j], 17, c)
		u.text(R{b.x + 29, b.y - 1, 54, b.h}, label, 13, c, true, 1)
		if h.clicked && float64(j) != to {
			u.intent = u.switchTheatre
		}
	}
	end := u.W - m
	u.button("endFull", R{end - 36, y - 21, 43, 42}, "windowed", "退出全屏 · Esc", 27, primary, u.leaveTheatre)
	qcol := quiet
	if u.playerTab == "queue" {
		qcol = mark
	}
	u.button("sceneQueue", R{end - 90, y - 21, 42, 42}, "list", "播放队列 · Ctrl+Q", 26, qcol, func() {
		if u.playerTab == "queue" {
			u.theatreTab("lyrics")
		} else {
			u.theatreTab("queue")
		}
	})
	u.button("sceneOptions", R{end - 140, y - 21, 42, 42}, "options", "歌词设置", 22, quiet, func() { u.pop("lyrics") })
	if u.now().Title != "" {
		u.button("sceneMenu", R{end - 187, y - 21, 42, 42}, "more", "歌曲菜单", 22, quiet, func() { u.trackMenu(u.now()) })
	}
}

func (u *UI) theatreDeck(l theatreLayout, t T) {
	primary, quiet, mark, _, _ := u.transportColors()
	m := l.margin
	width := u.W - 2*m
	y := l.foot
	u.seek(R{m, y, width, 40}, true)
	cy := y + (u.H-y+29)/2
	if u.H-y >= 118 {
		cy += 3
	}
	centerW := min(374, max(260, width*34/100))
	u.controls(R{(u.W - centerW) / 2, cy - 31, centerW, 62}, true)
	col := quiet
	liked := "heart"
	if u.hearts[ident(t)] {
		liked = "liked"
		col = mark
	}
	if t.Title != "" {
		u.button("stageFav", R{m - 7, cy - 21, 42, 42}, liked, "喜欢", 25, col, func() { u.like(t) })
	}
	badge := R{m + 47, cy - 19, (width-centerW)/2 - 64, 38}
	h := u.hot("sceneQuality", badge, "播放音质与输出")
	if h.clicked {
		u.intent = func() { u.pop("sound") }
	}
	u.icon(R{badge.x, badge.y, 23, 38}, "audio", 20, quiet)
	name := u.shortSignal()
	if badge.w >= 207 && u.started && !u.progress.Mixing {
		name = first(u.caption(t), name)
	}
	u.text(R{badge.x + 29, badge.y, badge.w - 30, badge.h}, name, 13, mix(quiet, primary, u.hover(h)), true)
	vw := min(172, (width-centerW)/2-77)
	if vw < 80 {
		vw = 40
	}
	edge := u.W - m
	u.volume(R{edge - vw, cy - 19, vw, 38})
	if !u.db.Exclusive {
		c := quiet
		if u.db.AutoMix {
			c = mark
		}
		if width-centerW > 580 {
			a := R{edge - vw - 116, cy - 18, 97, 36}
			hot := u.hot("sceneMix", a, "智能混音")
			if hot.clicked {
				u.intent = u.toggleMix
			}
			if u.db.AutoMix || hot.over {
				u.box(a, 18, alpha(c, 27))
			}
			u.icon(R{a.x + 7, a.y, 25, 36}, "audio", 19, c)
			u.text(R{a.x + 34, a.y, 60, 36}, "AutoMix", 13, c, true)
		} else {
			u.button("sceneMix", R{edge - vw - 48, cy - 20, 39, 40}, "mix", "智能混音", 21, c, u.toggleMix)
		}
	}
}

func (u *UI) nightTitle(l theatreLayout, t T) {
	r := l.info
	s := min(36, max(19, r.w/14))
	u.mediaText(R{r.x, r.y + r.h/2 - s - 7, r.w, s + 12}, first(t.Title, tr("未在播放")), s, ink, true)
	u.mediaText(R{r.x, r.y + r.h/2 + 9, r.w, 28}, first(t.Artist, t.Album), min(20, max(14, s*6/10)), rgb(0xbacbd0), false)
}
func (u *UI) printTitle(l theatreLayout, t T) {
	r := l.info
	c := rgb(0xc13c22)
	line := min(42, r.h/6)
	pos := max(0, u.db.Current+1)
	u.text(R{r.x, r.y, 115, line}, fmt.Sprintf("NO.  %02d   /   %02d", pos, len(u.db.Queue)), 13, c, true)
	u.mediaText(R{r.x + 118, r.y, r.w - 118, line}, t.Album, 13, sub, true, 2)
	label := first(t.Title, tr("未在播放"))
	size := min(94, r.w/6, r.h*36/100)
	units := 0.
	for _, ch := range label {
		if ch < 128 {
			units += .56
		} else {
			units++
		}
	}
	if units*float64(size) > float64(r.w) {
		size = min(size, max(25, min((r.h-line-55)/3, int(1.68*float64(r.w)/units))))
	}
	space := min(56, max(36, r.h/5))
	u.rawTypeset(R{r.x - 2, r.y + line, r.w + 2, r.h - line - space}, label, size, fg, true, 2, displayText)
	u.rawTypeset(R{r.x, r.y + r.h - space - 6, r.w, space}, t.Artist, min(32, max(18, space*6/10)), c, false, 1, figureText)
	u.line(r.x, r.y+r.h+5, r.x+r.w, r.y+r.h+5, fg)
}
func (u *UI) theatreReading(l theatreLayout) {
	area := l.reading
	primary, quiet, mark, _, _ := u.transportColors()
	if len(u.lines) > 0 {
		u.readingTab(area, -1, u.lyricsPane)
		if u.lyricSynced && u.g.Now.Before(u.lyricManual) {
			u.pill("sceneFollow", R{area.x + area.w - 124, area.y + area.h - 40, 112, 35}, "", "回到当前行", true, func() { u.lyricManual = time.Time{}; u.lyricOffset = -1 })
		}
		return
	}
	t := u.now()
	cy := area.y + area.h/2
	line := first(u.lyrMsg, "暂无歌词")
	if t.Title == "" {
		line = "选择一首歌，开始聆听"
	}
	if u.isNight() && t.Title != "" && t.Album != "" && t.Title != t.Album {
		u.rawTypeset(R{area.x, cy - 119, area.w, 110}, t.Album, min(area.w/12, 48), primary, true, 2, displayText)
	}
	u.text(R{area.x, cy - 3, area.w, 30}, line, 16, quiet, true)
	if t.Title == "" || (!u.preview && !strings.Contains(line, "正在")) {
		label := "重新匹配"
		fn := func() { u.loadLyrics(true) }
		if t.Title == "" {
			label = "浏览音乐"
			fn = func() { u.leaveTheatre(); u.full = false }
		}
		r := R{area.x, cy + 36, 112, 36}
		if u.hot("sceneFind", r, label).clicked {
			u.intent = fn
		}
		u.text(r, label+"   →", 15, mark, true)
	}
}
func (u *UI) theatreQueue(l theatreLayout) {
	r := l.reading
	if !u.isNight() {
		r = R{u.W/2 + 26, l.header + 23, u.W/2 - l.margin - 26, l.foot - l.header - 46}
	}
	u.box(r, 21, rgb(0xfaf8f4))
	u.text(R{r.x + 24, r.y + 10, r.w - 90, 44}, fmt.Sprintf("播放队列    %d", len(u.db.Queue)), 19, fg, true)
	u.button("sceneQueueClose", R{r.x + r.w - 51, r.y + 11, 40, 40}, "close", "收起队列", 21, fg, func() { u.theatreTab("lyrics") })
	u.queuePanel(R{r.x + 17, r.y + 62, r.w - 34, r.h - 80})
	if !u.isNight() {
		u.theatreReading(l)
	}
}
