package desktop

import (
	"fmt"
	"strings"
	"time"
)

// Save the viewport and attachment point of each parent. A changed setting
// returns to the control that opened it, including deeply scrolled pages.
type panelPage struct {
	kind    string
	offset  int
	anchor  R
	compact bool
}

type panelState struct {
	queueIndex  int
	playlistRow bool
	hasQuality  bool
	reveal      spring
	closing     bool
	pageAt      time.Time
	pageDir     int
	trail       []panelPage
	attachment  R
	serial      uint64
	compact     bool
	switched    string
	switchAt    time.Time
	jobFilter   int
	jobID       string
	listLoading bool
	listIssue   string
	listSerial  uint64
}

func quickMenu(k string) bool {
	switch k {
	case "track", "video", "detail", "lyrics", "import":
		return true
	}
	return false
}

func (u *UI) currentPage() panelPage {
	return panelPage{u.drawer, u.modalScroll, u.panel.attachment, u.panel.compact}
}

func (u *UI) pop(k string) {
	if k == "sort" {
		// Inspect available metadata once when opening a long library.
		u.choices = u.orderActions()
	}
	if u.drawer == "signin" && k != "signin" {
		u.closePop()
	}
	p := &u.panel
	p.serial++
	p.closing = false
	p.pageAt = time.Time{}
	if u.drawer == "inspect" && k != "inspect" {
		u.stopInspect()
	}
	if u.drawer == "" {
		p.reveal = spring{}
		p.trail = nil
	} else if u.drawer != k {
		for i := len(p.trail) - 1; i >= 0; i-- {
			if p.trail[i].kind == k {
				u.restorePop(i)
				if k == "service" || k == "playhelp" || k == "account" {
					u.probe()
				}
				return
			}
		}
		p.trail = append(p.trail, u.currentPage())
	}
	if u.drawer != k {
		p.compact = quickMenu(k) && len(p.trail) == 0
		p.attachment = u.anchor
		u.modalScroll = 0
		u.popupTime = time.Now()
		if u.drawer != "" && !p.trail[len(p.trail)-1].compact {
			u.popupTime = time.Time{}
			p.pageAt = u.g.Now
			p.pageDir = 1
		} else if len(p.trail) > 0 {
			p.reveal = spring{}
		}
	}
	u.drawer = k
	if k == "service" || k == "playhelp" || k == "account" {
		u.probe()
	}
	u.wake()
}

// Only passive dismissals animate. Commands can open another panel in
// the same frame and must never be delayed by an outgoing animation.
func (u *UI) dismissPanel() {
	if u.drawer == "signin" {
		u.closePop()
		return
	}
	if u.db.ReduceMotion || u.panel.compact || u.drawer == "edit" || u.drawer == "confirm" || u.panel.closing {
		u.closePop()
		return
	}
	u.panel.closing = true
	u.wake()
}
func (u *UI) closePop() {
	u.leaveLogin()
	if u.drawer == "inspect" {
		u.stopInspect()
	}
	u.panel.closing = false
	u.panel.serial++
	u.panel.listSerial++
	u.panel.trail = nil
	u.drawer = ""
	u.focus = ""
	u.wake()
}

func (u *UI) restorePop(i int) {
	u.leaveLogin()
	if u.drawer == "inspect" {
		u.stopInspect()
	}
	p := &u.panel
	prev := p.trail[i]
	p.trail = p.trail[:i]
	p.serial++
	p.compact = prev.compact
	p.closing = false
	p.pageAt = u.g.Now
	p.pageDir = -1
	p.attachment = prev.anchor
	u.popupTime = time.Time{}
	u.drawer = prev.kind
	u.modalScroll = prev.offset
	u.focus = ""
	if u.drawer == "edit" {
		u.focus = "entry"
	}
	u.wake()
}

func (u *UI) backPop() {
	if n := len(u.panel.trail); n > 0 {
		u.restorePop(n - 1)
	} else {
		u.dismissPanel()
	}
}

// Ordinary actions dismiss their panel. Navigation, editing and toggles call
// pop or backPop explicitly and retain their parent history.
func (u *UI) act(fn func()) {
	serial := u.panel.serial
	fn()
	if serial == u.panel.serial {
		u.closePop()
	}
}

