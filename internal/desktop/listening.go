package desktop

import (
	"fmt"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op/clip"
	"math"
	"slices"

	"time"
)

func (u *UI) expand(tab string) {
	u.drawer = ""
	u.deck.queue = false
	u.deck.slide = queueSlide{}
	u.deck.drag = queueDrag{}
	if u.frame > 0 {
		u.g.Execute(key.FocusCmd{})
	}
	u.full = true
	u.stage.switchAt = time.Time{}
	u.playerTab = tab

	u.queueScroll = max(0, u.db.Current*62-78)
	if tab == "lyrics" {
		u.fetchLyrics()
	}
}
func (u *UI) likeBtn(id string, r R, t T) {
	if t.Title == "" {
		return
	}
	k, c := "heart", sub
	if u.hearts[ident(t)] {
		k = "liked"
		c = accent
	}
	hint := "喜欢"
	if k == "liked" {
		hint = "取消喜欢"
	}
	size := 19
	if u.deck.liked == ident(t) && !u.db.ReduceMotion {
		fade := u.anim(u.deck.likedAt, 330)
		size += int(6 * math.Sin(math.Pi*fade))
	}
	u.button(id, r, k, hint, size, c, func() { u.deck.liked = ident(t); u.deck.likedAt = time.Now(); u.like(t) })
}
func (u *UI) controls(r R, large bool) {
	fg, sub, accent, ink, side := u.transportColors()
	mid := r.x + r.w/2
	gap := min(64, r.w/5)
	size := 47
	if large {
		size = 56
	}
	at := func(d int) R { return R{mid + d*gap - 19, r.y + r.h/2 - 19, 38, 38} }
	c := sub
	if u.db.Shuffle {
		c = accent
	}
	randomTip := "开启随机播放"
	if u.db.Shuffle {
		randomTip = "关闭随机播放"
	}
	if u.db.Shuffle {
		u.box(at(-2).shrink(2), 10, mix(side, accent, .12))
	}
	u.button("shuffle", at(-2), "shuffle", randomTip+" · Ctrl+S", 22, c, u.toggleShuffle)
	if len(u.db.Queue) > 0 {
		u.button("prev", at(-1), "prev", "上一首", 27, fg, func() { u.step(-1, false) })
		u.button("next", at(1), "next", "下一首", 27, fg, func() { u.step(1, false) })
	} else {
		u.icon(at(-1), "prev", 27, dim)
		u.icon(at(1), "next", 27, dim)
	}
	k := "repeat"
	c = sub
	if u.db.Repeat > 0 {
		c = accent
	}
	if u.db.Repeat == 2 {
		k = "one"
	}
	u.button("repeat", at(2), k, []string{"切换到列表循环", "切换到单曲循环", "关闭循环"}[u.db.Repeat], 20, c, func() {
		u.cancelMix()
		u.db.Repeat = (u.db.Repeat + 1) % 3
		u.change()
		u.notify([]string{"循环已关闭", "列表循环", "单曲循环"}[u.db.Repeat])
	})
	if u.theatre.active && u.db.Repeat > 0 {
		r := at(2)
		u.box(R{r.x + r.w/2 - 2, r.y + r.h - 4, 4, 4}, 2, ink)
	}
	k = "play"
	if u.progress.Playing || u.progress.Loading {
		k = "pause"
	}
	if u.buffering {
		k = "stop"
	}
	main := R{mid - size/2, r.y + (r.h-size)/2, size, size}
	tip := "播放"
	if k == "pause" {
		tip = "暂停"
	} else if k == "stop" {
		tip = "取消缓冲"
	}
	if len(u.db.Queue) == 0 && len(u.songs()) == 0 {
		u.box(main, 66, raised)
		u.icon(main, k, size*2/3, dim)
		return
	}
	h := u.hot("toggle", main, tip)
	defer u.zoomAt(main, 1+.055*u.hover(h)-.12*u.press(h))()
	c = mix(fg, accent, u.hover(h))
	if large {
		c = mix(accent, fg, u.hover(h))
	}
	u.box(main, 66, c)
	u.icon(main, k, size*2/3, ink)
	if h.clicked {
		u.intent = u.toggle
	}
}
func wheelVolume(level, delta float64) float64 {
	step := .02
	if level <= .2 {
		step = .01
	}
	amount := min(1, math.Abs(delta)/75) * step
	next := level - math.Copysign(amount, delta)
	if next < .000001 {
		return 0
	}
	if next > .999999 {
		return 1
	}
	return next
}

