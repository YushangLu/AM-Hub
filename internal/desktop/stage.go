package desktop

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"github.com/YushangLu/AM-Hub/internal/dialog"
	"github.com/YushangLu/AM-Hub/internal/player"
)

type playerStage struct {
	clock                            rotationClock
	switchAt, modeAt                 time.Time
	modeFrom, modeValue, phaseOrigin float64
	releaseShift                     int
	settleAt                         time.Time
	scrubbing                        bool
	preview                          float64
	lastLine, previous               int
	highlight                        time.Time
	followAt                         time.Time
	from, target                     int
	flow                             verseLayout
}

func (u *UI) jump(seconds float64) {
	if len(u.db.Queue) == 0 || u.preview && u.progress.Duration == 0 {
		return
	}
	seconds = max(0, seconds)
	duration := u.progress.Duration
	if duration <= 0 {
		duration = u.now().Seconds
	}
	if duration > 0 {
		seconds = min(seconds, max(0, duration-.10))
	}
	u.lyricManual = time.Time{}
	u.lyricOffset = -1
	if u.started {
		u.stage.clock = rotationClock{}
		u.cancelMix()
		u.audio.Seek(seconds)
		u.wake()
		return
	}
	if !u.buffering {
		u.playAt(max(u.db.Current, 0), u.preview)
	}
	u.pendingSeek = seconds
}
func (u *UI) lineAt(t float64) int {
	if len(u.lines) == 0 || u.lines[0].At < 0 {
		return -1
	}
	return sort.Search(len(u.lines), func(j int) bool { return u.lines[j].At+u.lyricShift > t }) - 1
}

func (u *UI) playbackTime() (pos, dur float64) {
	pos, dur = u.progress.Position, u.progress.Duration
	if dur <= 0 && !u.preview {
		dur = u.now().Seconds
	}
	if u.buffering {
		pos = u.pendingSeek
	}
	if u.stage.scrubbing {
		pos = u.stage.preview
	}
	return
}