func (u *UI) modal() {
	bgRect := R{0, 0, u.W, u.H}
	if u.hot("scrim", bgRect, "").clicked && u.drawer != "signin" {
		u.intent = u.dismissPanel
	}
	kind := u.drawer
	if kind == "signin" && u.login != nil {
		u.box(bgRect, 0, alpha(fg, 82))
		u.drawLogin()
		return
	}
	if kind == "edit" || kind == "confirm" {
		u.box(bgRect, 0, alpha(fg, 82))
		u.prompt()
		return
	}
	title, actions := u.actions()
	if u.panel.compact {
		u.contextPanel(title, actions)
		return
	}
	goal := 1.
	if u.panel.closing {
		goal = 0
		u.blocked = true
		defer func() { u.blocked = false }()
	}
	rate := 35.
	if u.panel.closing {
		rate = 47
	}
	reveal := u.follow(&u.panel.reveal, goal, rate, .002)
	if u.panel.closing && reveal == 0 {
		u.closePop()
		return
	}
	u.box(bgRect, 0, alpha(fg, byte(66*reveal)))
	width := min(464, max(404, u.W*35/100))
	x := u.W - int(float64(width)*reveal+.5)
	r := R{x, 0, width, u.H}
	u.hot("dialog", r, "")
	u.gradient(R{x - 24, 0, 24, u.H}, 0, alpha(fg, 0), alpha(fg, 18), false)
	u.box(r, 0, side)
	pad := 28
	if len(u.panel.trail) > 0 {
		u.button("panel-back", R{x + 15, 22, 40, 40}, "back", "返回上一级", 20, fg, u.backPop)
		pad = 64
	}
	page := u.anim(u.panel.pageAt, 176)
	defer u.floatBy(float64(u.panel.pageDir)*12*(1-page), 0)()
	u.text(R{x + pad, 18, width - pad - 70, 46}, title, 23, fg, true)
	u.button("x", R{x + width - 60, 22, 38, 38}, "close", "关闭", 20, sub, u.dismissPanel)
	var caption string
	switch kind {
	case "outputs":
		caption = u.outputCaption()
		u.button("output-refresh", R{x + width - 105, 22, 38, 38}, "reload", "刷新设备", 19, sub, u.scanOutputs)
	case "inspect":
		caption = u.inspect.caption()
	case "quality":
		caption = "ALAC 会逐曲选择上限内的最高音质。"
	case "account":
		caption = u.accountCaption()
	case "service":
		caption = "管理本机播放服务和连接端口。"
	case "playhelp":
		caption = first(u.playIssue, "请先连接播放服务")
	case "advanced":
		caption = "这些设置仅影响新加入的下载任务。"
	case "lists":
		if u.panel.listLoading {
			caption = "正在载入播放列表…"
		} else if u.panel.listIssue != "" {
			caption = "载入失败，可返回重试。"
		} else if len(u.listChoices) == 0 {
			caption = "还没有播放列表。"
		}
	}
	top := 78
	if kind == "sound" {
		top = u.soundHeader(R{x + 28, 72, width - 56, 84})
	}
	if caption != "" {
		inset := 28
		if kind == "account" && (u.serviceBusy || u.connection.checking || u.client.Signed() || u.portState != "") {
			dot := accent
			if u.client.Signed() && (!u.serviceBusy || u.connection.starting) {
				dot = rgb(0x247f60)
			}
			u.box(R{x + 29, 70, 7, 7}, 4, dot)
			inset = 45
		}
		avail := width - inset - 28
		lines := min(3, 1+u.labelWidth(tr(caption), 13, bodyText)/avail)
		u.label(R{x + inset, 61, avail, 24 + 20*(lines-1)}, caption, 13, sub, false, lines)
		top = 104 + 20*(lines-1)
	}
	u.line(x+28, top, x+width-28, top, hair)
	if kind == "inspect" && u.inspect.done < len(u.inspect.rows) {
		span := (width - 56) * u.inspect.done / len(u.inspect.rows)
		u.box(R{x + 28, top - 1, max(span, 2), 3}, 2, accent)
	}
	area := R{x + 16, top + 5, width - 20, u.H - top - 18}
	if kind == "sort" {
		u.orderPanel(area, actions)
		return
	}
	u.panelRows(area, actions)
}

