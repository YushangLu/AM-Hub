package main

import (
	"fmt"
	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"github.com/YushangLu/AM-Hub/internal/model"
	"strings"
)

func (u *UI) browseCategories() {
	if u.screen.Key != "categories" {
		u.navigate("categories", "")
	}
	u.search.SetText("")
	u.focus = "search"
	u.wake()
}

func (u *UI) typeGrid(v R, x, w int) {
	p := u.screen.Data
	gap := min(24, max(14, w/62))
	cols := min(7, max(3, (w+gap)/222))
	cw := (w+gap)/cols - gap
	ch := cw * 54 / 100
	top := min(100, max(76, v.h/8))
	colors := []C{rgb(0xba4246), rgb(0x6a4ca4), rgb(0xc2572a), rgb(0x136559), rgb(0x9d416c), rgb(0x30568d), rgb(0x67692a), rgb(0x913e31)}
	u.scroll("main", v, &u.screen.Offset, top+(ch+gap)*((len(p.Categories)+cols-1)/cols)+20, func(start int) {
		if start+top > v.y {
			u.typeset(R{x, start + 3, w, top - 6}, "浏览分类", min(36, top/2-4), fg, true, 1, displayText)
			u.text(R{x + w - 162, start + 7, 162, top - 8}, fmt.Sprintf("%s   /   %d 个分类", strings.ToUpper(p.Region), len(p.Categories)), 14, sub, true, 2)
		}
		for j, t := range p.Categories {
			r := R{x + (j%cols)*(cw+gap), start + top + (j/cols)*(ch+gap), cw, ch}
			if r.y >= v.y+v.h {
				break
			}
			if r.y+r.h < v.y {
				continue
			}
			u.categoryTile(r, t, colors[j%len(colors)])
		}
	})
}

func (u *UI) categoryTile(r R, t Card, tint C) {
	h := u.hot("category:"+t.ID, r, t.Title)
	if h.clicked {
		u.intent = func() { u.openCard(t) }
	}
	hover := u.hover(h)
	defer u.floatBy(0, -hover*3)()
	defer u.zoomAt(r, 1-.035*u.press(h))()
	a := u.imgs.get(t.Cover)
	f := 0.
	if a != nil && a.pic.Size().X > 0 {
		f = u.anim(a.arrived, 280)
		tint = mix(tint, a.tone, .52*f)
	}
	defer u.round(r, 13).Push(u.g.Ops).Pop()
	u.gradient(r, 0, mix(tint, fg, .22), tint, false)
	size := r.h * 9 / 10
	art := R{r.x + r.w - size*4/5, r.y + r.h - size*4/5, size, size}
	pivot := f32.Pt(float32(u.p(art.x+size/2)), float32(u.p(art.y+size/2)))
	rotate := op.Affine(f32.Affine2D{}.Rotate(pivot, float32(.25-.18*hover))).Push(u.g.Ops)
	off := u.floatBy(-hover*8, -hover*6)
	if f > 0 {
		u.box(art.move(-3, 4).shrink(-4), 10, alpha(fg, 42))
		u.box(art.shrink(-1), 9, alpha(ink, 74))
		u.image(art, 8, a.pic)
	} else {
		// Draw a coloured 7-inch single when a regional category has no
		// usable jacket. The label doubles as the tile's colour key.
		label := mix(tint, ink, .32)
		u.box(art.move(-6, 4), size, alpha(fg, 55))
		u.box(art.shrink(-1), size, alpha(ink, 112))
		if u.imgs.disc.Size().X > 0 {
			u.image(art, size/2, u.imgs.disc)
		} else {
			u.box(art, size, fg)
		}
		u.box(art.shrink(size*29/100), size, label)
		u.box(art.shrink(size*32/100), size, mix(fg, tint, .78))
		u.box(art.shrink(size*34/100), size, label)
		u.box(art.shrink(size*46/100), size, fg)
		u.box(art.shrink(size*48/100), size, ink)
	}
	off()
	rotate.Pop()
	u.gradient(r, 0, alpha(mix(tint, fg, .67), 130), alpha(tint, 0), false)
	pad := max(13, r.w/13)
	tw := r.w * 57 / 100
	fs := min(29, max(18, r.w/10))
	units := 0.
	for _, ch := range t.Title {
		if ch >= 'A' && ch <= 'Z' {
			units += .72
		} else if ch < 128 {
			units += .59
		} else {
			units += 1
		}
	}
	if float64(fs)*units > float64(tw) {
		fs = max(14, min(fs, int(float64(tw)/units)))
		if fs < 16 && units > 9 {
			fs = min(19, r.w/12)
		}
	}
	if units > 14 {
		fs = max(13, r.w/15)
		tw = r.w * 60 / 100
	}
	u.label(R{r.x + pad, r.y + pad/2, tw, r.h - pad}, t.Title, fs, ink, true, 3)
	if t.Kind == "external" {
		u.icon(R{r.x + pad, r.y + r.h - 24, 15, 15}, "open", 14, alpha(ink, 172))
	}
}