// The thumb, time, active lyric and turntable follow the same preview. Commit
// just once, on release, even when the pointer ends outside the rail.
func (u *UI) seek(r R, wide bool) {
	fg, sub, accent, ink, _ := u.transportColors()
	pos, dur := u.playbackTime()
	rail := r
	rail.h = 26
	if u.theatre.active {
		rail.x += 54
		rail.w -= 108
	}
	h := u.hot("barseek", rail, "")
	if (h.held || h.clicked) && dur > 0 {
		pos = h.frac * dur
		u.stage.scrubbing = h.held
		u.stage.preview = pos
		if h.clicked {
			u.intent = func() { u.jump(pos) }
		}
	}
	end := "–:––"
	if dur > 0 {
		end = clock(dur)
	}
	cy := rail.y + rail.h/2
	width := int(float64(rail.w) * min(1, max(0, pos/max(.1, dur))))
	amount := u.hover(h)
	if h.held {
		amount = 1
	}
	extra := int(math.Round(2 * amount))
	thick, radius := 4+extra, 5+extra
	if u.theatre.active {
		u.soundRail(rail, width, extra)
	} else {
		line := R{rail.x, cy - thick/2, rail.w, thick}
		u.box(line, thick/2, alpha(fg, 47))
		line.w = width
		u.box(line, thick/2, accent)
		if dur > 0 {
			u.box(R{line.x + width - radius, cy - radius, radius * 2, radius * 2}, radius, accent)
		}
	}
	if u.theatre.active {
		u.text(R{r.x, cy - 12, 50, 24}, clock(pos), 13, sub, true)
		u.text(R{r.x + r.w - 50, cy - 12, 50, 24}, end, 13, sub, true, 2)
	} else if wide {
		u.text(R{r.x, cy + 8, 66, 20}, clock(pos), 12, sub, true)
		u.text(R{r.x + r.w - 66, cy + 8, 66, 20}, end, 12, sub, true, 2)
	}
	if (h.over || h.held) && dur > 0 {
		x := rail.x + int(float64(rail.w)*h.frac)
		s := clock(h.frac * dur)
		if idx := u.lineAt(h.frac * dur); idx >= 0 && !u.preview && !u.theatre.active {
			s += "    " + u.lines[idx].Text
		}
		w := min(rail.w, 23+len([]rune(s))*12)
		rect := R{max(7, min(u.W-w-7, x-w/2)), cy - 48, w, 32}
		u.box(rect, 8, fg)
		u.text(rect.shrink(4), s, 12, ink, true, 1)
	}
}
func (u *UI) lyricMenu() (string, []action) {
	t := u.now()
	var choices []action
	if u.lyricSynced {

		if u.lyricPath != "" {
			dir := filepath.Dir(u.lyricPath)
			choices = append(choices, action{"folder", "打开歌词文件夹", u.lyricSource, func() { u.fail(openExternal(dir)) }})
		}
		change := func(by int) func() {
			return func() {
				if ident(t) != ident(u.now()) {
					return
				}
				if u.db.LyricOffsets == nil {
					u.db.LyricOffsets = map[string]int{}
				}
				k := ident(t)
				offset := min(10000, max(-10000, u.db.LyricOffsets[k]+by))
				if by == 0 {
					offset = 0
					delete(u.db.LyricOffsets, k)
				} else {
					u.db.LyricOffsets[k] = offset
				}
				u.lyricShift = float64(offset) / 1000
				u.lyricManual = time.Time{}
				u.change()
				u.pop("lyrics")
				u.popupTime = time.Time{}
			}
		}
		choices = append(choices, action{"left", "歌词提前", "0.2 秒", change(-200)}, action{"right", "歌词延后", "0.2 秒", change(200)}, action{"history", "重置本曲时间差", fmt.Sprintf("%+.1f 秒", u.lyricShift), change(0)})
	}
	if t.Title != "" {
		choices = append(choices, action{"reload", "重新匹配歌词", u.lyricSource, func() { u.loadLyrics(true) }})
	}
	return "歌词", choices
}
func (u *UI) exportLRC() {
	if !u.lyricSynced {
		return
	}
	t, rows := u.local(u.now()), append([]player.Line(nil), u.lines...)
	for j := range rows {
		rows[j].At = max(0, rows[j].At+u.lyricShift)
	}
	go func() {
		dir, e := dialog.Pick(true)
		if e != nil {
			u.post(func() { u.fail(e) })
			return
		}
		if dir == "" {
			return
		}
		path, err := player.ExportLyrics(dir, t, rows)
		u.post(func() {
			if err != nil {
				u.fail(err)
			} else {
				u.notify("已导出 " + filepath.Base(path))
			}
		})
	}()
}

// The left column is a self-contained player. Opening the queue or scrolling
// through the lyrics never moves the sleeve, timeline or playback controls.
type stageLayout struct {
	split, top                            int
	art, info, slider, transport, reading R
}

func newStageLayout(w, h int) stageLayout {
	split := min(max(370, w*45/100), 750, h*9/10)
	top := min(104, h/9)
	bottom := min(60, max(20, h/17-8))
	info := min(115, max(74, h/8))
	gap := min(22, max(3, (h-500)/21))
	size := min(510, split*80/100, h-top-info-42-gap-60-bottom)
	block := size + info + 42 + gap + 60
	y := top + (h-top-bottom-block)/2
	x := (split - size) / 2
	art := R{x, y, size, size}
	song := R{x, y + size, size, info}
	rail := R{x, y + size + info, size, 42}
	m := min(max(33, w/18), max(30, (w-split-362)/2))
	width := min(770, w-split-2*m)
	reading := R{split + (w-split-width)/2, top, width, h - 2*top}
	return stageLayout{split, top, art, song, rail, R{x, rail.y + rail.h + gap, size, 60}, reading}
}
func (u *UI) toggleVinyl() {
	u.stage.modeFrom = u.stage.modeValue
	pos, _ := u.playbackTime()
	if u.stage.modeValue == 0 || u.stage.modeValue == 1 {
		u.stage.phaseOrigin = 22 * math.Round(pos/22)
	}
	u.db.Vinyl = !u.db.Vinyl
	u.stage.modeAt = time.Now()
	u.change()
}

