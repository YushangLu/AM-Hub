package desktop

import (
	"fmt"
	"github.com/YushangLu/AM-Hub/internal/locale"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op/clip"
)

func (u *UI) visibleSongs(filter string) []T {
	ts := u.songs()
	order := u.screen.orders["songs"]
	term := strings.ToLower(strings.TrimSpace(filter))
	if len(ts) == 0 || term == "" && order == (listOrder{}) {
		return ts
	}
	if u.shownSource == &ts[0] && len(ts) == u.shownCount && u.shownTerm == term && u.shownOrder == order {
		return u.shown
	}
	u.shownSource = &ts[0]
	u.shownCount = len(ts)
	u.shownTerm = term
	u.shownOrder = order
	u.shown = nil
	for _, t := range ts {
		if term == "" || strings.Contains(strings.ToLower(t.Title+" "+t.Album+" "+t.Artist), term) {
			u.shown = append(u.shown, t)
		}
	}
	applyOrder(u.shown, order, songKey)
	return u.shown
}

type resultGroup struct {
	key, title string
	count      int
	cards      []Card
}

func resultGroups(p Page, n int) []resultGroup {
	daily := "每日百强"
	if p.Region == "cn" {
		daily = "每周百强"
	}
	all := []resultGroup{

		{"collection", "精选", len(p.Collection), p.Collection},
		{"songs", "歌曲", n, nil}, {"cities", "城市榜", len(p.Cities), p.Cities}, {"daily", daily, len(p.Daily), p.Daily}, {"albums", "专辑", len(p.Albums), p.Albums},
		{"artists", "艺人", len(p.Artists), p.Artists}, {"playlists", "播放列表", len(p.Playlists), p.Playlists},
		{"music-videos", "音乐视频", len(p.Videos), p.Videos},
	}
	present := all[:0]
	for _, g := range all {
		if g.count > 0 {
			present = append(present, g)
		}
	}
	return present
}

