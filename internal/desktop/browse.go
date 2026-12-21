package desktop

import (
	"context"
	"gioui.org/f32"
	"gioui.org/op"
	"github.com/YushangLu/AM-Hub/internal/locale"
	"runtime"
	"strings"
	"time"

	"gioui.org/io/key"
	"github.com/YushangLu/AM-Hub/internal/dialog"
)

type navitem struct{ k, icon, name string }

var nav = []navitem{
	{"discover", "explore", "发现音乐"}, {"charts", "chart", "排行榜"}, {"cloud:forYou", "audio", "为你推荐"},
	{"", "", "我的音乐"}, {"favs", "heart", "喜欢的音乐"}, {"history", "history", "最近播放"}, {"local", "files", "本地音乐"}, {"jobs", "download", "下载管理"},
	{"", "", "Apple Music"}, {"cloud:added", "history", "最近添加"}, {"cloud:songs", "music", "歌曲"}, {"cloud:albums", "disc", "专辑"}, {"cloud:artists", "artist", "艺人"}, {"cloud:playlists", "list", "播放列表"}, {"cloud:recent", "cloud", "云端播放记录"},
}

func title(k string) string {
	for _, v := range nav {
		if v.k == k {
			return v.name
		}
	}
	switch k {
	case "queue":
		return "播放队列"
	case "search", "categories":
		return "搜索"
	case "category":
		return "音乐专题"
	case "shelf":
		return "精选"
	case "settings":
		return "设置"
	}
	return k
}
func libraryKey(k string) bool {
	return k == "favs" || k == "local" || k == "history" || strings.HasPrefix(k, "cloud:")
}