func (u *UI) platter(r R, art string, tone C) {
	vinyl := u.db.Vinyl && !u.theatre.active
	target := 0.
	if vinyl {
		target = 1
	}
	mode := target
	if f := u.anim(u.stage.modeAt, 310); f < 1 && !u.theatre.active {
		mode = u.stage.modeFrom + (target-u.stage.modeFrom)*f
	}
	u.stage.modeValue = mode
	hint := "点按切换唱片 · 左右滑动切歌"
	if vinyl {
		hint = "转动唱片定位 · 点按切换封面"
	}
	if !vinyl && u.detail.original != nil {
		hint = "长按看原图 · 轻点切换黑胶"
	}
	if u.theatre.active {
		hint = "点按播放或暂停 · 左右滑动切歌"
		defer u.glassTransform(r)()
	}
	hit := u.hot("sleeve", r, hint)
	lens := u.sleeveLens(r, hit)
	dx, dy := hit.x-hit.startX, hit.y-hit.startY
	shift := 0
	if !hit.held && !hit.released && u.stage.releaseShift != 0 {
		shift = int(math.Round(float64(u.stage.releaseShift) * (1 - u.anim(u.stage.settleAt, 185))))
		if shift == 0 {
			u.stage.releaseShift = 0
		}
	}
	if hit.held {
		u.stage.releaseShift = 0
	}
	pos, dur := u.playbackTime()
	if lens {
		u.tip = ""
	} else if (hit.held || hit.clicked) && math.Hypot(dx, dy) > 8 {
		u.tip = ""
		if vinyl && dur > 0 {
			a, b := hit.x-float64(r.w)/2, hit.y-float64(r.h)/2
			if math.Hypot(a, b) > float64(r.w)*.10 {
				pos = dur * math.Mod(math.Atan2(b, a)+2.5*math.Pi, 2*math.Pi) / (2 * math.Pi)
				u.stage.preview = pos
				u.stage.scrubbing = hit.held
				if hit.clicked {
					u.intent = func() { u.jump(pos) }
				}
			}
		} else if !vinyl && math.Abs(dx) > math.Abs(dy) {
			if !u.db.ReduceMotion {
				shift = int(math.Round(46 * math.Tanh(dx/85)))
				if hit.released {
					u.stage.releaseShift = shift
					u.stage.settleAt = u.g.Now
					u.nextFrame()
				}
			}
			if hit.clicked && math.Abs(dx) > 55 {
				step := 1
				if dx > 0 {
					step = -1
				}
				u.intent = func() { u.step(step, false) }
			}
		}
	} else if hit.clicked {
		if u.theatre.active {
			u.intent = u.toggle
		} else {
			u.intent = u.toggleVinyl
		}
	}
	if hit.secondary && u.now().Title != "" {
		u.intent = func() { u.trackMenu(u.now()) }
	}
	mode *= u.deck.openProgress
	r = r.move(shift, 0)
	arrival := u.anim(u.trackTime, 260)
	r = r.shrink(int(float64(r.w) * .025 * (1 - arrival)))
	radius := max(8, r.w/32)
	rad := radius + int(float64(r.w/2-radius)*mode)
	if u.theatre.active {
		pic := u.detail.display
		if pic.Size().X == 0 {
			if a := u.imgs.get(art); a != nil {
				pic = a.pic
			}
		}
		u.prism(r, pic)
		if lens {
			u.loupe(r, hit)
		}
		return
	}
	// A single cached shadow replaces sixteen full-size translucent paths.
	shadow := u.imgs.shadows[0]
	if mode >= .5 {
		shadow = u.imgs.shadows[1]
	}
	if mode < .04 || mode > .96 {
		u.image(r.shrink(-max(2, r.w*17/222)), 0, shadow)
	}
	cx, cy := r.x+r.w/2, r.y+r.h/2
	if mode > 0 {
		if u.imgs.disc.Size().X > 0 {
			u.image(r, r.w/2, u.imgs.disc)
		} else {
			u.box(r, r.w/2, fg)
		}
		if dur > 0 {
			angle := pos / dur * math.Pi * 2
			px := cx + int(math.Sin(angle)*float64(r.w)*.466)
			py := cy - int(math.Cos(angle)*float64(r.w)*.466)
			u.box(R{px - 4, py - 4, 8, 8}, 4, ink)
		}
	}
	cover := r.shrink(int(float64(r.w) * .306 * mode))
	if mode > 0 && !u.db.ReduceMotion {
		position := u.stage.clock.read(u.g.Now, pos, u.progress.Playing && !u.stage.scrubbing && !u.buffering)
		pivot := f32.Pt(float32(u.p(cx)), float32(u.p(cy)))
		defer op.Affine(f32.Affine2D{}.Rotate(pivot, float32(mode*2*math.Pi*(position-u.stage.phaseOrigin)/22))).Push(u.g.Ops).Pop()
	}
	a := u.imgs.get(art)
	hd := &u.detail
	if hd.display.Size().X > 0 {
		u.image(cover, rad, hd.display)
		if f := u.anim(hd.ready, 160); f < 1 && a != nil && a.pic.Size().X > 0 {
			fade := paint.PushOpacity(u.g.Ops, float32(1-f))
			u.image(cover, rad, a.pic)
			fade.Pop()
		}
	} else if a != nil && a.pic.Size().X > 0 {
		u.image(cover, rad, a.pic)
	} else {
		st := u.round(cover, rad).Push(u.g.Ops)
		u.landscape(R{cover.x - cover.w*63/100, cover.y, cover.w * 19 / 10, cover.h}, 0)
		st.Pop()
	}
	if lens {
		u.loupe(cover, hit)
	}
	if mode > .75 {
		u.box(R{cx - 9, cy - 9, 18, 18}, 9, fg)
		u.box(R{cx - 5, cy - 5, 10, 10}, 5, side)
	}
}