func (u *UI) library(v R, x, w, dy int) {
	s := &u.screen
	p := s.Data
	filterable := s.Key == "local" || s.Key == "favs" || s.Key == "history"
	term := ""
	if filterable {
		term = u.filter.Text()
	}
	tracks := u.visibleSongs(term)
	groups := resultGroups(p, len(tracks))
	var cards []Card
	for _, g := range groups {
		if s.Tab == g.key {
			cards = u.orderedCards(g.cards)
		}
	}
	detail := p.Kind == "album" || p.Kind == "song" || p.Kind == "playlist" || p.Kind == "artist"
	list := s.Tab == "songs"
	compact := v.h < 495
	heading, tabs, capH := 84, 0, 0
	if compact {
		heading = 64
	}
	if detail {
		heading = min(224, max(156, v.h/3))
	}
	if len(groups) > 1 {
		tabs = 46
		if compact {
			tabs = 39
		}
	}
	if list && len(tracks) > 0 || len(cards) > 1 {
		capH = 44
		if compact {
			capH = 38
		}
	}
	gap := max(16, min(26, w/54))
	want := 190
	if s.Tab == "music-videos" {
		want = 272
	}
	cols := max(2, (w+gap+want/3)/(want+gap))
	cw := (w+gap)/cols - gap
	ch := cw
	if s.Tab == "music-videos" || s.Tab == "collection" && len(cards) > 0 && cards[0].Kind == "music-video" {
		ch = cw * 9 / 16
	}
	pitch := ch + 74
	rowH := u.songHeight()
	total := len(tracks) * rowH
	if !list {
		total = ((len(cards) + cols - 1) / cols) * pitch
		if total > 0 {
			total += 16
		}
	}
	more := s.Tab
	switch s.Key {
	case "cloud:recent", "cloud:forYou", "cloud:added":
		more = strings.TrimPrefix(s.Key, "cloud:")
	}
	extra := 0
	if p.Next[more] > 0 {
		extra = 62
	}
	// Albums and artists scroll their artwork away first. The tabs and column
	// tools never leave the viewport, even when selecting across many screens.
	u.scroll("main", v, &s.Offset, heading+tabs+capH+total+extra+18, func(start int) {
		top := v.y
		if detail {
			if start+heading > top {
				p.Songs = tracks
				u.detailHeader(R{x, start, w, heading}, p)
			}
			top = max(top, start+heading)
		} else {
			u.resultsHeader(R{x, top, w, heading}, tracks, filterable)
			top += heading
		}
		if tabs > 0 {
			u.resultsTabs(R{x, top, w, tabs}, groups)
			top += tabs
		}
		if capH > 0 {
			if !list {
				u.cardOrderBar(R{x, top, w, capH})
			} else if u.selecting {
				u.selectBar(x, top+(capH-34)/2, w, tracks)
			} else {
				u.tableHead(R{x, top, w, capH})
			}
			u.line(x, top+capH-1, x+w, top+capH-1, hair)
			top += capH
		}
		viewport := R{v.x, top, v.w, v.y + v.h - top}
		if viewport.h <= 0 {
			return
		}
		defer clip.Rect(u.px(viewport)).Push(u.g.Ops).Pop()
		y := start + heading + tabs + capH
		if total == 0 {
			u.emptyResults(R{x, top, w, viewport.h - extra}, term)
		} else if list {
			u.rows(x, y, w, viewport, tracks)
		} else {
			firstRow := max(0, (top-y-16)/pitch)
			for i := firstRow * cols; i < len(cards); i++ {
				ty := y + 16 + i/cols*pitch
				if ty > v.y+v.h {
					break
				}
				u.card(R{x + i%cols*(cw+gap), ty, cw, ch}, cards[i], i)
			}
		}
		if extra > 0 {
			pos := y + total + 8
			if total == 0 {
				pos = top + viewport.h - extra
			}
			label := "加载更多"
			if s.Loading {
				label = "正在载入…"
			}
			u.pill("nextpage", R{x + w/2 - 68, pos, 136, 38}, "down", label, false, func() {
				if !s.Loading {
					u.load(more)
				}
			})
		}
	})
}

func (u *UI) resultsHeader(r R, tracks []T, filterable bool) {
	s := &u.screen
	heading := tr(title(s.Key))
	if s.Key == "shelf" {
		heading = tr(s.Data.Title)
	}
	if s.Key == "search" {
		heading = s.Query
	}
	size := 30
	if r.h < 74 {
		size = 25
	}
	x, edge, cy := r.x, r.x+r.w, r.y+r.h/2+3
	if s.Key == "local" && len(u.songs()) > 0 {
		edge -= 116
		u.pill("import", R{edge, cy - 18, 116, 36}, "plus", "导入音乐", false, func() { u.pop("import") })
		edge -= 10
	}
	if s.Key == "cloud:playlists" {
		edge -= 116
		u.pill("newlist", R{edge, cy - 18, 116, 36}, "plus", "新建歌单", true, func() { u.create(nil) })
	}
	if s.Tab == "songs" && len(tracks) > 0 {
		edge -= 116
		u.pill("all", R{edge, cy - 18, 116, 36}, "play", "播放全部", true, func() { u.play(tracks, 0) })
		if len(tracks) > 1 {
			width := 112
			if filterable && edge-x < 570 {
				width = 38
			}
			edge -= width + 9
			u.shuffleList(R{edge, cy - 18, width, 36}, tracks)
		}
	}
	reserve := 465
	if s.Key == "charts" && s.GenreName != "" {
		reserve = max(reserve, u.labelWidth(tr("排行榜"), size, displayText)+u.labelWidth(tr(s.GenreName), 14, bodyText)+330)
	}
	if s.Tab == "songs" && len(tracks) > 0 && (!filterable || r.w > 940) && edge-x > reserve {
		edge -= 154
		u.qualityControl("quality", R{edge, cy - 18, 143, 36})
	}
	if filterable && len(u.songs()) > 0 {
		width := min(282, edge-x-210)
		if u.filter.Text() != "" {
			edge -= 36
			u.button("clearfilter", R{edge, cy - 17, 34, 34}, "close", "清空筛选", 17, sub, func() { u.filter.SetText(""); u.focus = "filter"; s.Offset = 0 })
		}
		edge -= width + 12
		u.editor("filter", R{edge, cy - 18, width, 36}, &u.filter, "筛选歌曲、艺人或专辑", func() { u.g.Execute(key.FocusCmd{}) })
	}
	if s.Key == "search" && strings.Contains(s.Data.Subtitle, "未加载") {
		edge -= 136
		u.pill("retry", R{edge, cy - 18, 126, 36}, "reload", "补载分类", false, func() { u.navigate("refresh", "") })
	}
	if s.Key == "charts" && s.Data.Region != "" {
		if s.Data.Kind == "charts" || s.Query != "" {
			width := max(86, u.labelWidth(tr("总览"), 13, bodyText)+44)
			edge -= width + 8
			u.pill("chartHome", R{edge, cy - 17, width, 34}, "left", "总览", false, func() { u.selectChart("overview") })
		}
		u.chartHeading(R{x, cy - 25, edge - x - 12, 50}, size, s.Data.Region, s.GenreName)
		return
	}
	u.mediaText(R{x, cy - 25, edge - x - 12, 50}, heading, size, fg, true)
}