func (u *UI) volume(r R) {
	_, sub, _, _, _ := u.transportColors()
	k := "loud"
	if u.db.Volume == 0 {
		k = "mute"
	}
	set := func(v float64) {
		if u.db.Volume == v {
			return
		}
		u.audio.SetVolume(v)
		if u.transition != nil {
			u.transition.audio.SetVolume(v)
		}
		u.db.Volume = v
		u.change()
	}
	if !u.blocked && u.drawer == "" {
		target := u.target("volumeWheel")
		for {
			e, ok := u.g.Event(pointer.Filter{Target: target, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -10000, Max: 10000}})
			if !ok {
				break
			}
			delta := float64(e.(pointer.Event).Scroll.Y / u.scale)
			if delta != 0 {
				set(wheelVolume(u.db.Volume, delta))
			}
		}
		defer func() {
			st := clip.Rect(u.px(r)).Push(u.g.Ops)
			pass := pointer.PassOp{}.Push(u.g.Ops)
			event.Op(u.g.Ops, target)
			pass.Pop()
			st.Pop()
		}()
	}
	tip := "静音"
	if u.db.Volume == 0 {
		tip = "取消静音"
	}
	u.button("volume", R{r.x, r.y, 34, r.h}, k, tip, 20, sub, func() {
		if u.db.Volume > 0 {
			u.volumeBefore = u.db.Volume
			set(0)
		} else {
			v := u.volumeBefore
			if v == 0 {
				v = .08
			}
			set(v)
		}
	})
	if r.w >= 82 {
		u.bar("volume", R{r.x + 39, r.y, r.w - 39, r.h}, u.db.Volume, set, sub)
	}
}
func (u *UI) caption(t T) string {
	if u.progress.Mixing && u.transition != nil {
		return "混入  ·  " + u.transition.track.Title
	}
	if u.buffering || u.progress.Loading {
		return "正在缓冲…"
	}
	if u.preview {
		return "试听片段"
	}
	if u.started && u.progress.Signal.Codec != "" {
		s := u.progress.Signal
		if s.Atmos {
			return signalFormat("Dolby Atmos", 0, s.Rate)
		}
		return signalFormat(s.Codec, s.Bits, s.Rate)
	}
	if u.local(t).Path != "" && !u.streaming {
		return first(u.local(t).Info, "本地音乐")
	}
	if u.started {
		return "播放音质"
	}
	return ""
}

const transportH = 87

// Preserve both sides of the playhead when starting one song from a list.
func (u *UI) queueIndex(t T) int {
	if u.db.Current >= 0 && ident(u.now()) == ident(t) {
		return u.db.Current
	}
	if i := find(u.db.Queue, t); i >= 0 {
		return i
	}
	i := min(len(u.db.Queue), max(0, u.db.Current+1))
	u.insertQueue(i, t)
	return i
}
func (u *UI) rowIcon(t T) string {
	if !u.preview && ident(t) != "" && ident(t) == ident(u.now()) {
		if u.buffering {
			return "stop"
		}
		if u.started && (u.progress.Playing || u.progress.Loading) {
			return "pause"
		}
	}
	return "play"
}
func (u *UI) selectTrack(i int) {
	if i == u.db.Current && !u.preview && (u.started || u.buffering) {
		u.toggle()
		return
	}
	u.playAt(i, false)
}
func (u *UI) playOne(t T) {
	if (u.db.Shuffle || u.db.AutoMix && !u.db.Exclusive) && len(u.db.Queue) == 0 {
		if ts := u.playbackList(); len(ts) > 1 {
			if j := find(ts, t); j >= 0 {
				u.queueChanged()
				u.db.Queue = slices.Clone(ts)
				u.db.Current = j
				u.db.ShuffleOrder = nil
				if u.db.Shuffle {
					u.db.shuffleFrom(j)
				}
				u.playAt(u.db.Current, false)
				return
			}
		}
	}
	u.selectTrack(u.queueIndex(t))
}