func (u *UI) visitRail(j int) {
	d := u.screen.Data
	if j < 0 || j >= len(d.Shelves) {
		return
	}
	s := d.Shelves[j]
	u.navigate("shelf", s.ID)
	u.screen.ShelfTitle = s.Title
	u.screen.Data = Page{Kind: "shelf", Region: d.Region, Title: s.Title, Songs: s.Songs, Collection: s.Cards}
	if len(s.Songs) == 0 {
		u.screen.Tab = "collection"
	}
}

func (u *UI) railTitle(r R, j int, title string) {
	u.sectionLink(r, fmt.Sprintf("railTitle%d", j), title, func() { u.visitRail(j) })
}
func (u *UI) sectionLink(r R, key, name string, goTo func()) {
	size := min(23, max(19, u.W/54))
	name = tr(name)
	width := min(r.w-26, u.labelWidth(name, size, displayText)+5)
	h := u.hot(key, R{r.x, r.y, width + 26, r.h}, "查看全部")
	f := u.hover(h)
	u.typeset(R{r.x, r.y, width, r.h}, name, size, mix(fg, accent, f), true, 1, displayText)
	u.icon(R{r.x + width + int(f*4), r.y, 22, r.h}, "right", 21, mix(sub, accent, f))
	if h.clicked {
		u.intent = goTo
	}
}

func railLayout(w int) (cols, gap, cw int) {
	cols = min(9, max(4, (w+54)/200))
	gap = min(24, max(16, w/53))
	cw = (w - (cols-1)*gap) / cols
	return
}