func (u *UI) chartHeading(r R, size int, region, genre string) {
	tw := u.labelWidth(tr("排行榜"), size, displayText)
	region = strings.ToUpper(region)
	rw := u.labelWidth(region, 14, bodyText)
	u.typeset(R{r.x, r.y, tw, r.h}, "排行榜", size, fg, true, 1, displayText)
	left := r.x + tw + 14
	u.text(R{left, r.y + 2, rw, r.h}, region, 14, accent, true)
	left += rw + 14
	u.text(R{left, r.y + 2, r.x + r.w - left, r.h}, genre, 14, sub, true)
}

func (u *UI) resultsTabs(r R, groups []resultGroup) {
	x := r.x
	u.line(x, r.y+r.h-1, x+r.w, r.y+r.h-1, hair)
	for _, g := range groups {
		tw := u.labelWidth(tr(g.title), 15, bodyText) + 2
		count := strconv.Itoa(g.count)
		if u.screen.Data.Next[g.key] > 0 {
			count += "+"
		}
		width := tw + 9 + 8*len(count)
		hit := u.hot("tab"+g.key, R{x - 8, r.y, width + 18, r.h}, "")
		active := u.screen.Tab == g.key
		c := sub
		if active {
			c = accent
			u.underline(R{x, r.y + r.h - 3, width, 3})
		} else if hit.over {
			c = fg
		}
		u.text(R{x, r.y - 3, tw + 4, r.h}, g.title, 15, c, active)
		u.text(R{x + tw + 7, r.y - 3, width - tw, r.h}, count, 12, c, false)
		if hit.clicked && !active {
			u.intent = func() {
				u.screen.Tab = g.key
				u.screen.Offset = 0
				u.selecting = false
				u.selected = map[string]bool{}

			}
		}
		x += width + min(38, r.w/(4*max(6, len(groups))))
	}
}