func (u *UI) mini() {
	y := u.H - transportH
	cy := y + transportH/2 + 1
	margin := min(47, u.margin)
	u.box(R{0, y, u.W, transportH}, 0, side)
	t := u.now()
	ctr := min(316, u.W*29/100)
	x := (u.W - ctr) / 2
	end := x - 16
	song := R{margin - 5, cy - 33, end - margin - 42, 66}
	h := u.hot("now", song, "点按或上拖展开 · Ctrl+L")
	if h.clicked && !u.deck.gesture.consumed {
		u.intent = func() { u.expand("lyrics") }
	}
	if h.secondary && t.Title != "" {
		u.intent = func() { u.trackMenu(t) }
	}
	art := R{margin, cy - 29, 58, 58}
	if u.deck.openProgress == 0 && t.Title != "" {
		u.cover(art, 8, first(t.Cover, u.playArt))
	} else if u.deck.openProgress == 0 {
		u.box(art, 9, mix(side, accent, .085))
		u.mark(art.x+13, art.y+13)
	}
	if f := u.hover(h); f > 0 {
		u.box(art, 8, alpha(fg, byte(115*f)))
		if f > .28 {
			u.icon(art, "up", 26, ink)
		}
	}
	label := first(t.Artist, t.Album)
	if u.preview || u.buffering || u.progress.Loading || u.progress.Mixing {
		label = tr(u.caption(t))
	}
	dy := -25
	if label == "" {
		dy = -13
	}
	u.mediaText(R{margin + 72, cy + dy, song.w - 79, 26}, first(t.Title, tr("未在播放")), 15, fg, true)
	u.mediaText(R{margin + 72, cy + 3, song.w - 79, 21}, label, 13, sub, false)
	u.likeBtn("nowlike", R{end - 40, cy - 19, 38, 38}, t)
	u.controls(R{x, cy - 29, ctr, 58}, false)
	edge := u.W - margin
	if u.W >= 990 {
		u.button("miniFull", R{edge - 32, cy - 19, 38, 38}, "fullscreen", "全屏播放 · F11", 24, sub, u.toggleTheatre)
		edge -= 41
	}
	c := sub
	if u.deck.queue {
		c = accent
		u.box(R{edge - 31, cy - 19, 38, 38}, 10, mix(side, accent, .085))
	}
	u.button("queue", R{edge - 31, cy - 19, 38, 38}, "list", "播放队列 · Ctrl+Q", 26, c, func() { u.showQueue(!u.deck.queue) })
	available := edge - 74 - (x + ctr)
	badge := min(72, available-123)
	if u.db.Exclusive {
		badge = 0
	}
	mw := 98
	if available < badge+mw+94 && !u.db.Exclusive {
		mw = 36
	}
	vw := min(150, available-badge-mw-5)
	if vw < 82 {
		vw = 82
	}
	mx := edge - 74 - vw - mw
	u.mixButton(R{mx, cy - 17, mw, 34})
	if badge > 0 {
		mx -= badge
		u.signalButton("signal", R{mx, cy - 15, badge - 7, 30}, false)
	}
	u.volume(R{edge - 62 - vw, cy - 19, vw, 38})
	u.stage.scrubbing = false
	pos, dur := u.playbackTime()
	bar := R{0, y - 7, u.W, 16}
	a := u.hot("timeline", bar, "")
	if dur > 0 && (a.held || a.clicked) {
		pos = a.frac * dur
		if a.clicked {
			u.intent = func() { u.jump(pos) }
		}
	}
	if space := mx - 12 - (x + ctr); space > 112 && dur > 0 {
		u.text(R{mx - 124, cy - 14, 110, 28}, clock(pos)+"  /  "+clock(dur), 12, sub, true, 2)
	} else if space >= 44 && dur > 0 {
		u.text(R{mx - 56, cy - 14, 44, 28}, clock(pos), 12, sub, true, 2)
	}
	thick := 3
	if dur > 0 {
		strength := u.hover(a)
		if a.held {
			strength = 1
		}
		thick += int(3 * strength)
	}
	fill := int(float64(u.W) * min(1, max(0, pos/max(.1, dur))))
	u.box(R{0, y - thick/2, u.W, thick}, 0, hair)
	u.box(R{0, y - thick/2, fill, thick}, 0, accent)
	if (a.over || a.held) && dur > 0 {
		u.box(R{fill - 7, y - 7, 14, 14}, 7, accent)
		mouse := int(a.frac * float64(u.W))
		preview := clock(a.frac * dur)
		if j := u.lineAt(a.frac * dur); j >= 0 && !u.preview {
			preview += "   " + u.lines[j].Text
		}
		width := min(440, len([]rune(preview))*12+22)
		bubble := R{max(8, min(u.W-width-8, mouse-width/2)), y - 49, width, 33}
		u.box(bubble, 8, fg)
		u.text(bubble.shrink(4), preview, 12, ink, true, 1)
	}
}