// Keep point-of-use menus at the pointer (or the invoking button), including
// right clicks near a viewport edge and a subsequent resize.
func menuBounds(anchor R, viewport R, height int) R {
	w := min(332, viewport.w-24)
	h := min(height, viewport.h-24)
	x := anchor.x + anchor.w + 6
	if x+w > viewport.w-12 {
		x = anchor.x - w - 6
	}
	if x < 12 {
		x = anchor.x
	}
	y := anchor.y
	if anchor.w == 0 && anchor.h == 0 {
		x = (viewport.w - w) / 2
		y = (viewport.h - h) / 2
	}
	return R{max(12, min(x, viewport.w-12-w)), max(12, min(y, viewport.h-12-h)), w, h}
}

func (u *UI) floatingPanel(r R, corners int) {
	for _, m := range []int{15, 10, 6, 3} {
		u.box(r.shrink(-m).move(0, m/2+2), corners+m, alpha(fg, byte(16-m)))
	}
	u.hot("dialog", r, "")
	u.box(r, corners, hair)
	u.box(r.shrink(1), corners-1, side)
}

func (u *UI) contextPanel(title string, actions []action) {
	media := u.drawer == "track" || u.drawer == "video"
	header := 51
	if media {
		header = 71
	}
	r := menuBounds(u.panel.attachment, R{0, 0, u.W, u.H}, header+18+u.rowsHeight(actions))
	f := u.anim(u.popupTime, 148)
	defer u.zoomAt(r, .97+.03*f)()
	defer u.floatBy(0, -6*(1-f))()
	u.floatingPanel(r, 16)
	if media {
		t := u.menuTrack
		u.cover(R{r.x + 16, r.y + 14, 43, 43}, 7, t.Cover)
		u.mediaText(R{r.x + 70, r.y + 13, r.w - 122, 24}, title, 14, fg, true)
		u.mediaText(R{r.x + 70, r.y + 37, r.w - 122, 20}, t.Artist, 12, sub, false)
		if u.drawer == "track" {
			u.likeBtn("menu-like", R{r.x + r.w - 48, r.y + 17, 36, 36}, t)
		}
	} else {
		if u.drawer != "detail" {
			title = tr(title)
		}
		u.mediaText(R{r.x + 19, r.y + 6, r.w - 70, 40}, title, 15, fg, true)
		u.button("x", R{r.x + r.w - 46, r.y + 8, 34, 34}, "close", "关闭", 17, sub, u.closePop)
	}
	u.line(r.x+15, r.y+header, r.x+r.w-15, r.y+header, hair)
	u.panelRows(R{r.x + 7, r.y + header + 8, r.w - 10, r.h - header - 16}, actions)
}

func (u *UI) prompt() {
	edit := u.drawer == "edit"
	w := min(440, u.W-40)
	r := R{(u.W - w) / 2, (u.H - 216) / 2, w, 216}
	u.floatingPanel(r, 19)
	x := r.x + 26
	y := r.y
	title, submit := u.confirmTitle, "确认"
	fn := func() { u.act(u.confirmAction) }
	if edit {
		title, submit = u.editTitle, "完成"
		fn = func() {
			s := strings.TrimSpace(u.input.Text())
			if s != "" {
				u.act(func() { u.submitEdit(s) })
			} else {
				u.focus = "entry"
				u.wake()
			}
		}
		u.editor("entry", R{x, y + 76, w - 52, 43}, &u.input, u.editHint, fn)
	} else {
		u.label(R{x, y + 62, w - 52, 74}, u.confirmInfo, 14, sub, false, 3)
	}
	u.text(R{x, y + 19, w - 52, 42}, title, 20, fg, true)
	u.pill("cancel", R{r.x + w - 214, y + 152, 84, 39}, "", "取消", false, u.backPop)
	ok := R{r.x + w - 119, y + 152, 93, 39}
	if edit && strings.TrimSpace(u.input.Text()) == "" {
		u.box(ok, 20, base)
		u.text(ok, submit, 13, dim, true, 1)
	} else if !edit && (strings.HasPrefix(title, "清") || strings.HasPrefix(title, "停止") || strings.HasPrefix(title, "移除") || strings.HasPrefix(title, "断开") || strings.HasPrefix(title, "退出")) {
		hit := u.hot("yes", ok, "确认")
		c := red
		if hit.over {
			c = mix(c, fg, .14)
		}
		if hit.held {
			ok = ok.shrink(1)
		}
		u.box(ok, 20, c)
		u.text(ok, submit, 13, ink, true, 1)
		if hit.clicked {
			u.intent = fn
		}
	} else {
		u.pill("yes", ok, "", submit, true, fn)
	}
}