func (u *UI) qualityControl(id string, r R) {
	h := u.hot(id, r, "下载音质")
	if f := u.hover(h); f > 0 {
		u.box(r, 9, alpha(fg, byte(f*14)))
	}
	u.icon(R{r.x + 3, r.y, 24, 36}, "audio", 18, accent)
	u.text(R{r.x + 28, r.y, 92, 36}, qualityTitle(u.db.Preferences), 12, fg, true, 1)
	u.icon(R{r.x + 119, r.y, 20, 36}, "down", 16, sub)
	if h.clicked {
		u.intent = func() { u.pop("quality") }
	}
}
func (u *UI) detailHeader(r R, p Page) {
	pad := r.h / 10
	cover := R{r.x + pad, r.y + pad + 4, r.h - 2*pad - 10, r.h - 2*pad - 10}
	rad := 10
	if p.Kind == "artist" {
		rad = cover.w / 2
	}
	tint := accent
	picture := u.detailCover(p)
	if picture != nil && picture.tone.A > 0 {
		tint = picture.tone
	}
	u.gradient(R{r.x, r.y + 6, r.w, r.h - 14}, 16, mix(bg, tint, .22), mix(bg, tint, .058), false)
	for d := 2; d <= 8; d += 2 {
		u.box(cover.move(0, 4).shrink(-d/2), rad+d/2, alpha(fg, 8))
	}
	u.paintCover(cover, rad, picture)
	left := cover.x + cover.w + pad + 6
	avail := r.x + r.w - pad - left
	top := cover.y
	kind := map[string]string{"album": "专辑", "artist": "艺人", "song": "单曲", "playlist": "播放列表"}[p.Kind]
	label := kind
	if locale.English() {
		label = map[string]string{"album": "Album", "artist": "Artist", "song": "Single", "playlist": "Playlist"}[p.Kind]
	}
	if len(p.Songs) > 0 {
		label += fmt.Sprintf("   ·   %d 首", len(p.Songs))
		seconds := 0.
		for _, t := range p.Songs {
			seconds += t.Seconds
		}
		if seconds > 0 {
			label += fmt.Sprintf("   ·   %d 分钟", int(math.Ceil(seconds/60)))
		}
	}
	if p.Region != "" {
		label += "   ·   " + strings.ToUpper(p.Region)
	}
	u.text(R{left, top, avail, 18}, label, 12, sub, true)
	titleSize := min(36, max(23, cover.h/5))
	u.mediaText(R{left, top + 18, avail, titleSize + 11}, p.Title, titleSize, fg, true)
	if p.Subtitle != kind {
		u.mediaText(R{left, top + titleSize + 30, avail, 21}, detailSubtitle(p.Subtitle), 14, sub, false)
	}
	y := top + cover.h - 36
	pos := left
	if len(p.Songs) > 0 {
		u.pill("all", R{pos, y, 112, 36}, "play", "播放全部", true, func() { u.play(p.Songs, 0) })
		pos += 121
		if len(p.Songs) > 1 {
			width := 112
			if avail < 404 || p.FullURL != "" && avail < 516 {
				width = 38
			}
			u.shuffleList(R{pos, y, width, 36}, p.Songs)
			pos += width + 9
		}
		text := "全部下载"
		switch p.Kind {
		case "album":
			text = "下载专辑"
		case "playlist":
			text = "下载歌单"
		case "song":
			text = "下载单曲"
		}
		u.pill("whole", R{pos, y, 112, 36}, "download", text, false, func() { u.requestDownload(p.Songs, p.Title, "") })
		pos += 121
	}
	if p.FullURL != "" {
		label := "完整专辑"
		if p.Kind == "playlist" {
			label = "公开歌单"
		}
		u.pill("full", R{pos, y, 110, 36}, "disc", label, false, func() { u.navigate("search", p.FullURL) })
		pos += 118
	}
	u.button("pageMenu", R{pos, y, 36, 36}, "more", "更多操作", 23, fg, func() { u.pop("detail") })
	u.panel.hasQuality = len(p.Songs) > 0 && left+avail-pos > 196
	if u.panel.hasQuality {
		u.qualityControl("albumQuality", R{left + avail - 143, y, 143, 36})
	}
}

// Only localize the status appended by the catalog, never a curator's
// or artist's own name.
func detailSubtitle(s string) string {
	const partial = "部分分类未加载，请稍后重试"
	if strings.HasSuffix(s, partial) {
		return strings.TrimSuffix(s, partial) + tr(partial)
	}
	if i := strings.LastIndex(s, "收录 "); i >= 0 && strings.HasSuffix(s, " 首") {
		return s[:i] + tr(s[i:])
	}
	return s
}