type queueSlide struct {
	motion   spring
	progress float64
}
type queueDrag struct {
	active   bool
	src, dst int
	y, grab  int
	scrollAt time.Time
	identity string
}

func (u *UI) showQueue(on bool) {
	d := &u.deck
	if on == d.queue {
		return
	}
	d.queue = on
	d.slide.motion.x = d.slide.progress
	d.drag = queueDrag{}
	if on {
		if u.frame > 0 {
			u.g.Execute(key.FocusCmd{})
		}
		u.queueScroll = max(0, u.db.Current*62-105)
	}
	u.wake()
}
func (u *UI) queueSheet() {
	state := &u.deck.slide
	if !u.deck.queue && state.progress == 0 {
		return
	}
	to := 0.
	if u.deck.queue {
		to = 1
	}
	state.progress = u.follow(&state.motion, to, 33, .002)
	if state.progress == 0 {
		u.later(u.g.Now)
		return
	}
	r := R{0, 0, u.W, u.H - transportH - 8}
	if u.hot("qOutside", r, "").clicked {
		u.intent = func() { u.showQueue(false) }
	}
	u.box(R{0, 0, u.W, u.H - transportH}, 0, alpha(fg, byte(46*state.progress)))
	width := min(478, max(392, u.W*35/100))
	xx := u.W - int(float64(width)*state.progress)
	defer u.floatBy(float64(u.W-xx)-float64(width)*state.progress, 0)()
	u.hot("qBackground", R{xx, 0, width, u.H - transportH}, "")
	u.gradient(R{xx - 19, 0, 19, u.H - transportH}, 0, alpha(fg, 0), alpha(fg, 20), false)
	u.box(R{xx, 0, width, u.H - transportH}, 0, side)
	titleW := u.labelWidth(tr("播放队列"), 23, displayText)
	u.text(R{xx + 26, 20, titleW, 38}, "播放队列", 23, fg, true)
	u.text(R{xx + 40 + titleW, 23, width - titleW - 144, 34}, fmt.Sprintf("%d 首", len(u.db.Queue)), 14, dim, false)
	if len(u.db.Queue) > 0 {
		u.button("qClear", R{xx + width - 99, 19, 38, 38}, "removeall", "清空队列", 20, sub, u.clearQueue)
	}
	u.button("qClose", R{xx + width - 55, 19, 38, 38}, "close", "收起队列", 22, fg, func() { u.showQueue(false) })
	u.line(xx+26, 75, xx+width-26, 75, hair)
	u.queuePanel(R{xx + 16, 84, width - 21, r.h - 84})
}
func (u *UI) queuePanel(r R) {
	fg, sub, dim, accent, raised, base := fg, sub, dim, accent, raised, base
	nowFill := mix(side, accent, .085)
	if u.theatre.active {
		fg, sub, dim, accent = ink, alpha(ink, 177), alpha(ink, 105), ink
		raised, base, nowFill = rgb(0x303038), alpha(ink, 17), alpha(ink, 31)
	}

	if len(u.db.Queue) == 0 {
		u.icon(r.move(0, -36), "list", 55, dim)
		u.text(r.move(0, 17), "队列还是空的", 18, fg, true, 1)
		u.text(r.move(0, 46), "从歌曲菜单加入待播歌曲", 13, sub, false, 1)
		return
	}
	drag := &u.deck.drag
	if drag.active && (drag.src >= len(u.db.Queue) || ident(u.db.Queue[drag.src]) != drag.identity) {
		*drag = queueDrag{}
	}
	if drag.active && u.drawer == "" {
		dt := max(0., min(.04, u.g.Now.Sub(drag.scrollAt).Seconds()))
		drag.scrollAt = u.g.Now
		step := int(math.Round(dt * 535))
		if drag.y < r.y+15 && u.queueScroll > 0 {
			u.queueScroll -= step
			u.nextFrame()
		}
		if drag.y > r.y+r.h-15 && u.queueScroll+r.h < len(u.db.Queue)*62 {
			u.queueScroll += step
			u.nextFrame()
		}
	}
	u.scroll("queue", r, &u.queueScroll, len(u.db.Queue)*62, func(y int) {
		render := func(row R, j int, hover, dragging bool) {
			t := u.db.Queue[j]
			c := fg
			if dragging {
				u.box(row, 9, raised)
			} else if j == u.db.Current {
				c = accent
				u.box(row, 9, nowFill)
			} else if hover {
				u.box(row, 9, base)
			}
			cy := row.y + 30
			u.icon(R{row.x + 2, cy - 12, 24, 24}, "grip", 24, dim)
			u.cover(R{row.x + 29, cy - 21, 42, 42}, 6, t.Cover)
			end := row.x + row.w
			width := row.w - 146
			u.mediaText(R{row.x + 83, cy - 23, width, 24}, t.Title, 14, c, true)
			u.mediaText(R{row.x + 83, cy + 1, width, 20}, t.Artist, 12, sub, false)
			if !hover && u.progress.Mixing && u.transition != nil && j == u.transition.index {
				u.icon(R{end - 48, row.y, 34, 60}, "automix", 22, accent)
			} else if !hover && t.Seconds > 0 {
				u.text(R{end - 55, row.y, 43, 60}, clock(t.Seconds), 12, sub, false, 2)
			}
		}
		process := func(j int) {
			t := u.db.Queue[j]
			row := R{r.x, y + j*62, r.w - 11, 60}
			id := fmt.Sprintf("q:%d", j)
			priorY := row.y
			if prior := u.hits[id]; prior != nil && prior.frame+1 == u.frame {
				priorY = prior.bounds.y
			}
			h := u.hot(id, row, "")
			if (h.held || h.released) && !drag.active && math.Abs(h.startY-h.y) > 6 {
				*drag = queueDrag{active: true, src: j, dst: j, identity: ident(t), grab: int(h.startY), scrollAt: u.g.Now}
			}
			if drag.active && drag.src == j {
				if h.moved || h.released || drag.y == 0 {
					drag.y = priorY + int(h.y)
				}
				drag.dst = min(len(u.db.Queue)-1, max(0, (drag.y-y)/62))
				if h.released {
					src, dst := drag.src, drag.dst
					u.intent = func() { u.moveQueue(src, dst); u.deck.drag = queueDrag{} }
				} else if !h.held {
					*drag = queueDrag{}
				}
				return
			}
			shift := 0
			if drag.active {
				if j > drag.src && j <= drag.dst {
					shift = -62
				}
				if j < drag.src && j >= drag.dst {
					shift = 62
				}
				if shift != h.shiftTarget {
					h.shiftPrev = h.shiftNow
					h.shiftStart = u.g.Now
					h.shiftTarget = shift
				}
				h.shiftNow = shift + int(math.Round(float64(h.shiftPrev-shift)*(1-u.anim(h.shiftStart, 138))))
				row.y += h.shiftNow
			} else {
				h.shiftTarget = 0
				h.shiftNow = 0
			}
			hover := h.over && !drag.active
			render(row, j, hover, false)
			if h.clicked && !drag.active {
				u.intent = func() { u.selectTrack(j) }
			}
			if h.secondary {
				u.intent = func() { u.queueMenu(j, t) }
			}
			if hover {
				pass := pointer.PassOp{}.Push(u.g.Ops)
				u.button(id+"close", R{row.x + row.w - 38, row.y + 13, 34, 34}, "close", "从队列移除", 16, sub, func() { u.editQueue(j, 2) })
				pass.Pop()
			}
		}
		begin := max(0, (r.y-y)/62)
		last := min(len(u.db.Queue), (r.y+r.h-y)/62+1)
		src := -1
		if drag.active {
			src = drag.src
			process(src)
		}
		for j := begin; j < last; j++ {
			if j != src {
				process(j)
			}
		}
		if drag.active {
			b := R{r.x, max(r.y, min(r.y+r.h-60, drag.y-drag.grab)), r.w - 11, 60}
			u.box(b.move(0, 4).shrink(-2), 10, alpha(fg, 22))
			render(b, drag.src, false, true)
			u.box(R{b.x, b.y + 12, 3, 36}, 2, accent)
		}
	})
}