var panelGroups = map[string]map[int]string{
	"settings": {0: "播放与下载", 5: "偏好", 9: "资料库与应用"},
	"sound":    {0: "在线播放", len(streamOptions): "播放偏好"},
	"advanced": {0: "文件", 3: "封面与标签", 6: "歌词", 9: "音频和视频"},
	"quality":  {0: "无损", 2: "空间音频", 3: "AAC", 7: "采样率"},
}

func (u *UI) primaryAccountAction(a action) bool {
	return u.drawer == "account" && a.fn != nil && (a.icon == "cloud" || a.icon == "reload" || a.icon == "profile" && !u.svc.Running() && a.title != "重新登录")
}

func (u *UI) menuRowSize(j int, a action) (int, int) {
	if u.primaryAccountAction(a) {
		return 0, 66
	}
	if u.panel.compact {
		if u.drawer == "track" && j > 0 && (a.icon == "disc" || a.icon == "plus" || a.icon == "open") {
			return 9, 39
		}
		return 0, 39
	}
	heading := 0
	if panelGroups[u.drawer][j] != "" {
		heading = 38
	}
	height := 46
	if u.drawer == "sound" {
		if j >= len(streamOptions) {
			height = 62
		}
		if u.H < 650 {
			if heading > 0 {
				heading = 27
			}
			height = min(46, 32+max(0, u.H-560)/7)
			if j >= len(streamOptions) {
				height = 54
			}
		}
	}
	if u.drawer == "quality" {
		height = 49
	}
	if u.drawer == "outputs" {
		height = 58
		if j == 0 && a.detail != "" {
			height = 76
		}
	}
	if a.fn == nil && (u.drawer == "job" || u.drawer == "inspect" || u.drawer == "account" || u.drawer == "service") && a.detail == "" {
		height = max(46, 22+21*min(8, (len([]rune(a.title))+19)/20))
	}
	if u.drawer == "inspect" && a.detail != "" {
		height = 54
		if len([]rune(a.detail)) > 37 {
			height = 72
		}
	}
	if u.drawer == "settings" && a.icon == "folder" {
		height = 61
	}
	return heading, height
}

func (u *UI) rowsHeight(actions []action) int {
	total := 0
	for j, a := range actions {
		before, height := u.menuRowSize(j, a)
		total += before + height
	}
	return total
}

func (u *UI) panelRows(area R, actions []action) {
	kind := u.drawer
	total := u.rowsHeight(actions)
	w := area.w - 12
	if u.panel.compact && total <= area.h {
		w = area.w - 4
	}
	u.scroll("menu:"+kind, area, &u.modalScroll, total, func(top int) {
		for j, a := range actions {
			before, height := u.menuRowSize(j, a)
			if top > area.y+area.h {
				break
			}
			if before > 0 {
				if u.panel.compact {
					u.line(area.x+12, top+4, area.x+w-12, top+4, hair)
				} else if top+before > area.y {
					u.text(R{area.x + 12, top + 5, w - 26, before - 6}, panelGroups[kind][j], 12, sub, true)
				}
				top += before
			}
			row := R{area.x, top, w, height}
			top += height
			if top <= area.y {
				continue
			}
			id := fmt.Sprintf("%s-item%d", kind, j)
			u.panelRow(id, row, a)
		}
	})
}