func (u *UI) emptyResults(r R, term string) {
	ico, msg, button := "music", "这里还没有内容", ""
	var fn func()
	if strings.TrimSpace(term) != "" {
		ico, msg, button = "search", "没有匹配的歌曲", "清空筛选"
		fn = func() { u.filter.SetText(""); u.focus = "filter"; u.screen.Offset = 0 }
	} else {
		switch u.screen.Key {
		case "local":
			ico, msg, button = "folder", "本地还没有音乐", "导入音乐"
			fn = func() { u.pop("import") }
		case "history", "favs":
			if u.screen.Key == "history" {
				ico, msg = "history", "还没有播放记录"
			} else {
				ico, msg = "heart", "还没有喜欢的歌曲"
			}
			button = "发现音乐"
			fn = func() { u.navigate("discover", "") }
		case "search":
			if u.screen.Data.Kind == "playlist" {
				ico, msg = "list", "歌单里还没有歌曲"
				break
			}
			ico, msg, button = "search", "没有找到相关内容", "重新搜索"
			fn = func() { u.focus = "search"; u.search.SetCaret(0, u.search.Len()) }
		}
	}
	mid := r.x + r.w/2
	y := r.y + max(0, (r.h-154)/2)
	if r.h >= 148 {
		u.box(R{mid - 31, y, 62, 62}, 31, mix(bg, accent, .085))
		u.icon(R{mid - 31, y, 62, 62}, ico, 30, accent)
		y += 68
	}
	u.text(R{r.x, y, r.w, 36}, msg, 17, sub, true, 1)
	if fn != nil {
		u.pill("emptyAction", R{mid - 62, y + 50, 124, 36}, "", button, true, fn)
	}
}

func (u *UI) selectMode() {
	u.selecting = !u.selecting
	u.selected = map[string]bool{}
	if u.selecting && u.screen.Tab != "songs" {
		u.screen.Tab = "songs"
		u.screen.Offset = 0
	}
}

func (u *UI) selectBar(x, y, w int, ts []T) {
	count := 0
	for _, t := range ts {
		if u.selected[selectionID(t)] {
			count++
		}
	}
	chosen := func() []T {
		selected := make([]T, 0, count)
		for _, t := range ts {
			if u.selected[selectionID(t)] {
				selected = append(selected, t)
			}
		}
		return selected
	}
	box := "box"
	if count == len(ts) {
		box = "checkedbox"
	}
	all := R{x, y, 122, 34}
	h := u.hot("chooseall", all, "全选 / 取消全选")
	u.icon(R{x + 1, y, 28, 34}, box, 21, accent)
	u.text(R{x + 35, y, 88, 34}, fmt.Sprintf("已选 %d 首", count), 13, accent, true)
	if h.clicked {
		u.intent = func() {
			u.selected = map[string]bool{}
			if count < len(ts) {
				for _, t := range ts {
					u.selected[selectionID(t)] = true
				}
			}
		}
	}
	if count > 0 {
		u.pill("selQueue", R{x + 134, y, 116, 34}, "list", "加入队列", false, func() {
			u.insertQueue(len(u.db.Queue), chosen()...)
			u.change()
			u.selectMode()
			u.notify(fmt.Sprintf("已将 %d 首歌加入队列", count))
		})
		if u.screen.Key != "local" {
			u.pill("selDL", R{x + 260, y, 116, 34}, "download", "下载所选", false, func() { u.requestDownload(chosen(), "", ""); u.selectMode() })
			u.pill("selAdd", R{x + 386, y, 116, 34}, "addlist", "加入歌单", false, func() { u.playlists(chosen()) })
			if u.screen.Data.Editable {
				if w >= 720 {
					u.pill("selRemove", R{x + 512, y, 116, 34}, "remove", "移出歌单", false, func() { u.confirmRemoval(chosen()) })
				} else {
					u.button("selRemove", R{x + 510, y, 34, 34}, "remove", "移出歌单", 19, red, func() { u.confirmRemoval(chosen()) })
				}
			}
		}
	}
	u.pill("selDone", R{x + w - 84, y, 84, 34}, "close", "完成", false, u.selectMode)
}