func (u *UI) magazine(v R, x, w int) {
	p := u.screen.Data
	cols, gap, cw := railLayout(w)
	head := min(30, max(19, w/44))
	if p.Kind == "category" {
		head = 80
	}
	featured, firstSong := -1, -1
	for j, s := range p.Shelves {
		if j == 0 && s.Title == "编辑精选" && len(s.Cards) > 0 {
			featured = j
		}
		if firstSong < 0 && len(s.Songs) > 0 {
			firstSong = j
		}
	}
	heroH := 0
	if featured >= 0 {
		heroH = min(398, max(237, w*275/1000))
	}
	heights := func(j int, s model.Shelf) int {
		if j == featured {
			return 0
		}
		h := 0
		if len(s.Cards) > 0 {
			h = cw + 126
		}
		if len(s.Songs) > 0 && !(j == firstSong && featured >= 0) {
			h += 64 + min(3, len(s.Songs))*67
		}
		return h
	}
	total := head + heroH + 35
	for j, s := range p.Shelves {
		total += heights(j, s)
	}
	recent := min(6, len(u.db.Recent))
	if recent > 0 && p.Kind != "category" {
		total += 64 + recent*u.songHeight()
	}
	u.scroll("main", v, &u.screen.Offset, total, func(start int) {
		y := start + head
		if p.Kind == "category" && y > v.y {
			u.rawTypeset(R{x, start + 3, w - 155, head - 6}, p.Title, 32, fg, true, 1, displayText)
			u.pill("categoryIndex", R{x + w - 122, start + 23, 122, 35}, "search", "全部分类", false, u.browseCategories)
		}
		if featured >= 0 {
			if y+heroH > v.y {
				list := p.Shelves[featured].Cards
				u.hero = max(0, min(u.hero, len(list)-1))
				width := w * 57 / 100
				if firstSong < 0 {
					width = w
				}
				u.poster(R{x, y, width, heroH}, list)
				if firstSong >= 0 {
					pad := min(44, w/29)
					u.ranking(R{x + width + pad, y, w - width - pad, heroH}, p.Shelves[firstSong].Songs)
				}
			}
			y += heroH
		}
		for j, s := range p.Shelves {
			if y > v.y+v.h {
				break
			}
			height := heights(j, s)
			if height == 0 {
				continue
			}
			if y+height <= v.y {
				y += height
				continue
			}
			if len(s.Cards) > 0 {
				u.railTitle(R{x, y + 14, w - 87, 43}, j, s.Title)
				u.shelf(j+2, fmt.Sprintf("rail%d", j), R{x, y + 68, w, cw}, cols, gap, s.Cards)
				y += cw + 126
			}
			if len(s.Songs) > 0 && !(j == firstSong && featured >= 0) {
				u.railTitle(R{x, y + 14, w - 87, 43}, j, s.Title)
				u.songShelf(R{x, y + 62, w, 201}, s.Songs, j, false)
				y += 64 + min(3, len(s.Songs))*67
			}
		}
		if p.Kind != "category" && recent > 0 && y < v.y+v.h {
			u.homeTitle(R{x, y + 15, w, 44}, "最近播放", "history")
			u.rows(x, y+64, w, v, u.db.Recent[:recent])
		}
	})
}

func (u *UI) songShelf(r R, ts []T, group int, ranked bool) {
	cols := max(2, min(4, r.w/340))
	gap := min(40, r.w/28)
	cw := (r.w+gap)/cols - gap
	for j, t := range ts[:min(len(ts), cols*3)] {
		row := R{r.x + j/3*(cw+gap), r.y + j%3*67, cw, 67}
		h := u.hot(fmt.Sprintf("editorSong%d:%d", group, j), row, "")
		hover := u.hover(h)
		if hover > 0 {
			u.box(row.shrink(1), 8, mix(bg, base, hover))
		}
		if h.clicked {
			u.intent = func() {
				if u.started && ident(u.now()) == ident(t) {
					u.toggle()
				} else {
					u.play(ts, j)
				}
			}
		}
		if h.secondary {
			u.intent = func() { u.trackMenu(t) }
		}
		x := row.x
		if ranked {
			c := dim
			if j < 3 {
				c = accent
			}
			u.typeset(R{x, row.y, 32, row.h}, fmt.Sprintf("%02d", j+1), 21, c, false, 1, figureText)
			x += 37
		}
		a := R{x, row.y + 8, 51, 51}
		u.cover(a, 6, t.Cover)
		if h.over || u.started && ident(u.now()) == ident(t) {
			u.box(a, 6, alpha(fg, 108))
			u.icon(a, u.rowIcon(t), 23, ink)
		}
		x += 63
		tw := row.x + row.w - x - 6
		u.mediaText(R{x, row.y + 9, tw, 25}, t.Title, 15, fg, true)
		u.mediaText(R{x, row.y + 34, tw, 22}, t.Artist, 13, sub, false)
		if j%3 != 2 {
			u.line(x, row.y+66, row.x+row.w, row.y+66, hair)
		}
	}
}