func (u *UI) panelRow(id string, row R, a action) {
	if u.primaryAccountAction(a) {
		u.pill(id, R{row.x + 12, row.y + 12, row.w - 24, 42}, a.icon, a.title, true, func() { u.act(a.fn) })
		return
	}
	kind := u.drawer
	compact := u.panel.compact
	option := kind == "options" || kind == "outputs" || (kind == "quality" || kind == "sound") && (a.icon == "circle" || a.icon == "checked")
	toggle := kind != "outputs" && (a.detail == "开" || a.detail == "关")
	checked := option && a.icon == "checked"
	color, ic := fg, sub
	if a.fn == nil {
		color = sub
	}
	if a.icon == "remove" || a.icon == "stop" || kind == "account" && a.icon == "close" {
		color, ic = red, red
	}
	hover := false
	if a.fn != nil {
		hit := u.hot(id, row, "")
		hover = hit.over
		if f := u.hover(hit) + .5*u.press(hit); f > 0 {
			u.box(row, 8, alpha(fg, byte(15*f)))
		}
		if hit.clicked {
			u.intent = func() {
				if toggle {
					u.panel.switched = id
					u.panel.switchAt = time.Now()
				}
				u.act(a.fn)
			}
		}
	}
	if checked {
		color, ic = accent, accent
		f := .08
		if hover {
			f = .13
		}
		u.box(row, 10, mix(side, accent, f))
	}
	x := row.x + 12
	end := row.x + row.w - 13
	if !option && !toggle && (a.icon != "right" || compact) {
		sz := 19
		if compact {
			sz = 17
		}
		u.icon(R{x, row.y, 21, row.h}, a.icon, sz, ic)
		x += 32
		if compact {
			x -= 4
		}
	}
	switch {
	case toggle:
		knob := 0.
		if a.detail == "开" {
			knob = 1
		}
		if u.panel.switched == id {
			f := u.anim(u.panel.switchAt, 155)
			knob = knob*f + (1-knob)*(1-f)
		}
		u.box(R{end - 38, row.y + row.h/2 - 11, 38, 22}, 11, mix(rgb(0xb9bec9), accent, knob))
		u.box(R{end - 35 + int(knob*16+.5), row.y + row.h/2 - 8, 16, 16}, 8, side)
		end -= 48
	case option:
		if checked {
			u.icon(R{end - 20, row.y, 20, row.h}, "check", 19, accent)
		}
		end -= 30
	case !compact && a.fn != nil && (a.icon == "right" || kind == "settings" && a.icon != "radio" && a.icon != "open"):
		u.icon(R{end - 16, row.y, 17, row.h}, "right", 17, dim)
		end -= 23
	}

	if kind == "outputs" {
		if a.detail != "" {
			u.text(R{x, row.y + 5, end - x, 25}, a.title, 14, color, true)
			u.rawTypeset(R{x, row.y + 29, end - x, row.h - 34}, a.detail, 12, sub, false, 2, bodyText)
		} else {
			u.rawTypeset(R{x, row.y + 4, end - x, row.h - 8}, a.title, 14, color, checked, 2, bodyText)
		}
		return
	}
	if kind == "lists" && a.icon == "list" {
		u.mediaText(R{x, row.y, end - x, row.h}, a.title, 14, color, false)
		return
	}
	if kind == "sound" && toggle {
		u.text(R{x, row.y + 7, end - x, 24}, a.title, 14, color, true)
		u.text(R{x, row.y + 31, row.w - 26, 22}, u.soundHint(a.icon), 12, sub, false)
		return
	}
	if kind == "inspect" && a.detail != "" {
		u.mediaText(R{x, row.y + 2, end - x, 23}, a.title, 14, fg, true)
		u.label(R{x, row.y + 25, end - x, row.h - 31}, a.detail, 12, sub, false, 2)
		return
	}
	if kind == "settings" && a.icon == "folder" {
		u.text(R{x, row.y + 6, end - x, 24}, a.title, 14, color, false)
		u.mediaText(R{x, row.y + 30, end - x, 23}, a.detail, 12, sub, false)
		return
	}
	if a.fn == nil && a.detail == "" && !compact {
		label := a.title
		if kind != "job" || a.icon != "music" && a.icon != "artist" && a.icon != "disc" {
			label = tr(label)
		}
		u.rawTypeset(R{x, row.y + 3, end - x, row.h - 6}, label, 13, color, false, max(1, row.h/18), bodyText)
		return
	}
	if !toggle && a.detail != "" {
		detail := a.detail
		if kind != "track" || a.icon != "disc" {
			detail = tr(detail)
		}
		dw := min((end-x)/2, u.labelWidth(detail, 12, bodyText)+7)
		if option {
			dw = (end - x) / 2
		}
		c := sub
		if checked {
			c = accent
		}
		u.mediaText(R{end - dw, row.y, dw, row.h}, detail, 12, c, false, 2)
		end -= dw + 8
	}
	sz := 14
	u.text(R{x, row.y, end - x, row.h}, a.title, sz, color, checked)
}