func (u *UI) fullPlayer() {
	t := u.now()
	art := first(t.Cover, u.playArt)
	layout := newStageLayout(u.W, u.H)
	tone := accent
	if img := u.imgs.get(art); img != nil && img.tone.A > 0 {
		tone = img.tone
	}
	if t.Cover == "" && u.playArt == "" {
		tone = rgb(0x567d9b)
	}
	u.gradient(R{0, 0, layout.split + layout.split/4, u.H}, 0, mix(bg, tone, .158), bg, false)
	u.stage.scrubbing = false
	headY := layout.top / 2
	margin := min(layout.art.x, layout.split/11)
	u.button("exit", R{margin - 12, headY - 22, 44, 44}, "down", "收起播放页 · Esc", 28, fg, func() { u.full = false })
	album := t.Album
	if album == t.Title || album == "" {
		album = tr("正在播放")
	}
	u.mediaText(R{margin + 40, headY - 18, layout.split - 2*margin - 74, 36}, album, 14, sub, true)
	u.button("stageFull", R{layout.split - margin - 30, headY - 20, 40, 40}, "fullscreen", "全屏播放 · F11", 24, fg, u.toggleTheatre)

	if u.deck.openProgress == 1 {
		u.platter(layout.art, art, tone)
	}
	info := layout.info
	ty := info.y + info.h/2 + 3
	size := min(31, max(21, info.w/15))
	u.mediaText(R{info.x, ty - size - 6, info.w - 80, size + 13}, first(t.Title, tr("未在播放")), size, fg, true)
	by := t.Artist
	if by == "" && album == tr("正在播放") && t.Album != t.Title {
		by = t.Album
	}
	u.mediaText(R{info.x, ty + 9, info.w - 80, 26}, by, min(17, max(14, info.w/27)), sub, false)
	if t.Title != "" {
		u.likeBtn("playerlike", R{info.x + info.w - 73, ty - 20, 40, 40}, t)
		u.button("playermenu", R{info.x + info.w - 31, ty - 20, 40, 40}, "more", "歌曲菜单", 24, fg, func() { u.trackMenu(t) })
	}
	u.seek(layout.slider, true)
	u.controls(layout.transport, true)

	defer u.floatBy(0, 54*(1-u.deck.openProgress))()
	area := layout.reading
	edge := area.x + area.w
	inQueue := u.playerTab == "queue"
	underlineW := []int{u.labelWidth(tr("歌词"), 20, bodyText), u.labelWidth(tr("队列"), 20, bodyText)}
	underlineX := []int{area.x, area.x + underlineW[0] + 25}
	tabEnd := underlineX[1] + underlineW[1] + 14
	for j, label := range []string{"歌词", "队列"} {
		key := []string{"lyrics", "queue"}[j]
		r := R{underlineX[j] - 7, headY - 21, underlineW[j] + 14, 42}
		h := u.hot("panel"+key, r, "")
		col := dim
		if h.over || u.playerTab == key {
			col = fg
		}
		u.text(r, label, 20, col, true, 1)
		if h.clicked && u.playerTab != key {
			u.intent = func() {
				u.playerTab = key
				u.deck.drag = queueDrag{}
				u.stage.switchAt = time.Now()
				if key == "lyrics" {
					u.fetchLyrics()
				} else {
					u.queueScroll = max(0, u.db.Current*62-78)
				}
			}
		}
	}
	travel := u.anim(u.stage.switchAt, 245)
	if !inQueue {
		travel = 1 - travel
	}
	u.box(R{area.x + int(float64(underlineX[1]-area.x)*travel), headY + 21, underlineW[0] + int(float64(underlineW[1]-underlineW[0])*travel), 2}, 2, accent)
	if inQueue {
		u.text(R{tabEnd, headY - 17, edge - tabEnd - 49, 34}, fmt.Sprintf("%d 首", len(u.db.Queue)), 13, sub, true, 2)
		if len(u.db.Queue) > 0 {
			u.button("clearqueue", R{edge - 32, headY - 20, 40, 40}, "removeall", "清空队列", 20, sub, u.clearQueue)
		}
		u.readingTab(area, 1, u.queuePanel)
	} else {
		if t.Title != "" {
			if u.g.Now.Before(u.lyricManual) && u.lyricSynced {
				u.pill("follow", R{edge - 176, headY - 16, 96, 32}, "", "回到当前行", true, func() { u.lyricManual = time.Time{} })
			} else if u.lyricSynced {
				st := strings.TrimSpace(u.lyricSource)
				if st == "" {
					st = "LRC"
				} else if !strings.HasSuffix(st, "LRC") && !strings.HasSuffix(st, "TTML") {
					st += "  ·  LRC"
				}
				u.text(R{tabEnd, headY - 17, edge - tabEnd - 81, 34}, st, 12, sub, true, 2)
			}
			if u.lyricSynced {
				u.button("lrcExport", R{edge - 74, headY - 20, 40, 40}, "download", "导出 LRC 歌词", 21, sub, u.exportLRC)
			}
			u.button("lrcOptions", R{edge - 32, headY - 20, 40, 40}, "options", "调整同步与歌词来源", 21, sub, func() { u.pop("lyrics") })
		}
		u.readingTab(area, -1, u.lyricsPane)
	}
	footer := u.H - headY
	vw := min(area.w/3, 154)
	mw := 98
	if area.w < 354 {
		mw = 36
	}
	mixWidth := 0
	if !u.db.Exclusive {
		mixWidth = mw + 16
		u.mixButton(R{edge - vw - mixWidth, footer - 17, mw, 34})
	}
	desc := u.caption(t)
	if desc == "" && len(u.db.Queue) > 0 {
		desc = fmt.Sprintf("第 %d 首   /   共 %d 首", max(1, u.db.Current+1), len(u.db.Queue))
	}
	if area.w-vw-40-mixWidth < 130 {
		if !u.started && !u.buffering && len(u.db.Queue) > 0 {
			desc = fmt.Sprintf("%d  /  %d", max(1, u.db.Current+1), len(u.db.Queue))
		} else if u.started && !u.progress.Mixing {
			desc = u.shortSignal()
		} else if u.progress.Mixing {
			desc = "混音中"
		}
	}
	if desc == "" {
		desc = "播放音质"
	}
	sound := R{area.x - 8, footer - 18, area.w - vw - mixWidth - 8, 36}
	if u.started && !u.progress.Mixing && !u.preview && !u.progress.Loading {
		if sound.w < 204 || u.progress.Signal.Exclusive && sound.w < 252 {
			desc = u.shortSignal()
		}
		if u.progress.Signal.Exclusive {
			desc = "独占 · " + desc
		}
	}
	h := u.hot("stageSignal", sound, "播放音质与输出")
	u.box(sound, 9, alpha(fg, byte(15*u.hover(h))))
	u.icon(R{area.x - 2, footer - 18, 22, 36}, "audio", 21, sub)
	u.text(R{area.x + 28, footer - 18, sound.w - 38, 36}, desc, 13, sub, true)
	if h.clicked {
		u.intent = func() { u.pop("sound") }
	}
	u.volume(R{edge - vw, footer - 19, vw, 38})
}