type songColumns struct {
	rank, thumb, title, artist, album, tag, clock, tools int
	thumbSize                                            int
}

func (u *UI) songHeight() int {
	if u.screen.Data.Kind == "album" {
		return 50
	}
	if u.H < 680 {
		return 56
	}
	return 64
}

func (u *UI) songColumns(x, w int) songColumns {
	album := u.screen.Data.Kind == "album"
	ranked := u.screen.Key == "charts" && u.screen.orders["songs"] == (listOrder{})
	c := songColumns{rank: x, thumb: x + 3, thumbSize: min(44, u.songHeight()-16)}
	if ranked || album || u.selecting {
		c.thumb = x + 42
	}
	c.title = c.thumb + c.thumbSize + 14
	if album {
		c.title = x + 50
	}
	c.tools = x + w - 104
	c.clock = c.tools - 68
	c.tag = c.clock - 76
	width := c.tag - c.title
	c.album = c.tag
	c.artist = c.title + width*63/100
	if !album && width >= 505 {
		c.artist = c.title + width*43/100
		c.album = c.title + width*71/100
	}
	return c
}

func (u *UI) tableHead(r R) {
	col := u.songColumns(r.x, r.w)
	label := func(x, width int, s string) { u.text(R{x, r.y, width, r.h}, s, 12, dim, false) }
	if col.thumb > r.x+4 {
		u.text(R{r.x, r.y, 34, r.h}, "#", 13, dim, false, 1)
	}
	label(col.title, col.artist-col.title, "歌曲")
	label(col.artist, col.album-col.artist, "艺人")
	if col.album < col.tag {
		label(col.album, col.tag-col.album, "专辑")
	}
	u.text(R{col.tag, r.y, 70, r.h}, "音质", 12, dim, false, 1)
	u.text(R{col.clock, r.y, 46, r.h}, "时长", 12, dim, false, 2)
	cy := r.y + (r.h-34)/2
	color := sub
	if u.screen.orders["songs"] != (listOrder{}) {
		color = accent
	}
	u.button("sort", R{col.tools + 34, cy, 34, 34}, "sort", "排序方式", 20, color, func() { u.pop("sort") })
	u.button("choose", R{col.tools + 70, cy, 34, 34}, "box", "批量选择", 19, sub, u.selectMode)
}

