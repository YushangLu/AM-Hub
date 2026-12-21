package desktop

import (
	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"math"
	"time"
)

type pageStamp struct {
	key, query, tab, kind string
	loading, failed       bool
}
type transitions struct {
	previous                  pageStamp
	at                        time.Time
	dx                        float32
	preview                   Card
	began                     time.Time
	indicatorAt               time.Time
	tabFrom, tabTo, indicator R
	carousel                  spring
	grabbed                   bool
	pickup                    float64
	jumpFrom                  int
}

func pageRank(k string) int {
	switch k {
	case "discover":
		return 0
	case "charts":
		return 1
	case "jobs":
		return 3
	case "search":
		return 4
	}
	return 2
}

// The header, player and their hit regions stay put. Only the incoming page
// travels, and the visible content and pointer coordinates share a transform.
func (u *UI) pageMotion(v R) func() {
	s := u.screen
	m := &u.visual
	key := pageStamp{s.Key, s.Query, s.Tab, s.Data.Kind, s.Loading && s.Data.Kind == "", s.Error != ""}
	if key != m.previous {
		prev := m.previous
		m.previous = key
		m.at = u.g.Now
		m.dx = 0
		if key.loading {
			m.began = u.g.Now
		}
		if prev.key != key.key && !key.loading && !prev.loading {
			m.dx = 14
			if pageRank(prev.key) > pageRank(key.key) {
				m.dx = -14
			}
		}
		if prev.key == "" || key.loading {
			m.at = time.Time{}
		}
		if key.key != prev.key || key.query != prev.query {
			m.tabTo = R{}
			u.deck.rails = nil
			u.deck.shelves = [2]shelfState{}
			u.hero = 0
			m.carousel = spring{}
			m.jumpFrom = -1
		}
		if prev.tab != key.tab || prev.key != key.key {
			if h := u.hits["scrollmain"]; h != nil {
				h.wheel = time.Time{}
			}
		}
	}
	f := u.anim(m.at, 195)
	if f >= 1 {
		return func() {}
	}
	cut := clip.Rect(u.px(v)).Push(u.g.Ops)
	motion := op.Affine(f32.Affine2D{}.Offset(f32.Pt(m.dx*u.scale*float32(1-f), 0))).Push(u.g.Ops)
	return func() {
		motion.Pop()
		u.box(v, 0, alpha(bg, byte(152*(1-f))))
		cut.Pop()
	}
}

func (u *UI) underline(r R) {
	m := &u.visual
	if m.tabTo != r {
		m.tabFrom = m.indicator
		m.indicatorAt = u.g.Now
		if m.tabTo.w == 0 || m.tabTo.y != r.y {
			m.indicatorAt = time.Time{}
		}
		m.tabTo = r
	}
	f := u.anim(m.indicatorAt, 188)
	r.x += int(float64(m.tabFrom.x-r.x) * (1 - f))
	r.w += int(float64(m.tabFrom.w-r.w) * (1 - f))
	m.indicator = r
	u.box(r, 2, accent)
}

func (u *UI) openCard(t Card) {
	switch t.Kind {
	case "music-video":
		u.video(t)
		return
	case "category":
		u.navigate("category", t.ID)
		return
	case "charts":
		u.navigate("charts", "")
		return
	case "videoCharts":
		u.navigate("charts", "")
		u.screen.Tab = "music-videos"
		return
	case "genre":
		u.navigate("charts", t.ID)
		u.screen.GenreName = t.Title
		return
	case "external":
		if err := openExternal(t.URL); err != nil {
			u.fail(err)
		}
		return
	}
	u.visual.preview = t
	u.navigate("search", t.URL)
	if t.PlaylistArt == nil {
		u.screen.CardCover = t.Cover
	}
}