// Keep text layout and hit testing in the same coordinate system while the
// reading pane slides. The player, header and footer remain stationary.
func (u *UI) readingTab(area R, dir int, draw func(R)) {
	f := u.anim(u.stage.switchAt, 185)
	if f >= 1 {
		draw(area)
		return
	}
	clipper := clip.Rect(u.px(area)).Push(u.g.Ops)
	move := op.Affine(f32.Affine2D{}.Offset(f32.Pt(float32(dir*14)*u.scale*float32(1-f), 0))).Push(u.g.Ops)
	draw(area)
	move.Pop()
	if !u.theatre.active {
		u.box(area, 0, alpha(bg, byte(156*(1-f))))
	}
	clipper.Pop()
}

// Precompute line boxes once per lyric/viewport. Shaping long lines at their
// largest size avoids text reflow when the active line grows or shrinks.
type verseLayout struct {
	head   *player.Line
	area   R
	scale  float32
	size   int
	edges  []int
	blocks []verseBlock
	sp     float32
	height int
}

func (u *UI) verses(area R) *verseLayout {
	v := &u.stage.flow
	if v.head == &u.lines[0] && len(v.edges) == len(u.lines)+1 && v.area == area && v.scale == u.scale && v.sp == u.g.Metric.PxPerSp && (v.blocks != nil) == u.theatre.active {
		return v
	}
	size := min(44, max(24, min(area.w/14, area.h/14)))
	timed := u.lines[0].At >= 0
	if !timed {
		size = size * 4 / 5
	}
	*v = verseLayout{head: &u.lines[0], area: area, scale: u.scale, sp: u.g.Metric.PxPerSp, size: size, edges: make([]int, len(u.lines)+1)}
	if u.theatre.active {
		u.theatreVerses(v, timed)
	} else {
		spacing := min(size, max(16, area.h/8-size*3/2))
		for j, l := range u.lines {
			height := size * 3 / 2
			if len([]rune(l.Text))*size*5/4 > area.w-21 {
				h, _ := u.typeExtent(l.Text, verseText, size, area.w-21)
				height = max(height, h)
			}
			v.edges[j+1] = v.edges[j] + height + spacing
		}
	}
	v.height = v.edges[len(u.lines)]
	if timed {
		start := max(0, (area.h-v.edges[1])/2)
		end := max(0, (area.h-v.height+v.edges[len(u.lines)-1]+1)/2)
		for i := range v.edges {
			v.edges[i] += start
		}
		v.height += start + end
		u.lyricOffset = -1
	}
	return v
}