// Mirrored in the Windows resource so the app remains recognizable at 16px.
func (u *UI) mark(x, y int) {
	pivot := f32.Pt(float32(u.p(x+16)), float32(u.p(y+16)))
	defer op.Affine(f32.Affine2D{}.Rotate(pivot, .25)).Push(u.g.Ops).Pop()
	for i, s := range []int{20, 32, 24} {
		u.box(R{x + i*10 + 2, y + 16 - s/2, 8, s}, 4, accent)
	}
}
func (u *UI) primary(k string) {
	if k == u.screen.Key {
		if u.screen.Offset > 0 {
			u.screen.Offset = 0
			return
		}
		if k == "charts" && (u.screen.Tab != "overview" || u.screen.Query != "") {
			u.navigate(k, "")
			return
		}
		if k == "discover" || k == "charts" || strings.HasPrefix(k, "cloud:") {
			u.navigate("refresh", "")
		}
		return
	}
	u.navigate(k, "")
}
func (u *UI) header(x, w int) {
	k := u.screen.Key
	d := &u.deck
	narrow := w < 920
	y := u.top / 2
	u.line(0, u.top-1, u.W, u.top-1, hair)
	u.mark(x, y-16)
	u.typeset(R{x + 38, y - 21, 100, 42}, "AM Hub", 21, fg, true, 1, displayText)
	left := x + 148
	if narrow {
		left = x + 145
	}
	for i, icon := range []string{"left", "right"} {
		btn := R{left + 30*i, y - 17, 30, 34}
		key, tip, enabled := "back", "返回", len(u.history) > 0
		if i == 1 {
			key, tip, enabled = "forward", "前进", len(u.future) > 0
		}
		if enabled {
			u.button(key, btn, icon, tip, 23, sub, func() { u.navigate(key, "") })
		} else {
			u.icon(btn, icon, 20, rgb(0xc9c6c0))
		}
	}
	left += 82
	spacing := min(88, max(68, w/14))
	if narrow {
		left -= 15
		spacing = 61
	}
	if libraryKey(k) {
		d.library = k
	}
	current := k
	if libraryKey(k) {
		current = "library"
	}
	var target int
	for i, item := range []navitem{{"discover", "", "发现"}, {"charts", "", "榜单"}, {"library", "", "资料库"}, {"jobs", "", "下载"}} {
		width := spacing
		if i == 2 {
			width += 16
		}
		textWidth := u.labelWidth(tr(item.name), 15, bodyText)
		width = max(width, textWidth+10)
		if i == 3 {
			width = max(width, textWidth+20)
		}
		r := R{left, y - 21, width, 42}
		h := u.hot("nav:"+item.k, r, "")
		selected := current == item.k
		c := sub
		if selected {
			c = fg
			target = r.x + r.w/2
		} else if h.over {
			c = accent
		}
		u.text(r, item.name, 15, c, selected, 1)
		if h.clicked {
			page := item.k
			if page == "library" {
				page = first(d.library, "favs")
			}
			u.intent = func() { u.primary(page) }
		}
		if i == 3 {
			for _, task := range u.db.Jobs {
				if task.Status == "进行中" || task.Status == "排队中" {
					u.box(R{r.x + (r.w+textWidth)/2 + 3, y - 10, 6, 6}, 3, accent)
					break
				}
			}
		}
		left += width
	}
	if d.navTo != target {
		d.navFrom = d.navPos
		d.navTo = target
		d.navAt = u.g.Now
		if d.navFrom == 0 || d.width != w {
			d.navAt = time.Time{}
		}
	}
	d.width = w
	if target > 0 {
		t := u.anim(d.navAt, 215)
		d.navPos = d.navFrom + int(float64(target-d.navFrom)*t)
		if t == 1 {
			d.navPos = target
		}
		u.box(R{d.navPos - 10, y + 19, 20, 2}, 1, accent)
	} else {
		d.navPos = 0
	}
	edge := x + w
	u.button("cfg", R{edge - 32, y - 18, 36, 36}, "set", "设置", 21, sub, func() { u.pop("settings") })
	profile := R{edge - 79, y - 18, 36, 36}
	u.button("account", profile, "artist", "Apple Music 账户", 21, sub, func() { u.pop("account") })
	if u.connection.starting && u.client.Signed() {
		u.box(R{profile.x + 24, y + 5, 7, 7}, 4, rgb(0x247f60))
		if sw := edge - left - 98; sw >= 320 {
			u.text(R{profile.x - 89, y - 14, 86, 28}, "播放准备中…", 12, sub, false, 2)
			edge -= 92
		}
	} else if u.connection.starting || u.connection.checking {
		u.box(R{profile.x + 24, y + 5, 7, 7}, 4, rgb(0xd99830))
		if sw := edge - left - 98; sw >= 320 {
			u.text(R{profile.x - 89, y - 14, 86, 28}, "正在连接…", 12, sub, false, 2)
			edge -= 92
		}
	} else if u.portState != "" {
		u.box(R{profile.x + 24, y + 5, 7, 7}, 4, rgb(0x247f60))
	} else if u.client.Signed() {
		u.box(R{profile.x + 24, y + 5, 7, 7}, 4, accent)
	}
	edge -= 98
	sw := min(374, edge-left-12)
	sr := R{edge - sw, y - 19, sw, 38}
	hint := "搜索音乐或粘贴链接"

	if sw < 200 {
		hint = "搜索音乐"
	}
	u.editor("search", sr, &u.search, hint, func() {
		if q := strings.TrimSpace(u.search.Text()); q != "" {
			u.g.Execute(key.FocusCmd{})
			u.navigate("search", q)
		}
	})
	if !u.blocked && u.drawer == "" {
		if icon := u.hot("browseCategories", R{sr.x, sr.y, 42, sr.h}, "浏览音乐分类"); icon.clicked {
			u.intent = u.browseCategories
		} else if u.g.Focused(&u.search) && u.search.Len() == 0 && k != "categories" && u.intent == nil {
			u.intent = u.browseCategories
		}
	}
	if u.search.Text() != "" {
		u.button("clearsearch", R{edge - 35, y - 15, 30, 30}, "close", "清空", 16, sub, u.browseCategories)
	} else if sw >= 326 && !u.g.Focused(&u.search) {
		chip := R{edge - 59, y - 11, 46, 22}
		u.box(chip, 5, alpha(side, 196))
		shortcut := "Ctrl K"
		if runtime.GOOS == "darwin" {
			shortcut = "⌘ K"
		}
		u.text(chip, shortcut, 11, sub, true, 1)
	}
}
func (u *UI) sources(v R, x, w int) R {
	items := []navitem{{"favs", "heart", "喜欢"}, {"history", "history", "最近播放"}, {"local", "folder", "本地音乐"}, {"cloud:added", "cloud", "最近添加"}, {"cloud:songs", "", "歌曲"}, {"cloud:albums", "", "专辑"}, {"cloud:artists", "", "艺人"}, {"cloud:playlists", "", "歌单"}, {"cloud:forYou", "", "为你推荐"}, {"cloud:recent", "", "云端记录"}}
	left := x
	if locale.English() {
		items[0].name = "Favorites"
		items[3].name = "Added"
	}
	// Budget all ten labels, the divider and the hit areas together. Fonts
	// differ between Windows, Linux and macOS even at the same point size.
	size, gap := 14, 0
	icons := w >= 938
	widths := make([]int, len(items))
	for {
		available := w - 6 - 2*len(items)
		for i, it := range items {
			widths[i] = u.labelWidth(tr(it.name), size, bodyText)
			available -= widths[i]
			if icons && it.icon != "" {
				available -= 22
			}
		}
		gap = min(36, available/(len(items)+1))
		if gap >= 12 {
			break
		}
		if icons {
			icons = false
			continue
		}
		if size > 12 {
			size--
			continue
		}
		gap = max(4, gap)
		maxWidth := (w-6-gap-2*len(items))/len(items) - gap
		for i := range widths {
			widths[i] = min(widths[i], maxWidth)
		}
		break
	}
	for i, it := range items {
		if i == 3 {
			u.line(left+gap/2, v.y+20, left+gap/2, v.y+38, hair)
			left += gap + 6
		}
		pad := 0
		if icons && it.icon != "" {
			pad = 22
		}
		width := widths[i] + gap + pad
		r := R{left, v.y + 11, width, 36}
		h := u.hot("source:"+it.k, r, "")
		c := sub
		sel := u.screen.Key == it.k
		if sel {
			u.box(r, 9, mix(bg, accent, .09))
			c = accent
		} else if h.over {
			u.box(r, 9, base)
			c = fg
		}
		if pad > 0 {
			u.icon(R{left + gap/2, r.y, 18, r.h}, it.icon, 17, c)
		}
		u.text(R{left + pad, r.y, width - pad, 36}, it.name, size, c, sel, 1)
		if h.clicked {
			u.intent = func() { u.primary(it.k) }
		}
		left += width + 2
	}
	u.line(x, v.y+57, x+w, v.y+57, hair)
	v.y += 58
	v.h -= 58
	return v
}
func (u *UI) shell() {
	u.margin = min(78, max(25, u.W/24))
	x, w := u.margin, u.W-2*u.margin
	u.top = 76
	if u.H < 680 {
		u.top = 65
	}
	u.viewH = u.H - transportH - u.top

	u.header(x, w)
	v := R{0, u.top, u.W, u.viewH}
	s := &u.screen
	if libraryKey(s.Key) {
		v = u.sources(v, x, w)
	}
	defer u.pageMotion(v)()
	if s.Loading && s.Data.Kind == "" {
		u.placeholder(v, x, w)
		return
	}
	if s.Error != "" {
		cloud := s.privatePage() && !u.client.Signed()
		cy := v.y + v.h/2
		icon, label := "reload", "重新载入"
		heading := title(s.Key)
		if cloud {
			icon, label, heading = "cloud", "登录 Apple Music", "Apple Music 资料库"
			if u.sessionSaved || u.portState != "" {
				label = "查看账户"
			}
		}
		u.icon(R{x, cy - 105, w, 48}, icon, 40, accent)
		u.text(R{x, cy - 50, w, 38}, heading, 23, fg, true, 1)
		u.label(R{x + 12, cy - 8, w - 24, 50}, s.Error, 14, sub, false, 2, 1)
		u.pill("err", R{x + w/2 - 92, cy + 56, 184, 40}, "", label, true, func() {
			if cloud {
				u.pop("account")
			} else {
				u.navigate("refresh", "")
			}
		})
		return
	}
	switch s.Key {
	case "discover", "category":
		if len(s.Data.Shelves) > 0 {
			u.magazine(v, x, w)
		} else {
			u.home(v, x, w, 0)
		}
	case "categories":
		u.typeGrid(v, x, w)
	case "charts":
		if s.Tab == "overview" {
			u.chartOverview(v, x, w)
		} else {
			u.library(v, x, w, 0)
		}
	case "jobs":
		u.jobsPage(v, x, w, 0)
	default:
		u.library(v, x, w, 0)
	}
}
func (u *UI) pickFolder() {
	go func() {
		p, e := dialog.Pick(true)
		u.post(func() {
			if e != nil {
				u.fail(e)
			} else if p != "" {
				u.scan(p)
			}
		})
	}()
}