func (u *UI) selectChart(tab string) {
	u.screen.Tab = tab
	u.screen.Offset = 0
	u.selecting = false
	u.sorting = false
	u.selected = map[string]bool{}
}

func (u *UI) chartGenres() {
	u.choices = nil
	for _, g := range [][2]string{{"", "全部类型"}, {"14", "流行乐"}, {"18", "嘻哈 / 说唱"}, {"51", "K-Pop"}, {"21", "摇滚"}, {"7", "电子音乐"}, {"17", "舞曲"}, {"15", "R&B / 灵魂乐"}, {"20", "另类音乐"}, {"11", "爵士乐"}, {"5", "古典"}, {"16", "原声音乐"}, {"6", "乡村"}, {"12", "拉丁音乐"}, {"1153", "金属"}, {"10", "唱作歌手"}, {"2", "蓝调"}, {"24", "雷鬼"}, {"19", "世界音乐"}, {"4", "儿童音乐"}, {"8", "节庆"}, {"22", "基督教与福音"}} {
		icon := "circle"
		if u.screen.Query == g[0] {
			icon = "checked"
		}
		u.choices = append(u.choices, action{icon, g[1], "", func() {
			u.closePop()
			if g[0] != u.screen.Query {
				u.navigate("charts", g[0])
				if g[0] != "" {
					u.screen.GenreName = g[1]
				}
			}
		}})
	}
	u.optionTitle = "排行榜类型"
	u.pop("options")
}

func (u *UI) chartOverview(v R, x, w int) {
	s := &u.screen
	p := s.Data
	groups := resultGroups(p, len(p.Songs))
	cols, gap, cw := railLayout(w)
	head := 78
	if v.h < 480 {
		head = 66
	}
	u.typeset(R{x, v.y + 3, 150, head - 4}, "排行榜", 32, fg, true, 1, displayText)
	u.text(R{x + 112, v.y + 6, 60, head - 5}, strings.ToUpper(p.Region), 14, accent, true)
	u.pill("chartGenre", R{x + w - 166, v.y + (head-36)/2, 166, 36}, "options", first(s.GenreName, "全部类型"), false, u.chartGenres)
	nav := R{x, v.y + head, w, 39}
	u.resultsTabs(nav, groups)
	top := nav.y + nav.h
	body := R{0, top, v.w, v.y + v.h - top}
	total := 30
	for _, g := range groups {
		if g.key == "songs" {
			total += 273
		} else {
			total += cw + 126
		}
	}
	u.scroll("main", body, &s.Offset, total, func(y int) {
		defer clip.Rect(u.px(body)).Push(u.g.Ops).Pop()
		for j, g := range groups {
			if y >= v.y+v.h {
				break
			}
			h := cw + 126
			if g.key == "songs" {
				h = 273
			}
			if y+h > top {
				name := map[string]string{"songs": "热门歌曲", "cities": "城市排行榜", "daily": "每日 Top 100", "albums": "热门专辑", "playlists": "热门歌单", "music-videos": "热门音乐视频"}[g.key]
				if g.key == "daily" && p.Region == "cn" {
					name = "每周热门 100 首"
				}
				u.sectionLink(R{x, y + 12, w - 108, 43}, "chartLink"+g.key, name, func() { u.selectChart(g.key) })
				if g.key == "songs" {
					u.button("shuffleRank", R{x + w - 84, y + 16, 36, 36}, "shuffle", "随机播放", 21, sub, func() { u.startList(p.Songs, 0, true) })
					u.button("playRank", R{x + w - 38, y + 16, 36, 36}, "play", "播放全部", 25, accent, func() { u.play(p.Songs, 0) })
					u.songShelf(R{x, y + 59, w, 201}, p.Songs, j, true)
				} else {
					u.shelf(100+j, g.key, R{x, y + 64, w, cw}, cols, gap, g.cards)
				}
			}
			y += h
		}
	})
}