func (u *UI) lyricsPane(area R) {
	if len(u.lines) == 0 {
		msg := first(u.lyrMsg, "暂无歌词")
		empty := u.now().Title == ""
		if empty {
			msg = "选择一首歌，开始聆听"
		}
		cx, cy := area.x+area.w/2, area.y+area.h/2
		u.icon(R{cx - 26, cy - 65, 52, 52}, "lyrics", 46, mix(bg, dim, .58))
		u.text(R{area.x, cy - 5, area.w, 36}, msg, 17, sub, true, 1)
		if empty {
			u.pill("findSong", R{cx - 53, cy + 47, 106, 36}, "", "浏览音乐", false, func() { u.full = false })
		} else if !u.preview && !strings.Contains(msg, "正在") {
			u.pill("retryLyrics", R{cx - 60, cy + 47, 120, 36}, "reload", "重新匹配", false, func() { u.loadLyrics(true) })
		}
		return
	}
	v := u.verses(area)
	pos, _ := u.playbackTime()
	active := u.lineAt(pos)
	timed := u.lines[0].At >= 0
	st := &u.stage
	if active != st.lastLine {
		st.previous, st.lastLine = st.lastLine, active
		st.highlight = u.g.Now
	}
	if timed {
		i := max(0, active)
		target := max(0, (v.edges[i]+v.edges[i+1]-area.h)/2)
		switch {
		case u.theatre.active && (!u.g.Now.Before(u.lyricManual) || st.scrubbing):
			// The scroll coordinate is just the bookmark for manual browsing.
			// A timed line never animates a column in the immersive view.
			u.lyricOffset, st.target = target, target
			st.followAt = time.Time{}
		case u.lyricOffset < 0 || st.scrubbing:
			u.lyricOffset = target
			st.target = target
			st.followAt = time.Time{}
			st.highlight = time.Time{}
		case u.g.Now.Before(u.lyricManual):
			st.followAt = time.Time{}
			st.target = -1
			u.later(u.lyricManual)
		case u.lyricOffset != target:
			if st.target != target || st.followAt.IsZero() {
				st.from, st.target, st.followAt = u.lyricOffset, target, u.g.Now
			}
			if math.Abs(float64(target-st.from)) > float64(area.h) {
				u.lyricOffset = target
			} else {
				u.lyricOffset = st.from + int(math.Round(float64(target-st.from)*u.verseEase(st.followAt, 380)))
			}
		default:
			st.followAt = time.Time{}
			st.target = target
		}
	}
	u.scroll("lyric", area, &u.lyricOffset, v.height, func(y int) {
		if timed && u.theatre.active && !u.g.Now.Before(u.lyricManual) {
			u.spotlight(v, active, pos)
			return
		}
		focus := u.verseEase(st.highlight, 300)
		start := max(0, sort.SearchInts(v.edges, area.y-y)-1)
		for j := start; j < len(u.lines); j++ {
			row := R{area.x, y + v.edges[j], area.w - 13, v.edges[j+1] - v.edges[j]}
			if row.y >= area.y+area.h {
				break
			}
			l := u.lines[j]
			col, scale := sub, 1.
			strength, hover := 0., 0.
			if timed {
				if j == active {
					strength = focus
				} else if j == st.previous {
					strength = 1 - focus
				}
				distance := math.Abs(float64(row.y+row.h/2-area.y-area.h/2)) / float64(area.h/2)
				col = mix(mix(dim, bg, distance*.43), accent, strength)
				scale = .8 + .2*strength
				if u.theatre.active {
					minScale := math.Min(1, 16./float64(v.blocks[j].size))
					scale = max(minScale, .5+.12*max(0., 1-distance))
					scale += (1 - scale) * strength
				}
				h := u.hot(fmt.Sprint("lyric", j), row, "跳到 "+clock(l.At+u.lyricShift))
				if over := u.hover(h); over > 0 && (!u.theatre.active || u.theatre.chrome.x > .5) {
					hover = over
					if u.theatre.active {
						col = mix(col, ink, hover)
					} else {
						col = mix(col, fg, hover)
					}
					if u.theatre.active {
						scale += max(0., .78-scale) * hover
					} else {
						scale = max(.8+.045*hover, scale)
					}
				}
				scale -= .035 * u.press(h)
				if h.clicked && (!u.theatre.active || !u.theatre.moved) {
					u.intent = func() { u.jump(l.At + u.lyricShift) }
				}
			}
			if u.theatre.active {
				u.drawVerse(&v.blocks[j], area, row, scale, strength, hover, timed)
				continue
			}
			anchor := row.x
			pivot := f32.Pt(float32(u.p(anchor)), float32(u.p(row.y+row.h/2)))
			s := op.Affine(f32.Affine2D{}.Scale(pivot, f32.Pt(float32(scale), float32(scale)))).Push(u.g.Ops)
			line := l.Text
			if len(u.lines) == 1 && l.At < 0 && line == "纯音乐" {
				line = tr(line)
			}
			u.rawTypeset(R{row.x, row.y, row.w - 8, row.h}, line, v.size, col, true, 0, verseText)
			s.Pop()
		}
	})
	if timed && !u.theatre.active {
		h := min(60, area.h/8)
		u.gradient(R{area.x, area.y, area.w - 10, h}, 0, bg, alpha(bg, 0), true)
		u.gradient(R{area.x, area.y + area.h - h, area.w - 10, h}, 0, alpha(bg, 0), bg, true)
		if u.g.Now.Before(u.lyricManual) {
			u.later(u.lyricManual)
		}
	}
}