type albumLookup struct {
	url    string
	cancel context.CancelFunc
}

func (u *UI) cancelLookup() {
	if u.albumRequest != nil {
		u.albumRequest.cancel()
		u.albumRequest = nil
	}
}

func (u *UI) awaitingAlbum(c Card) bool {
	return u.albumRequest != nil && u.albumRequest.url == c.URL
}

func (u *UI) openAndPlay(t Card) {
	cancelOnly := u.awaitingAlbum(t)
	u.cancelLookup()
	if cancelOnly {
		return
	}
	q := t.URL
	reg := u.db.Preferences.Region
	ctx, cancel := context.WithCancel(u.ctx)
	request := &albumLookup{url: q, cancel: cancel}
	u.albumRequest = request
	go func() {
		defer cancel()
		p, e := u.client.Browse(ctx, q, reg, "", 0)
		u.post(func() {
			if u.albumRequest != request {
				return
			}
			u.albumRequest = nil
			if e != nil {
				u.fail(e)
			} else if len(p.Songs) > 0 {
				u.play(p.Songs, 0)
			} else {
				u.navigate("search", q)
			}
		})
	}()
}
func first(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}
func (u *UI) video(t Card) {
	u.menuTrack = T{Title: t.Title, Artist: t.Artist, URL: t.URL, Cover: t.Cover}
	u.pop("video")
}