func (u *UI) moveQueue(i, j int) {
	tracks := u.db.Queue
	if i == j || min(i, j) < 0 || max(i, j) >= len(tracks) {
		return
	}
	u.queueChanged()
	if u.db.Shuffle {
		ord := u.db.ShuffleOrder
		v := ord[i]
		u.db.ShuffleOrder = slices.Insert(slices.Delete(ord, i, i+1), j, v)
	}
	selected := tracks[i]
	cur := u.db.Current
	if i < j {
		copy(tracks[i:j], tracks[i+1:j+1])
		if cur > i && cur <= j {
			u.db.Current--
		}
	} else {
		copy(tracks[j+1:i+1], tracks[j:i])
		if cur >= j && cur < i {
			u.db.Current++
		}
	}
	tracks[j] = selected
	if cur == i {
		u.db.Current = j
	}
	u.change()
}

func (u *UI) editQueue(i, n int) {
	ts := u.db.Queue
	if i < 0 || i >= len(ts) {
		return
	}
	if n == 2 {
		u.queueChanged()
		if u.db.Shuffle {
			ord := u.db.ShuffleOrder
			v := ord[i]
			ord = slices.Delete(ord, i, i+1)
			for j, id := range ord {
				if id > v {
					ord[j]--
				}
			}
			u.db.ShuffleOrder = ord
		}
		was := i == u.db.Current
		u.db.Queue = append(ts[:i], ts[i+1:]...)
		if was {
			resume := u.progress.Playing && !u.preview
			u.stop()
			u.db.Current = -1
			u.preview = false
			u.playArt = ""
			u.clearLyrics()
			if len(u.db.Queue) > 0 {
				u.db.Current = min(i, len(u.db.Queue)-1)
				if resume {
					u.playAt(u.db.Current, false)
				}
			}
		} else if i < u.db.Current {
			u.db.Current--
		}
	} else {
		j := i + 2*n - 1
		if j < 0 || j >= len(ts) {
			return
		}
		u.moveQueue(i, j)
		return
	}
	u.change()
}
func (u *UI) clearQueue() {
	u.confirm("清空队列", "停止当前播放并移除全部待播歌曲？", func() {
		u.stop()
		u.queueChanged()
		u.db.Queue = nil
		u.db.ShuffleOrder = nil
		u.db.Current = -1
		u.preview = false
		u.playArt = ""
		u.clearLyrics()
		u.change()
	})
}
