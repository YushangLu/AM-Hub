package desktop

import (
	"fmt"
	"gioui.org/f32"
	"gioui.org/io/event"
	"math"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

type deckState struct {
	gesture                       liftGesture
	liked                         string
	likedAt                       time.Time
	navFrom, navTo, navPos, width int
	navAt                         time.Time
	library                       string
	prints                        [1]paint.ImageOp
	printReady                    [1]time.Time
	queue                         bool
	slide                         queueSlide
	drag                          queueDrag
	shelves                       [2]shelfState
	rails                         map[int]*shelfState
	lift                          spring
	openProgress                  float64
}

func (u *UI) home(v R, x, w, dy int) {
	p := u.screen.Data
	list := p.Playlists
	if len(list) == 0 {
		list = p.Albums
	}
	if len(list) == 0 && len(p.Songs) == 0 {
		u.text(v, "暂时没有推荐内容", 16, sub, false, 1)
		return
	}
	if len(list) > 8 {
		list = list[:8]
	}
	cols := min(8, max(4, (w+54)/200))
	gap := min(24, max(16, w/53))
	cw := (w - (cols-1)*gap) / cols
	height := min(398, max(237, w*275/1000))
	top := min(30, max(19, w/44))
	pad := min(44, w/29)
	width := w * 57 / 100
	if len(p.Songs) == 0 {
		width = w
	}
	if len(list) == 0 {
		width = -pad
	}
	limit := top + height + 24
	for _, section := range [][]Card{p.Albums, p.Playlists} {
		if len(section) > 0 {
			limit += cw + 126
		}
	}
	recent := min(6, len(u.db.Recent))
	if recent > 0 {
		limit += 64 + recent*u.songHeight()
	}
	u.scroll("main", v, &u.screen.Offset, limit, func(start int) {
		y := start + top
		if y+height > v.y {
			if len(list) > 0 {
				u.hero = min(len(list)-1, max(0, u.hero))
				u.poster(R{x, y, width, height}, list)
			}
			if len(p.Songs) > 0 {
				u.ranking(R{x + width + pad, y, w - width - pad, height}, p.Songs)
			}
		}
		y += height
		for index, section := range [][]Card{p.Albums, p.Playlists} {
			if len(section) == 0 {
				continue
			}
			if y > v.y+v.h {
				break
			}
			if y+cw+126 > v.y {
				tab, name := "albums", "热门专辑"
				if index == 1 {
					tab, name = "playlists", "人气歌单"
				}
				u.homeTitle(R{x, y + 14, w, 43}, name, tab)
				u.shelf(index, tab, R{x, y + 68, w, cw}, cols, gap, section)
			}
			y += cw + 126
		}
		if recent > 0 && y < v.y+v.h {
			u.homeTitle(R{x, y + 15, w, 44}, "最近播放", "history")
			u.rows(x, y+64, w, v, u.db.Recent[:recent])
		}
	})
}

type shelfState struct {
	target           int
	position, pickup float64
	track            spring
	wheelUntil       time.Time
	pressed          bool
	dragged          bool
}

// Store the offset in cards, so a resize or a trackpad gesture can interrupt
// a page change without snapping the shelf to a different album.
func (u *UI) shelf(index int, tab string, r R, cols, gap int, items []Card) {
	var s *shelfState
	if index < 2 {
		s = &u.deck.shelves[index]
	} else {
		if u.deck.rails == nil {
			u.deck.rails = make(map[int]*shelfState)
		}
		s = u.deck.rails[index]
		if s == nil {
			s = &shelfState{}
			u.deck.rails[index] = s
		}
	}
	end := max(0, len(items)-cols)
	s.target = min(end, max(0, s.target))
	pitch := r.h + gap
	settle := func(next int) {
		s.track.x = s.position
		s.target = min(end, max(0, next))
		s.wheelUntil = time.Time{}
	}
	if end > 0 {
		for j, k := range []string{"left", "right"} {
			button := R{r.x + r.w - 72 + j*40, r.y - 48, 34, 34}
			if (j == 0 && s.target == 0) || (j == 1 && s.target == end) {
				u.icon(button, k, 21, rgb(0xb0b5bf))
			} else {
				u.box(button, 17, base)
				u.button(k+tab, button, k, []string{"上一组", "下一组"}[j], 21, fg, func() { settle(s.target + (2*j-1)*cols) })
			}
		}
	}
	viewport := R{r.x - 3, r.y - 9, r.w + 6, r.h + 62}
	defer clip.Rect(u.px(viewport)).Push(u.g.Ops).Pop()
	active := end > 0 && !u.blocked && u.drawer == ""
	if active {
		wheel := u.target("wheel" + tab)
		for {
			e, ok := u.g.Event(pointer.Filter{Target: wheel, Kinds: pointer.Scroll, ScrollX: pointer.ScrollRange{Min: -10000, Max: 10000}})
			if !ok {
				break
			}
			dx := float64(e.(pointer.Event).Scroll.X / u.scale)
			if dx != 0 {
				s.position = max(0., min(float64(end), s.position+dx/float64(pitch)))
				s.track = spring{x: s.position}
				s.target = int(math.Round(s.position))
				s.wheelUntil = u.g.Now.Add(90 * time.Millisecond)
			}
		}
		event.Op(u.g.Ops, wheel)
	}
	if !s.pressed {
		if u.g.Now.Before(s.wheelUntil) {
			u.later(s.wheelUntil)
		} else {
			s.position = u.follow(&s.track, float64(s.target), 29, .002)
		}
	}
	// Read the gesture before laying out the cards, then register the
	// pass-through target above them. Input and artwork use the same frame.
	var events op.CallOp
	var finish func()
	if active {
		rec := op.Record(u.g.Ops)
		pass := pointer.PassOp{}.Push(u.g.Ops)
		hit := u.hot("swipe"+tab, viewport, "")
		pass.Pop()
		events = rec.Stop()
		if (hit.held || hit.released) && !s.pressed {
			s.pickup = s.position
			s.track = spring{x: s.position}
			s.wheelUntil = time.Time{}
			s.pressed = true
			s.dragged = false
		}
		if s.pressed {
			delta := hit.x - hit.startX
			if math.Abs(delta) > 7 {
				s.dragged = true
			}
			if s.dragged {
				s.position = s.pickup - delta/float64(pitch)
				s.position = max(0, min(float64(end), s.position))
			}
			if !hit.held {
				s.pressed = false
				if s.dragged {
					target := int(math.Round(s.position))
					if math.Abs(delta) > 32 && target == int(math.Round(s.pickup)) {
						target -= int(math.Copysign(1, delta))
					}
					finish = func() { settle(target) }
				}
				s.dragged = false
			}
		}
	} else {
		s.pressed = false
		s.dragged = false
	}
	s.position = max(0, min(float64(end), s.position))
	first := int(math.Floor(s.position))
	last := min(len(items), int(math.Ceil(s.position))+cols)
	for j := first; j < last; j++ {
		dist := (float64(j) - s.position) * float64(pitch)
		delta := int(math.Round(dist))
		back := u.floatBy(dist-float64(delta), 0)
		u.card(R{r.x + delta, r.y, r.h, r.h}, items[j], index*10000+j)
		back()
	}
	if active {
		events.Add(u.g.Ops)
	}
	if finish != nil {
		u.intent = finish
	}
}

func (u *UI) homeTitle(r R, title, tab string) {
	size := 22
	if u.W < 960 {
		size = 20
	}
	tw := min(r.w-36, u.labelWidth(tr(title), size, displayText))
	h := u.hot("chartJump"+tab, R{r.x, r.y, tw + 36, r.h}, "")
	c := fg
	dx := 0
	if h.over {
		c = accent
		dx = int(4 * u.anim(h.enter, 165))
	}
	u.typeset(R{r.x, r.y, tw, r.h}, title, size, c, true, 1, displayText)
	u.icon(R{r.x + tw + 4 + dx, r.y + 1, 24, r.h}, "right", 22, c)
	if h.clicked {
		u.intent = func() {
			if tab == "history" {
				u.navigate("history", "")
				return
			}
			u.primary("charts")
			u.screen.Tab = tab
		}
	}
}
func (u *UI) ranking(r R, ts []T) {
	header := 44
	n := min(len(ts), 5)
	if r.h < 295 {
		n = min(4, n)
		header = 35
	}
	if len(u.screen.Data.Shelves) > 0 {
		for j, s := range u.screen.Data.Shelves {
			if len(s.Songs) > 0 {
				u.railTitle(R{r.x, r.y - 6, r.w - 79, 39}, j, s.Title)
				break
			}
		}
	} else {
		u.homeTitle(R{r.x, r.y - 6, r.w, 39}, "单曲热榜", "songs")
	}
	if len(ts) > 1 && r.w >= 237 {
		u.button("shuffleRank", R{r.x + r.w - 72, r.y - 4, 34, 34}, "shuffle", "随机播放", 20, sub, func() { u.startList(ts, 0, true) })
	}
	u.button("playRank", R{r.x + r.w - 34, r.y - 4, 34, 34}, "play", "播放全部", 24, accent, func() { u.play(ts, 0) })
	pitch := (r.h - header) / n
	for i, t := range ts[:n] {
		id := "hot:" + strconv.Itoa(i)
		y := r.y + header + i*pitch
		row := R{r.x - 7, y, r.w + 13, pitch}
		h := u.hot(id, row, "")
		c, rank := fg, dim
		if i < 3 {
			rank = accent
		}
		if f := u.hover(h); f > 0 {
			u.box(row, 10, mix(bg, base, f))
			c = mix(fg, accent, f)
		}
		if h.clicked {
			u.intent = func() { u.playOne(t) }
		}
		if h.secondary {
			u.intent = func() { u.trackMenu(t) }
		}
		s := min(pitch-9, 52)
		art := R{r.x + 34, y + (pitch-s)/2, s, s}
		u.typeset(R{r.x, y, 26, pitch}, fmt.Sprintf("%02d", i+1), 18, rank, false, 1, figureText)
		u.cover(art, 6, t.Cover)
		if h.over || u.started && ident(t) == ident(u.now()) {
			u.box(art, 6, alpha(fg, 113))
			k := u.rowIcon(t)
			if !h.over && u.progress.Playing {
				k = "audio"
			}
			u.icon(art, k, 23, ink)
		}
		left := art.x + s + 12
		end := r.x + r.w
		right := end - 98
		fs := 15
		if r.w < 402 {
			right = end - 45
			fs = 14
		}
		u.mediaText(R{left, y + pitch/2 - 23, right - left, 24}, t.Title, fs, c, true)
		u.mediaText(R{left, y + pitch/2 + 1, right - left, 21}, t.Artist, 13, sub, false)
		pass := pointer.PassOp{}.Push(u.g.Ops)
		if r.w >= 402 {
			if h.over || u.hearts[ident(t)] {
				u.likeBtn(id+"fav", R{end - 84, y + pitch/2 - 17, 34, 34}, t)
			} else if t.Seconds > 0 {
				u.text(R{end - 94, y, 45, pitch}, clock(t.Seconds), 13, dim, false, 2)
			}
		}
		u.button(id+"menu", R{end - 32, y + pitch/2 - 17, 34, 34}, "more", "歌曲菜单", 21, sub, func() { u.trackMenu(t) })
		pass.Pop()
	}
}

// The small Windows font set intentionally omits the system colour emoji font.
// Keep a separator between phrases without changing the title used for search.
func sleeveText(name string) string {
	if runtime.GOOS != "windows" {
		return name
	}
	decoration := func(r rune) bool { return r >= 0x1f300 && r <= 0x1faff || r == 0xfe0f || r == 0x200d }
	if strings.IndexFunc(name, decoration) < 0 {
		return name
	}
	var parts []string
	for _, word := range strings.FieldsFunc(name, decoration) {
		if s := strings.TrimSpace(word); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return name
	}
	return strings.Join(parts, " · ")
}

// Position is relative to the selected slide. Changing selection
// re-bases the same physical position, which permits a mid-flight reversal.
func (u *UI) switchPoster(j, n int) {
	if n < 2 || j == u.hero {
		return
	}
	delta := j - u.hero
	if delta > 1 || delta < -1 {
		u.visual.jumpFrom = u.hero
		delta = int(math.Copysign(1, float64(delta)))
	} else {
		u.visual.jumpFrom = -1
	}
	s := &u.visual.carousel
	s.x += float64(delta)
	s.x = max(-1., min(1., s.x))
	u.hero = (j + n) % n
}
func (u *UI) poster(r R, cs []Card) {
	x, y, w, h := r.x, r.y, r.w, r.h
	defer u.round(r, 17).Push(u.g.Ops).Pop()
	n := len(cs)
	hit := u.hot("featured", r, "")
	m := &u.visual
	shift := &m.carousel
	dragging := (hit.held || hit.released) && n > 1
	dx := hit.x - hit.startX
	if dragging {
		if !m.grabbed {
			m.pickup = shift.x
			m.grabbed = true
		}
		shift.x = max(-1., min(1., m.pickup+dx/float64(w)))
		shift.v = 0
		shift.at = time.Time{}
	} else {
		m.grabbed = false
		u.follow(shift, 0, 27, .0007)
		if shift.x == 0 {
			m.jumpFrom = -1
		}
	}
	if hit.released && n > 1 && math.Abs(dx) > 8 {
		m.grabbed = false
		if math.Abs(shift.x)*float64(w) > 32 {
			step := 1
			if shift.x > 0 {
				step = -1
			}
			u.intent = func() { u.switchPoster(u.hero+step, n) }
		}
		u.nextFrame()
	} else if hit.clicked {
		u.intent = func() { u.openCard(cs[u.hero]) }
	}
	exact := float64(w) * shift.x
	off := int(math.Round(exact))
	reset := u.floatBy(exact-float64(off), 0)
	if shift.x != 0 {
		dir := 1
		if shift.x > 0 {
			dir = -1
		}
		other := (u.hero + dir + n) % n
		if m.jumpFrom >= 0 && m.jumpFrom < n && !dragging {
			other = m.jumpFrom
		}
		u.printPoster(r.move(off+dir*w, 0), cs[other], other, false)
	}
	u.printPoster(r.move(off, 0), cs[u.hero], u.hero, true)
	reset()
	if n > 1 {
		for i, k := range []string{"left", "right"} {
			btn := R{x + w - 83 + i*34, y + h - 40, 32, 32}
			a := u.hot([]string{"prevSlide", "nextSlide"}[i], btn, []string{"上一张", "下一张"}[i])
			a1 := u.hover(a)
			if a1 > 0 {
				u.box(btn, 16, alpha(ink, byte(33*a1)))
			}
			u.icon(btn, k, 19, ink)
			if a.clicked {
				u.intent = func() { u.switchPoster(u.hero+2*i-1, n) }
			}
		}
		// Segments double as direct destinations, with the playlist name on hover.
		pitch := min(19, max(4, (w-w*6/100-95)/n))
		for j := range n {
			p := R{x + w*6/100 + j*pitch, y + h - 38, pitch, 28}
			a := u.hot(fmt.Sprintf("slide%d", j), p, sleeveText(cs[j].Title))
			bar := R{p.x + 1, p.y + 13, max(2, pitch-4), 2}
			col := alpha(ink, 112)
			if j == u.hero || a.over {
				col = ink
				bar.h = 3
			}
			u.box(bar, 2, col)
			if a.clicked {
				u.intent = func() { u.switchPoster(j, n) }
			}
		}
	}
}
func (u *UI) printPoster(r R, t Card, index int, active bool) {
	defer clip.Rect(u.px(r)).Push(u.g.Ops).Pop()
	w, h := r.w, r.h
	waiting := u.awaitingAlbum(t)
	cover := u.imgs.get(t.Cover)
	tint := []C{rgb(0x28483e), rgb(0x72283b), rgb(0x343a57), rgb(0x533425)}[index%4]
	fade := 0.
	if cover != nil && cover.pic.Size().X > 0 {
		fade = u.anim(cover.arrived, 260)
		tint = mix(tint, cover.tone, .33*fade)
	}
	u.gradient(r, 0, mix(fg, tint, .58), tint, false)
	margin := w * 6 / 100
	x := r.x + margin
	leftW := w * 42 / 100
	y := r.y + h*12/100
	col := rgb(0xfffcf4)
	pale := mix(tint, col, .76)
	name := "精选歌单"
	switch t.Kind {
	case "album":
		name = "精选专辑"
	case "category":
		name = "编辑专题"
	case "music-video":
		name = "精选 MV"
	case "external":
		name = "Apple Music"
	case "artist":
		name = "精选艺人"
	}
	u.line(x, y+10, x+24, y+10, pale)
	u.text(R{x + 34, y, 120, 20}, name, 13, pale, true)
	title := sleeveText(t.Title)
	span := 0.
	for _, ch := range title {
		if ch < 128 {
			span += .68
		} else {
			span++
		}
	}
	size := min(61, h*17/100)
	lines := 1
	if float64(size)*span > .91*float64(leftW) {
		size = max(1, int(.91*float64(leftW)/span))
		if size < h/10 {
			lines = 2
			size = max(18, min(h/10, int(1.75*float64(leftW)/span)))
		}
	}
	headline := R{x - 2, r.y + h*225/1000, leftW, h * 30 / 100}
	u.rawTypeset(headline, title, size, col, true, lines, displayText)
	subline := first(t.Artist, t.Detail)
	if subline != title {
		u.mediaText(R{x, r.y + h*53/100, leftW, 25}, subline, min(16, max(13, h/21)), pale, false)
	}
	bh := min(42, max(35, h/8))
	btn := R{x, r.y + h*68/100, 100, bh}
	k, label := "play", "播放"
	canPlay := t.Kind == "playlist" || t.Kind == "album"
	if !canPlay {
		k, label = "right", "查看"
	}
	if waiting {
		k, label = "stop", "取消"
	}
	strength, press := 0., 0.
	if active {
		b := u.hot("heroPlay", btn, "")
		strength = u.hover(b)
		press = u.press(b)
		if b.clicked {
			u.intent = func() {
				if canPlay {
					u.openAndPlay(t)
				} else {
					u.openCard(t)
				}
			}
		}
	}
	zoom := u.zoomAt(btn, 1+.035*strength-.07*press)
	u.box(btn, bh/2, col)
	u.icon(R{btn.x + 13, btn.y, 24, bh}, k, 22, fg)
	u.text(R{btn.x + 42, btn.y, 46, bh}, label, 15, fg, true)
	zoom()

	// The record and sleeve travel together. The disc peeks out a little
	// farther on hover while the sleeve stays within its hit area.
	hover := 0.
	if active {
		if h := u.hits["featured"]; h != nil && h.frame == u.frame {
			hover = u.hover(h)
		}
	}
	n := min(h*70/100, w*34/100)
	jacket := R{r.x + w*52/100, r.y + (h-n)/2 - 5, n, n}
	center := f32.Pt(float32(u.p(jacket.x+n/2)), float32(u.p(jacket.y+n/2)))
	pivot := op.Affine(f32.Affine2D{}.Rotate(center, float32(-.078+.034*hover))).Push(u.g.Ops)
	disc := jacket.shrink(max(3, n/45))
	disc.x += n * 36 / 100
	move := u.floatBy(hover*float64(n)*.09, 0)
	if u.imgs.disc.Size().X > 0 {
		u.image(disc, disc.w/2, u.imgs.disc)
		u.box(disc.shrink(disc.w*32/100), disc.w, accent)
	} else {
		u.box(disc, disc.w/2, fg)
	}
	move()
	u.image(jacket.shrink(-n/11).move(0, 6), 0, u.imgs.shadows[0])
	u.box(jacket.shrink(-1), 5, alpha(ink, 48))
	if fade < 1 {
		if t.Cover == "" || cover != nil && !cover.failed.IsZero() {
			mask := u.round(jacket, 4).Push(u.g.Ops)
			u.landscape(R{jacket.x - n*6/10, jacket.y, n * 19 / 10, n}, index)
			mask.Pop()
		} else {
			u.gradient(jacket, 4, mix(tint, ink, .19), mix(tint, ink, .08), true)
		}
	}
	if fade > 0 {
		if fade < 1 {
			o := paint.PushOpacity(u.g.Ops, float32(fade))
			u.image(jacket, 4, cover.pic)
			o.Pop()
		} else {
			u.image(jacket, 4, cover.pic)
		}
	}
	u.gradient(R{jacket.x + 3, jacket.y, 5, n}, 0, alpha(fg, 32), alpha(ink, 25), false)
	pivot.Pop()
}
func (u *UI) card(r R, t Card, index int) {
	id := fmt.Sprintf("card:%d:%s", index, t.ID)
	h := u.hot(id, R{r.x, r.y, r.w, r.h + 51}, "")
	rad := 8
	if t.Kind == "artist" {
		rad = r.w / 2
	}
	hover := u.hover(h)
	waiting := u.awaitingAlbum(t)
	art := r
	lift := u.floatBy(0, -4*hover)
	zoom := u.zoomAt(r, 1-.036*u.press(h))
	if hover > 0 {
		u.box(art.move(0, 4).shrink(-3), rad+4, alpha(fg, byte(17*hover)))
	}
	u.paintCover(art, rad, u.playlistCover(t.Cover, t.PlaylistArt))
	if h.clicked {
		u.intent = func() {
			if t.Kind == "music-video" {
				u.video(t)
			} else {
				u.openCard(t)
			}
		}
	}
	if h.over || hover > .005 || waiting {
		u.gradient(art, rad, alpha(fg, 0), alpha(fg, byte(102*hover)), true)
		if t.Kind == "playlist" || t.Kind == "album" {
			p := R{art.x + art.w - 49, art.y + art.h - 49, 39, 39}
			k, tip := "play", "播放"
			if waiting {
				k, tip = "stop", "取消载入"
			}
			pass := pointer.PassOp{}.Push(u.g.Ops)
			play := u.hot(id+"play", p, tip)
			pass.Pop()
			show := hover
			if waiting || u.db.ReduceMotion {
				show = 1
			}
			shift := u.floatBy(0, 7*(1-show))
			restore := u.zoomAt(p, .74+.26*show+.065*u.hover(play)-.13*u.press(play))
			u.box(p.move(0, 3), 22, alpha(fg, byte(45*show)))
			u.box(p, 22, alpha(ink, byte(250*show)))
			if show > .45 {
				u.icon(p, k, 25, fg)
			}
			restore()
			shift()
			if play.clicked {
				u.intent = func() { u.openAndPlay(t) }
			}
		}
	}
	zoom()
	lift()
	titleColor := mix(fg, accent, hover)
	align := 0
	if t.Kind == "artist" {
		align = 1
	}
	u.mediaText(R{r.x, r.y + r.h + 8, r.w, 22}, sleeveText(t.Title), 15, titleColor, true, align)
	u.mediaText(R{r.x, r.y + r.h + 30, r.w, 21}, first(t.Artist, t.Detail), 13, sub, false, align)
}