func (u *UI) placeholder(v R, x, w int) {
	defer clip.Rect(u.px(v)).Push(u.g.Ops).Pop()
	phase := u.g.Now.Sub(u.visual.began).Seconds()
	if u.db.ReduceMotion {
		phase = 4
	}
	if phase < 2.2 {
		u.nextFrame()
	}
	// A restrained wave passes across the actual slots, twice at most.
	block := func(r R, rad int) {
		shade := .0
		if phase < 2.2 {
			d := float64(r.x+r.w/2-x)/float64(w) - math.Mod(phase, 1.1)*1.6 + .34
			shade = .48 * math.Exp(-d*d*17)
		}
		u.box(r, rad, mix(rgb(0xeceae5), side, shade))
	}
	s := u.screen
	y := v.y
	if s.Key == "discover" {
		height := min(398, max(237, w*275/1000))
		top := y + min(30, max(19, w/44))
		width := w * 57 / 100
		r := R{x, top, width, height}
		u.gradient(r, 17, rgb(0x263831), rgb(0x354d44), false)
		n := min(height*70/100, width*34/100)
		cover := R{r.x + width*52/100, r.y + (height-n)/2 - 5, n, n}
		center := f32.Pt(float32(u.p(cover.x+n/2)), float32(u.p(cover.y+n/2)))
		move := op.Affine(f32.Affine2D{}.Rotate(center, -.078)).Push(u.g.Ops)
		u.box(cover.shrink(n/45).move(n*36/100, 0), n/2, alpha(fg, 176))
		u.box(cover, 5, alpha(ink, 46))
		move.Pop()
		for i, w := range []int{width / 8, width / 3, width / 6} {
			u.box(R{r.x + width*6/100, r.y + height*(17+18*i)/100, w, []int{9, 29, 12}[i]}, 5, alpha(ink, byte(56+math.Sin(phase*4)*16)))
		}
		tx := x + width + min(44, w/29)
		block(R{tx, top + 5, 103, 19}, 7)
		n, header := 5, 44
		if height < 295 {
			n, header = 4, 35
		}
		row := (height - header) / n
		for j := range n {
			yy := top + header + j*row
			sz := min(52, row-9)
			block(R{tx + 34, yy + (row-sz)/2, sz, sz}, 6)
			block(R{tx + 48 + sz, yy + row/2 - 14, min(w/5-j*13, x+w-tx-sz-63), 12}, 5)
			block(R{tx + 48 + sz, yy + row/2 + 7, 76, 8}, 4)
		}
		y = top + height
		block(R{x, y + 29, 95, 19}, 7)
		cols := min(8, max(4, (w+54)/200))
		gap := min(24, max(16, w/53))
		cw := (w - (cols-1)*gap) / cols
		for j := range cols {
			xx := x + j*(cw+gap)
			block(R{xx, y + 68, cw, cw}, 9)
			block(R{xx, y + cw + 80, cw * 4 / 5, 13}, 4)
			block(R{xx, y + cw + 103, cw / 2, 9}, 4)
		}
		return
	}
	t := u.visual.preview
	if t.URL != "" && s.Key == "search" && s.Query == t.URL {
		height := min(224, max(156, v.h/3))
		pad := height / 10
		side := height - 2*pad - 10
		cover := R{x + pad, y + pad + 4, side, side}
		radius := 10
		if t.Kind == "artist" {
			radius = side / 2
		}
		u.box(R{x, y + 6, w, height - 14}, 16, base)
		u.paintCover(cover, radius, u.playlistCover(t.Cover, t.PlaylistArt))
		left := cover.x + side + pad + 6
		u.mediaText(R{left, cover.y + 18, x + w - left - 30, 44}, t.Title, min(36, max(23, side/5)), fg, true)
		u.mediaText(R{left, cover.y + 62, x + w - left - 30, 20}, t.Artist, 14, sub, false)
		y += height + 38
	} else {
		label := title(s.Key)
		if s.Key == "search" && len([]rune(s.Query)) <= 48 {
			label = s.Query
		}
		u.text(R{x, y + 14, w - 10, 45}, label, 26, fg, true)
		y += 78
		for j := range 4 {
			block(R{x + 106*j, y, 70, 15}, 5)
		}
		y += 53
	}
	for j := 0; y < v.y+v.h; j++ {
		block(R{x, y, 44, 44}, 6)
		block(R{x + 60, y + 7, w / (4 + j%3), 13}, 5)
		block(R{x + 60, y + 29, 95, 9}, 4)
		block(R{x + w*53/100, y + 16, w / 7, 11}, 5)
		block(R{x + w - 64, y + 16, 48, 11}, 5)
		y += u.songHeight()
	}
}
