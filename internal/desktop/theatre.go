package desktop

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

type theatreState struct {
	readDrag, moved             bool
	dragY                       int
	listening                   bool
	field                       resonance
	title                       titleLayout
	tiltX, tiltY                float64
	window                      *app.Window
	native                      nativeWindow
	active, wasOpen, nativeFull bool
	wasQueue                    bool
	priorScroll                 int
	priorTab                    string
	previous, restore           app.WindowMode
	width, height               int
	lastInput                   time.Time
	chrome                      spring
	down                        bool
	palette                     sleevePalette
	light, oldLight             paint.ImageOp
	lightAt                     time.Time
	track                       string
	jacket, solo                bool
	arrival                     time.Time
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
	t.wasQueue, t.priorScroll = u.deck.queue, u.queueScroll
	t.track = ""
	t.width, t.height = u.W, u.H
	t.restore = t.previous
	t.active = true
	t.down, t.readDrag, t.moved = false, false, false
	t.lastInput = u.g.Now
	t.chrome = spring{x: 1}
	u.stage.flow = verseLayout{}
	u.stage.scrubbing = false
	u.stage.releaseShift = 0
	u.stage.modeAt = time.Time{}
	u.detail.magnify = false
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
		t.nativeFull = t.native.enter(t.window)
		if !t.nativeFull {
			t.window.Option(app.Fullscreen.Option())
		}
	}
	u.wake()
}
func (u *UI) leaveTheatre() {
	t := &u.theatre
	if !t.active {
		return
	}
	t.active = false
	if u.deck.prints[0].Size().X == 0 || u.imgs.disc.Size().X == 0 {
		u.preparePrints()
	}
	u.full = t.wasOpen
	u.playerTab = first(t.priorTab, "lyrics")
	u.queueScroll = t.priorScroll
	if t.wasQueue {
		u.deck.queue = true
		u.deck.slide = queueSlide{motion: spring{x: 1}, progress: 1}
	}
	u.deck.drag = queueDrag{}
	u.detail.magnify = false
	u.stage.flow = verseLayout{}
	u.stage.modeAt = time.Time{}
	u.stage.scrubbing = false
	u.lyricOffset = -1
	u.lyricManual = time.Time{}
	if !u.full {
		u.deck.openProgress = 0
		u.deck.lift = spring{}
	}
	t.light, t.oldLight = paint.ImageOp{}, paint.ImageOp{}
	t.field = resonance{}
	t.tiltX, t.tiltY = 0, 0
	if t.window != nil {
		if t.nativeFull {
			t.native.leave(t.window)
			t.nativeFull = false
		} else if t.restore == app.Maximized {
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
		u.imgs.trimBehindPlayer(first(u.now().Cover, u.playArt))
		u.lyricOffset = -1
		u.lyricManual = time.Time{}
		if u.started && !u.preview && u.lyrTrack != ident(u.now()) {
			u.fetchLyrics()
		}
	}
	u.wake()
}

func (u *UI) transportColors() (C, C, C, C, C) {
	if u.theatre.active {
		return ink, alpha(ink, 196), mix(u.theatre.palette.accent, ink, .91), rgb(0x161820), rgb(0x282931)
	}
	return fg, sub, accent, ink, side
}

const controlsTimeout = 3 * time.Second

// Register above the player with pass-through, so moving anywhere wakes
// the chrome without stealing clicks, queue drags or lyric wheel events.
func (u *UI) theatreActivity(area R) float64 {
	t := &u.theatre
	now := u.g.Now
	if t.lastInput.IsZero() {
		t.lastInput = now
		t.chrome = spring{x: 1}
	}
	for {
		ev, ok := u.g.Event(pointer.Filter{Target: t, Kinds: pointer.Move | pointer.Drag | pointer.Press | pointer.Release | pointer.Cancel | pointer.Scroll})
		if !ok {
			break
		}
		p := ev.(pointer.Event)
		x, y := int(p.Position.X/u.scale), int(p.Position.Y/u.scale)
		switch p.Kind {
		case pointer.Cancel:
			t.down, t.readDrag = false, false
			continue
		case pointer.Press:
			t.down = true
			t.dragY, t.moved = y, false
			t.readDrag = u.drawer == "" && u.playerTab == "lyrics" && x >= area.x && x < area.x+area.w-13 && y >= area.y && y < area.y+area.h
			// A touch on the hidden controls only reveals them.
			if t.chrome.x == 0 {
				u.blocked = true
			}
		case pointer.Release:
			t.down, t.readDrag = false, false
		case pointer.Move, pointer.Drag:
			if p.Kind == pointer.Drag && t.readDrag && (t.moved || y-t.dragY > 5 || t.dragY-y > 5) {
				u.lyricOffset = max(0, u.lyricOffset+t.dragY-y)
				t.dragY, t.moved = y, true
				u.lyricManual = now.Add(4 * time.Second)
			}
			t.tiltX = 2*float64(p.Position.X)/float64(max(1, u.g.Constraints.Max.X)) - 1
			t.tiltY = 2*float64(p.Position.Y)/float64(max(1, u.g.Constraints.Max.Y)) - 1
		}
		t.lastInput = now
	}
	if u.drawer != "" || t.down || u.deck.drag.active {
		t.lastInput = now
	}
	deadline := t.lastInput.Add(controlsTimeout)
	if now.Before(deadline) {
		u.later(deadline)
		return u.easeSwitch(&t.chrome, true, 42)
	}
	return u.easeSwitch(&t.chrome, false, 24)
}
func (u *UI) theatreSurface(hidden bool) {
	c := clip.Rect{Max: u.g.Constraints.Max}.Push(u.g.Ops)
	defer c.Pop()
	pass := pointer.PassOp{}.Push(u.g.Ops)
	event.Op(u.g.Ops, &u.theatre)
	if hidden {
		pointer.CursorNone.Add(u.g.Ops)
	}
	pass.Pop()
}

type theatreLayout struct {
	margin, header, foot        int
	cover, reading, info, title R
	stacked, solo               bool
}

// Keep the sleeve and words clear of the transport even when it's hidden.
// The title sits across the shoulder of the sleeve, the credits below it.
func theatreGeometry(w, h int, solo, art bool) theatreLayout {
	stacked := stackedTheatre(w, h)
	header := max(44, min(h/11, 96))
	foot := h - max(76, min(h*13/100, 154))
	span := min(w, h*194/100)
	left := (w - span) / 2
	l := theatreLayout{margin: left + span*6/100, header: header, foot: foot, stacked: stacked, solo: solo}
	body := foot - header
	if stacked || solo {
		space := body
		if !solo {
			space = body * 46 / 100
		}
		if solo {
			space -= 76
		}
		credit := min(72, max(35, space/8))
		n := min(w*54/100, space*61/100)
		if !art {
			n = 0
		}
		under := n / 9
		tw := min(w*86/100, max(n*17/10, min(840, w*66/100)))
		th := space - credit - n - under
		top := header
		if !art {
			th = min(210, space-credit)
			top += (space - credit - th) / 2
		}
		l.title = R{(w - tw) / 2, top, tw, th}
		l.cover = R{(w - n) / 2, top + th, n, n}
		l.info = R{(w - tw) / 2, top + th + n + under, tw, credit}
		yp := l.info.y + credit + 6
		l.reading = R{l.margin, yp, w - 2*l.margin, foot - yp}
		return l
	}
	axis := header + body/2
	n := min(span*275/1000, h*445/1000)
	cx := left + span*30/100
	l.cover = R{cx - n/2, axis - n/2, n, n}
	x := left + span*58/1000
	l.title = R{x, header, span * 404 / 1000, axis - n/2 - header - n/45}
	creditY := axis + n/2 + n/10
	l.info = R{left + span*136/1000, creditY, span * 33 / 100, min(foot-creditY, h/10)}
	if !art {
		l.cover = R{cx, axis, 0, 0}
		l.title = R{x, axis - body/4, span * 40 / 100, body * 36 / 100}
		l.info = R{x + span/30, l.title.y + l.title.h, span * 35 / 100, body / 7}
	}
	half := body * 46 / 100
	l.reading = R{left + span*518/1000, axis - half, span * 433 / 1000, 2 * half}
	return l
}

func stackedTheatre(w, h int) bool { return w <= h || w < 640 }

func (u *UI) fullscreenPlayer() {
	t := &u.theatre
	u.stage.scrubbing = false
	song := u.now()
	src := first(song.Cover, u.playArt)
	a := u.imgs.get(src)
	hasArt := u.detail.display.Size().X != 0 || a != nil && a.pic.Size().X != 0
	instrumental := len(u.lines) == 1 && u.lines[0].At < 0 && u.lines[0].Text == "纯音乐"
	solo := u.playerTab != "queue" && (len(u.lines) == 0 || instrumental)
	l := theatreGeometry(u.W, u.H, solo, hasArt)
	if id := ident(song); t.track != id || t.jacket != hasArt || t.solo != solo {
		if t.track != id {
			t.field.resetTrack()
			// The discovery poster and vinyl texture are only used in windowed
			// views. Recreate them asynchronously when the player closes.
			u.deck.prints[0], u.imgs.disc = paint.ImageOp{}, paint.ImageOp{}
			clear(u.types)
			if u.playerTab == "lyrics" {
				u.imgs.trimBehindPlayer(src)
			}
		}
		t.track, t.jacket, t.solo = id, hasArt, solo
		t.arrival = u.g.Now
	}
	pal := u.sleeveColors(a)
	opacity := u.theatreActivity(l.reading)
	t.field.update(u)
	u.backgroundLight(pal)
	u.backlight(l)
	defer u.theatreSurface(opacity == 0)
	u.ribbon(false, l)
	front := hasArt && !l.solo && !l.stacked
	if !front {
		u.ribbon(true, l)
	}
	// Resolve input before painting the lyric so a drag previews the right line.
	if opacity > 0 {
		// Keep the fading header and transport in two shallow layers.
		// A single layer would allocate a full-screen render target.
		rec := op.Record(u.g.Ops)
		u.theatreDeck(l)
		controls := rec.Stop()
		rec = op.Record(u.g.Ops)
		u.theatreHead(l, song)
		header := rec.Stop()
		defer func() {
			for _, part := range []op.CallOp{controls, header} {
				if opacity < 1 {
					layer := paint.PushOpacity(u.g.Ops, float32(opacity))
					part.Add(u.g.Ops)
					layer.Pop()
				} else {
					part.Add(u.g.Ops)
				}
			}
		}()
	}
	if f := u.anim(t.arrival, 320); f < 1 {
		defer u.box(R{0, 0, u.W + 1, u.H + 1}, 0, alpha(rgb(0x0b090d), byte(164*(1-f))))
	}
	u.theatreTitle(l, song, hasArt)
	if hasArt {
		u.platter(l.cover, src, pal.middle)
	}
	if front {
		u.ribbon(true, l)
	}
	u.theatreCredits(l, song)
	switch {
	case u.playerTab == "queue":
		u.theatreQueue(l)
	case solo:
		u.theatreEmpty(l, instrumental, opacity)
	default:
		u.readingTab(l.reading, -1, u.lyricsPane)
		if u.lyricSynced && u.g.Now.Before(u.lyricManual) {
			// Reuse the gap below the verses, not the last visible line.
			if opacity > 0 {
				r := l.reading
				where := R{r.x + (r.w-116)/2, r.y + r.h + 6, 116, 34}
				if where.y+where.h > l.foot {
					where = R{(u.W - 116) / 2, min(57, l.header/2) - 17, 116, 34}
				}
				layer := paint.PushOpacity(u.g.Ops, float32(opacity))
				u.theatreAction("sceneFollow", where, "回到当前行", func() { u.lyricManual = time.Time{}; u.lyricOffset = -1 })
				layer.Pop()
			}
		}
	}
	if opacity < .02 {
		u.tip = ""
	}

	u.blocked = false
}

func (u *UI) theatreHead(l theatreLayout, song T) {
	edge := min(65, max(18, u.W/30))
	y := min(l.header/2, 57)
	c := alpha(ink, 205)
	r := R{edge - 10, y - 21, 42, 42}
	u.button("endFull", r, "windowed", "退出全屏 · Esc", 27, c, u.leaveTheatre)
	x := u.W - edge + 10
	queue := u.playerTab == "queue"
	if queue {
		u.box(R{x - 42, y - 21, 42, 42}, 21, alpha(ink, 32))
	}
	u.button("sceneQueue", R{x - 42, y - 21, 42, 42}, "list", "播放队列 · Ctrl+Q", 24, c, func() {
		if queue {
			u.theatreTab("lyrics")
		} else {
			u.theatreTab("queue")
		}
	})
	u.button("sceneOptions", R{x - 94, y - 21, 42, 42}, "options", "歌词设置", 21, c, func() { u.pop("lyrics") })
	if song.Title != "" {
		u.button("sceneMenu", R{x - 146, y - 21, 42, 42}, "more", "歌曲菜单", 22, c, func() { u.trackMenu(song) })
	}
	c = alpha(ink, 196)
	x, y = edge+42, y-21
	if song.Title != "" {
		icon, tip := "heart", "喜欢"
		if u.hearts[ident(song)] {
			icon, tip = "liked", "取消喜欢"
		}
		u.button("stageFav", R{x, y, 42, 42}, icon, tip, 21, c, func() { u.like(song) })
	}
	u.button("sceneQuality", R{x + 44, y, 42, 42}, "audio", "播放音质与输出", 20, c, func() { u.pop("sound") })
	if !u.db.Exclusive {
		b := R{x + 88, y, 42, 42}
		if u.db.AutoMix {
			u.box(b, 21, alpha(ink, 25))
		}
		u.button("sceneMix", b, "automix", "智能混音", 21, c, u.toggleMix)
	}
}

func (u *UI) theatreDeck(l theatreLayout) {
	m := l.margin
	width := u.W - 2*m
	cy := (u.H + l.foot) / 2
	vw := max(94, min(155, width/7))
	controls := max(244, min(310, width*30/100))
	if width < 710 {
		vw = 34
	}
	if width < 540 {
		u.seek(R{m, l.foot - 5, width, 28}, true)
		cy += 13
		u.controls(R{m, cy - 30, controls, 60}, true)
	} else {
		u.controls(R{m, cy - 30, controls, 60}, true)
		u.seek(R{m + controls + 10, cy - 13, width - controls - vw - 32, 26}, true)
	}
	u.volume(R{u.W - m - vw, cy - 19, vw, 38})
}
func (u *UI) theatreEmpty(l theatreLayout, instrumental bool, opacity float64) {
	msg := first(u.lyrMsg, "暂无歌词")
	empty := u.now().Title == ""
	if instrumental {
		msg = "纯音乐"
	}
	if empty {
		msg = "选择一首歌，开始聆听"
	}
	r := l.reading
	u.text(R{r.x, r.y, r.w, 26}, msg, 15, alpha(ink, 165), false, 1)
	if opacity == 0 || instrumental || (!empty && (u.preview || strings.Contains(msg, "正在"))) {
		return
	}
	label := "重新匹配"
	fn := func() { u.loadLyrics(true) }
	if empty {
		label = "浏览音乐"
		fn = func() { u.leaveTheatre(); u.full = false }
	}
	defer paint.PushOpacity(u.g.Ops, float32(opacity)).Pop()
	u.theatreAction("sceneFind", R{u.W/2 - 58, r.y + 29, 116, 34}, label, fn)
}

func (u *UI) theatreAction(id string, r R, label string, fn func()) {
	h := u.hot(id, r, label)
	u.box(r, r.h/2, alpha(ink, byte(22+18*u.hover(h))))
	u.text(r, label, 14, alpha(ink, 225), true, 1)
	if h.clicked {
		u.intent = fn
	}
}
func (u *UI) theatreQueue(l theatreLayout) {
	r := l.reading
	u.rawTypeset(R{r.x, r.y, r.w - 58, 46}, tr(fmt.Sprintf("播放队列    %d", len(u.db.Queue))), 21, ink, true, 1, bodyText)
	if opacity := u.theatre.chrome.x; opacity > 0 {
		layer := paint.PushOpacity(u.g.Ops, float32(opacity))
		u.button("sceneQueueClose", R{r.x + r.w - 42, r.y + 2, 42, 42}, "close", "收起队列", 20, alpha(ink, 190), func() { u.theatreTab("lyrics") })
		layer.Pop()
	}
	u.queuePanel(R{r.x, r.y + 54, r.w, r.h - 54})
}