func (u *UI) rows(x, y, w int, viewport R, tracks []T) {
	c := u.songColumns(x, w)
	rowH := u.songHeight()
	album := u.screen.Data.Kind == "album"
	playing := ident(u.now())
	for i := max(0, (viewport.y-y)/rowH); i < len(tracks) && y+i*rowH < viewport.y+viewport.h; i++ {
		t := tracks[i]
		id := ident(t)
		code := fmt.Sprintf("row:%d:%s", i, id)
		yy := y + i*rowH
		cy := yy + rowH/2
		area := R{x - 8, yy + 1, w + 16, rowH - 2}
		h := u.hot(code, area, "")
		selected := u.selecting && u.selected[selectionID(t)]
		active := playing != "" && id == playing
		hover := h.over || h.held
		fade := u.hover(h)
		if fade > 0 || selected || active || h.held {
			color := mix(bg, base, fade)
			if active || selected {
				color = mix(bg, accent, .085)
			}
			if h.held {
				color = mix(color, accent, .07)
			}
			u.box(area, 9, color)
		} else {
			u.line(c.title, yy+rowH-1, x+w, yy+rowH-1, mix(hair, bg, .40))
		}
		if h.secondary && !u.selecting {
			u.intent = func() { u.rowMenu(t) }
		} else if h.clicked {
			u.intent = func() {
				if u.selecting {
					u.selected[selectionID(t)] = !selected
				} else {
					u.playOne(t)
				}
			}
		}
		lead := R{x, yy, 34, rowH}
		if u.selecting {
			if selected {
				u.icon(lead, "checked", 21, accent)
			} else {
				u.icon(lead, "circle", 21, dim)
			}
		} else if album || (u.screen.Key == "charts" && u.screen.orders["songs"] == (listOrder{})) {
			n, color, size := strconv.Itoa(i+1), dim, 14
			if album && t.Number > 0 {
				n = strconv.Itoa(t.Number)
				if t.Disc > 1 {
					n = fmt.Sprintf("%d.%d", t.Disc, t.Number)
					size = 12
				}
			} else if !album {
				size = 16
				if i < 3 {
					color = accent
				}
			}
			if hover && album {
				u.icon(lead, u.rowIcon(t), 21, accent)
			} else if active {
				if u.progress.Playing {
					u.icon(lead, "audio", 19, accent)
				} else {
					u.icon(lead, u.rowIcon(t), 19, accent)
				}
			} else {
				u.text(lead, n, size, color, !album, 1)
			}
		}
		if !album {
			pic := R{c.thumb, cy - c.thumbSize/2, c.thumbSize, c.thumbSize}
			u.cover(pic, 6, t.Cover)
			if hover && !u.selecting {
				u.box(pic, 6, alpha(fg, 104))
				u.icon(pic, u.rowIcon(t), 24, ink)
			}
		}
		titleColor := fg
		if active {
			titleColor = accent
		}
		u.mediaText(R{c.title, yy, c.artist - c.title - 18, rowH}, t.Title, 14, titleColor, true)
		local := u.local(t)
		tag, _, _ := strings.Cut(first(local.Info, t.Info), " · ")
		if tag != "" {
			u.text(R{c.tag, yy, 70, rowH}, tag, 12, sub, false, 1)
		}
		duration := "—"
		if t.Seconds > 0 {
			duration = clock(t.Seconds)
		}
		u.text(R{c.clock, yy, 46, rowH}, duration, 13, sub, false, 2)
		// Pass through hover events to keep the row lit while using its child
		// controls. Explicit child actions supersede the row's play action.
		pass := pointer.PassOp{}.Push(u.g.Ops)
		link := func(label, kind, query string, left, end int) {
			rect := R{left, cy - 17, end - left - 18, 34}
			color := sub
			if !u.selecting && query != "" && label != "" {
				hit := u.hot(code+kind, rect, "")
				if hit.over {
					color = accent
				}
				if hit.clicked {
					u.intent = func() { u.navigate("search", query) }
				}
			}
			u.mediaText(rect, label, 13, color, false)
		}
		link(t.Artist, "artist", t.Artist, c.artist, c.album)
		if c.album < c.tag {
			link(t.Album, "album", t.AlbumURL, c.album, c.tag)
		}
		if !u.selecting {
			if hover || active || u.hearts[id] {
				u.likeBtn(code+"heart", R{c.tools, cy - 17, 34, 34}, t)
			}
			if hover || active {
				action := R{c.tools + 35, cy - 17, 34, 34}
				if local.Path != "" {
					u.button(code+"folder", action, "folder", "打开所在文件夹", 18, sub, func() { u.fail(openExternal(filepath.Dir(local.Path))) })
				} else if t.URL != "" && t.Available {
					u.button(code+"dl", action, "download", "下载", 19, sub, func() { u.requestDownload([]T{t}, "", "") })
				}
			}
			u.button(code+"more", R{c.tools + 70, cy - 17, 34, 34}, "more", "更多操作", 21, sub, func() { u.rowMenu(t) })
		}
		pass.Pop()
	}
}
