package desktop

import (
	"fmt"
	"github.com/YushangLu/AM-Hub/internal/locale"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	gt "github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	i "golang.org/x/exp/shiny/materialdesign/icons"
	"golang.org/x/image/math/fixed"
	"unicode/utf8"
)

type C = color.NRGBA
type R struct{ x, y, w, h int }

func (r R) shrink(v int) R  { return R{r.x + v, r.y + v, r.w - 2*v, r.h - 2*v} }
func (r R) move(x, y int) R { return R{r.x + x, r.y + y, r.w, r.h} }
func rgb(n uint32) C        { return C{R: byte(n >> 16), G: byte(n >> 8), B: byte(n), A: 255} }
func alpha(c C, a byte) C   { c.A = a; return c }
func mix(a, b C, f float64) C {
	f = min(1, max(0, f))
	m := func(x, y uint8) uint8 { return uint8(float64(x)*(1-f) + float64(y)*f + .5) }
	return C{R: m(a.R, b.R), G: m(a.G, b.G), B: m(a.B, b.B), A: m(a.A, b.A)}
}

var (
	bg     = rgb(0xfaf9f6)
	side   = rgb(0xffffff)
	base   = rgb(0xefede8)
	raised = rgb(0xece9e4)
	fg     = rgb(0x211f1e)
	sub    = rgb(0x585652)
	dim    = rgb(0x75716b)
	ink    = rgb(0xffffff)
	accent = rgb(0xa3313f)
	red    = rgb(0xc23939)
	hair   = rgb(0xe6e3de)
)
var glyphs = map[string][]byte{
	"fullscreen": i.NavigationFullscreen, "windowed": i.NavigationFullscreenExit, "info": i.ActionInfoOutline, "radio": i.AVRadio, "explore": i.ActionExplore, "home": i.ActionHome, "heart": i.ActionFavoriteBorder, "liked": i.ActionFavorite,
	"disc": i.AVAlbum, "artist": i.SocialPersonOutline, "music": i.ImageMusicNote, "mix": i.AVLibraryMusic, "list": i.AVQueueMusic,
	"upnext": i.AVPlaylistPlay, "plus": i.ContentAdd, "nextup": i.AVQueuePlayNext, "addlist": i.AVPlaylistAdd,
	"shuffle": i.AVShuffle, "repeat": i.AVRepeat, "one": i.AVRepeatOne, "prev": i.AVSkipPrevious, "next": i.AVSkipNext, "play": i.AVPlayArrow, "pause": i.AVPause, "stop": i.AVStop,
	"loud": i.AVVolumeUp, "mute": i.AVVolumeOff, "history": i.ActionHistory, "folder": i.FileFolderOpen, "files": i.FileFolder,
	"chart": i.AVEqualizer, "audio": i.DeviceGraphicEq, "set": i.ActionSettings, "online": i.HardwareHeadset, "lyrics": i.CommunicationChatBubbleOutline,
	"back": i.NavigationArrowBack, "left": i.NavigationChevronLeft, "right": i.NavigationChevronRight, "more": i.NavigationMoreHoriz, "down": i.NavigationExpandMore, "up": i.NavigationExpandLess, "close": i.NavigationClose,
	"search": i.ActionSearch, "profile": i.ActionAccountCircle, "check": i.ActionDone, "reload": i.NavigationRefresh, "options": i.ImageTune,
	"download": i.FileFileDownload, "cloud": i.FileCloudQueue, "open": i.ActionOpenInNew, "remove": i.ContentRemoveCircleOutline, "removeall": i.ActionDelete,
	"link": i.ContentLink, "mv": i.AVMusicVideo, "moveup": i.NavigationArrowUpward, "movedown": i.NavigationArrowDownward, "sort": i.ContentSort, "circle": i.ToggleRadioButtonUnchecked, "checked": i.ActionCheckCircle, "box": i.ToggleCheckBoxOutlineBlank, "checkedbox": i.ToggleCheckBox,
}

// Some local CJK subsets omit U+0020. The text shaper keeps a
// trailing space in the preceding script run, so require both glyphs.
type spacedCmap struct {
	gt.Cmap
	blank gt.GID
}

func (c spacedCmap) Lookup(r rune) (gt.GID, bool) {
	if r == ' ' {
		return c.blank, true
	}
	return c.Cmap.Lookup(r)
}

type weightedSerif struct{ source font.Face }

func (f weightedSerif) Face() *gt.Face {
	face := f.source.Face()
	face.SetVariations([]gt.Variation{{Tag: ot.MustNewTag("wght"), Value: 850}})
	return face
}

// Only the first font in a Windows collection is used. Read its tables
// directly from the file to avoid keeping an extra copy of each TTC in RAM.
type localFace struct{ data *gt.Font }

func (f localFace) Face() *gt.Face { return &gt.Face{Font: f.data} }

func readLocalFace(name string) (font.FontFace, bool) {
	file, err := os.Open(name)
	if err != nil {
		return font.FontFace{}, false
	}
	defer file.Close()
	list, err := ot.NewLoaders(file)
	if err != nil || len(list) == 0 {
		return font.FontFace{}, false
	}
	data, err := gt.NewFont(list[0])
	if err != nil {
		return font.FontFace{}, false
	}
	return font.FontFace{Font: opentype.DescriptionToFont(data.Describe()), Face: localFace{data}}, true
}

func theme() *material.Theme {
	th := material.NewTheme()
	th.Fg = fg
	th.Bg = bg
	th.ContrastBg = accent
	th.ContrastFg = ink
	var faces []font.FontFace
	hasChinese := false
	add := func(group string, files ...string) {
		for _, f := range files {
			v, ok := readLocalFace(f)
			if !ok {
				continue
			}
			if group == "Song" || group == "Chinese" {
				face := v.Face.Face()
				if id, ok := face.NominalGlyph(' '); !ok || id == 0 {
					// A compact static Song face may only contain an ideographic
					// blank. Reuse it for trailing CJK spaces instead of loading an
					// entire second variable font and its variation tables.
					blank, ok := face.NominalGlyph('　')
					if group != "Song" || !ok || blank == 0 {
						continue
					}
					face.Font.Cmap = spacedCmap{face.Font.Cmap, blank}
				}
				if id, ok := face.NominalGlyph('日'); !ok || id == 0 {
					continue
				}
				if group == "Song" && strings.HasSuffix(f, "-VF.ttf") {
					v.Face = weightedSerif{v.Face}
					v.Font.Weight = font.Bold
				}
			}
			v.Font.Typeface = font.Typeface(group)
			faces = append(faces, v)
			hasChinese = hasChinese || group == "Chinese"
		}
	}
	var lat, cn string
	switch runtime.GOOS {
	case "windows":
		p := filepath.Join(os.Getenv("WINDIR"), "Fonts") + string(os.PathSeparator)
		add("Latin", p+"segoeui.ttf", p+"segoeuib.ttf", p+"seguisb.ttf")
		lat = "Latin"
		add("Book", p+"georgia.ttf", p+"georgiab.ttf", p+"georgiai.ttf")
		// Resolve locally installed faces only. Keep the existing serif
		// families in the fallback chain for other languages and editions.
		add("Lyrical", p+"GOTHICB.TTF")
		add("Yao", p+"FZYTK.TTF")
		for _, name := range []string{"Source Han Serif SC Heavy (TrueType).ttf", "NotoSerifSC-VF.ttf", "STSONG.TTF", "simsun.ttc"} {
			n := len(faces)
			add("Song", p+name)
			if len(faces) > n {
				break
			}
		}
		if exists(p + "Noto Sans SC (TrueType).otf") {
			add("Chinese", p+"Noto Sans SC (TrueType).otf", p+"Noto Sans SC Bold (TrueType).otf")
		} else {
			add("Chinese", p+"msyh.ttc", p+"msyhbd.ttc")
		}
		cn = "Chinese"
	case "darwin":
		lat = "Helvetica Neue"
		cn = "PingFang SC"
	default:
		lat = "DejaVu Sans"
		cn = "Noto Sans CJK SC"
	}
	if hasChinese && len(faces) >= 8 {
		th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces))
	} else if len(faces) > 0 {
		th.Shaper = text.NewShaper(text.WithCollection(faces))
	} else {
		th.Shaper = text.NewShaper()
	}
	th.Face = font.Typeface(lat + ", " + cn + ", sans-serif")
	return th
}

type hit struct {
	dragTop                          int
	moved                            bool
	shiftStart                       time.Time
	shiftPrev, shiftNow, shiftTarget int
	hoverMotion, pressMotion         spring
	releaseAt                        time.Time
	bounds                           R
	rendered                         int
	scrollMotion                     spring
	goal                             float64
	wheel                            time.Time
	released                         bool
	startX, startY, x, y             float64
	over, held, clicked, secondary   bool
	pressAt, enter                   time.Time
	frame                            uint64
	frac                             float64
}
type iconKey struct {
	name  string
	size  int
	color C
}
type typeKey struct {
	style                                 textStyle
	value                                 string
	size, width, height, alignment, lines int
	bold                                  bool
	color                                 C
	scale, sp                             float32
}
type composedText struct {
	call   op.CallOp
	height int
	frame  uint64
}
type UI struct {
	labelWidths map[measureKey]int
	theatre     theatreState
	login       *loginForm
	detail      sleeveDetail
	visual      transitions
	types       map[typeKey]*composedText
	motionFrame uint64
	anchor      R
	lineset     map[iconKey]paint.ImageOp
	panel       panelState
	deck        deckState
	blocked     bool
	stage       playerStage
	choices     []action
	optionTitle string
	listChoices []Card
	Core
	g                                 layout.Context
	th                                *material.Theme
	W, H                              int
	scale                             float32
	hits                              map[string]*hit
	icons                             map[iconKey]*widget.Icon
	imgs                              *Artwork
	playlistImages                    playlistCovers
	frame                             uint64
	search, input, filter             widget.Editor
	focus                             string
	intent                            func()
	toast                             string
	until                             time.Time
	shown                             []T
	shownSource                       *T
	shownCount                        int
	shownSorted                       bool
	shownTerm                         string
	drawer                            string
	menuTrack                         T
	popupTime                         time.Time
	full, overlay, selecting, sorting bool
	playerTab                         string
	lyricOffset                       int
	lyricManual                       time.Time
	margin, top, viewH                int
	modalScroll, queueScroll          int
	hero                              int
	selection                         []T
	inspect                           albumCheck
	removing                          bool
	confirmTitle, confirmInfo         string
	confirmAction                     func()
	editTitle, editHint               string
	submitEdit                        func(string)
	tip                               string
	tipAt                             R
	volumeBefore                      float64
	lastUse                           time.Time
	playArt                           string
	trackTime                         time.Time
}

func (u *UI) p(x int) int { return int(math.Round(float64(x) * float64(u.scale))) }
func (u *UI) px(r R) image.Rectangle {
	return image.Rect(u.p(r.x), u.p(r.y), u.p(r.x+r.w), u.p(r.y+r.h))
}
func (u *UI) round(r R, rad int) clip.RRect {
	return clip.UniformRRect(u.px(r), u.p(max(0, min(rad, r.w/2, r.h/2))))
}
func (u *UI) box(r R, rad int, c C) {
	if r.w <= 0 || r.h <= 0 || c.A == 0 {
		return
	}
	if rad <= 0 {
		paint.FillShape(u.g.Ops, c, clip.Rect(u.px(r)).Op())
		return
	}
	paint.FillShape(u.g.Ops, c, u.round(r, rad).Op(u.g.Ops))
}
func (u *UI) line(x1, y1, x2, y2 int, c C) {
	paint.FillShape(u.g.Ops, c, clip.Rect(image.Rect(u.p(x1), u.p(y1), max(u.p(x1)+1, u.p(x2)), max(u.p(y1)+1, u.p(y2)))).Op())
}
func (u *UI) gradient(r R, rad int, a, b C, vertical bool) {
	if rad > 0 {
		defer u.round(r, rad).Push(u.g.Ops).Pop()
	} else {
		defer clip.Rect(u.px(r)).Push(u.g.Ops).Pop()
	}
	x1, y1 := float32(u.p(r.x)), float32(u.p(r.y))
	x2, y2 := x1+float32(u.p(r.w)), y1
	if vertical {
		x2 = x1
		y2 += float32(u.p(r.h))
	}
	paint.LinearGradientOp{Stop1: f32.Pt(x1, y1), Stop2: f32.Pt(x2, y2), Color1: a, Color2: b}.Add(u.g.Ops)
	paint.PaintOp{}.Add(u.g.Ops)
}
func (u *UI) text(r R, s string, size int, c C, bold bool, align ...int) {
	u.label(r, s, size, c, bold, 1, align...)
}
func (u *UI) label(r R, s string, size int, c C, bold bool, lines int, align ...int) {
	if s == "" || r.w <= 0 || r.h <= 0 {
		return
	}
	style := bodyText
	if bold && size >= 23 {
		style = displayText
	}
	u.typeset(r, s, size, c, bold, lines, style, align...)
}
func (u *UI) typeset(r R, s string, size int, c C, bold bool, lines int, style textStyle, align ...int) {
	if s == "" || r.w <= 0 || r.h <= 0 {
		return
	}
	u.rawTypeset(r, tr(s), size, c, bold, lines, style, align...)
}
func tr(s string) string { return locale.Text(s) }
func (u *UI) mediaText(r R, s string, size int, c C, bold bool, align ...int) {
	if s == "未知艺人" || s == "未命名" {
		s = tr(s)
	}
	style := bodyText
	if bold && size >= 23 {
		style = displayText
	}
	u.rawTypeset(r, s, size, c, bold, 1, style, align...)
}
func (u *UI) rawTypeset(r R, s string, size int, c C, bold bool, lines int, style textStyle, align ...int) {
	if s == "" || r.w <= 0 || r.h <= 0 {
		return
	}
	s = normalizeSpacing(s)
	alignment := 0
	if len(align) > 0 {
		alignment = align[0]
	}
	k := typeKey{style, s, size, r.w, r.h, alignment, lines, bold, c, u.scale, u.g.Metric.PxPerSp}
	rec := u.types[k]
	if rec == nil {
		if u.types == nil {
			u.types = make(map[typeKey]*composedText)
		}
		if len(u.types) >= 640 {
			for id, old := range u.types {
				if old.frame+2 < u.frame {
					delete(u.types, id)
				}
			}
			if len(u.types) >= 640 {
				clear(u.types)
			}
		}
		rec = u.composeText(k)
		u.types[k] = rec
	}
	rec.frame = u.frame
	defer clip.Rect(u.px(r)).Push(u.g.Ops).Pop()
	defer op.Offset(image.Pt(u.p(r.x), u.p(r.y)+(u.p(r.h)-rec.height)/2)).Push(u.g.Ops).Pop()
	rec.call.Add(u.g.Ops)
}

// Only static labels are recorded. Their clip and offset are replayed at the
// current position, so scrolling does not reshape text or cache pointer input.
func (u *UI) composeText(k typeKey) *composedText {
	size, c, bold, lines := k.size, k.color, k.bold, k.lines
	r := R{0, 0, k.width, k.height}
	l := material.Label(u.th, unit.Sp(size), strings.ReplaceAll(k.value, "\n", " "))
	l.MaxLines = lines
	l.Color = c
	if bold {
		l.Font.Weight = font.Bold
		if size <= 16 {
			l.Font.Weight = font.SemiBold
		}
	}
	l.Font = u.fontFor(k.style, l.Font)
	// Shape once to cut at a cluster boundary. Keep punctuation at the visual end
	// even when a title mixes scripts, numerals, and right-to-left runs.
	if lines == 1 && utf8.RuneCountInString(l.Text)*size >= r.w {
		fontPx := u.g.Sp(l.TextSize)
		sh := u.th.Shaper
		sh.LayoutString(text.Parameters{Font: l.Font, PxPerEm: fixed.I(fontPx), MaxWidth: 1 << 20, Locale: u.g.Locale}, l.Text)
		x, cut := fixed.Int26_6(0), 0
		for {
			g, ok := sh.NextGlyph()
			if !ok {
				break
			}
			x += g.Advance
			if x.Ceil()+fontPx+1 <= u.p(r.w) {
				cut += int(g.Runes)
			}
			if x.Ceil() > u.p(r.w) {
				rs := []rune(l.Text)
				l.Text = strings.TrimSpace(string(rs[:min(len(rs), cut)])) + "…"
				break
			}
		}
	}
	if k.alignment == 1 {
		l.Alignment = text.Middle
	} else if k.alignment == 2 {
		l.Alignment = text.End
	}
	g := u.g
	g.Ops = new(op.Ops)
	g.Constraints.Max = image.Pt(u.p(r.w), u.p(r.h))
	g.Constraints.Min = image.Pt(u.p(r.w), 0)
	rec := op.Record(g.Ops)
	d := l.Layout(g)
	return &composedText{call: rec.Stop(), height: d.Size.Y}
}
func (u *UI) icon(r R, k string, s int, c C) {
	if k == "" {
		return
	}
	if u.lineGlyph(r, k, s, c) {
		return
	}
	code := iconKey{k, s, c}
	ic := u.icons[code]
	if ic == nil {
		if len(u.icons) >= 220 {
			clear(u.icons)
		}
		var e error
		ic, e = widget.NewIcon(glyphs[k])
		if e != nil {
			return
		}
		u.icons[code] = ic
	}
	g := u.g
	g.Constraints = layout.Exact(image.Pt(u.p(s), u.p(s)))
	defer op.Offset(image.Pt(u.p(r.x)+(u.p(r.w)-u.p(s))/2, u.p(r.y)+(u.p(r.h)-u.p(s))/2)).Push(g.Ops).Pop()
	ic.Layout(g, c)
}
func (u *UI) image(r R, rad int, im paint.ImageOp) {
	if im.Size().X < 1 {
		return
	}
	g := u.g
	defer u.round(r, rad).Push(g.Ops).Pop()
	defer op.Offset(u.px(r).Min).Push(g.Ops).Pop()
	g.Constraints = layout.Exact(u.px(r).Size())
	widget.Image{Src: im, Fit: widget.Cover, Position: layout.Center, Scale: 1}.Layout(g)
}
func (u *UI) cover(r R, rad int, url string) *art {
	return u.paintCover(r, rad, u.imgs.get(url))
}
func (u *UI) paintCover(r R, rad int, a *art) *art {
	if a != nil && a.pic.Size().X > 0 {
		u.image(r, rad, a.pic)
		if !a.arrived.IsZero() {
			if f := u.anim(a.arrived, 210); f < 1 {
				u.box(r, rad, alpha(base, byte(238*(1-f))))
			} else {
				a.arrived = time.Time{}
			}
		}
	} else {
		u.gradient(r, rad, rgb(0xeeeae3), rgb(0xe2dfd7), true)
		u.icon(r, "music", min(47, r.w/3), alpha(sub, 128))
	}
	return a
}
func (u *UI) later(t time.Time) { u.g.Execute(op.InvalidateCmd{At: t}) }

// Ask Gio for its next display tick during active animation only. Timed
// invalidations remain for deadlines and paused/idle playback.
func (u *UI) nextFrame() {
	if u.motionFrame != u.frame || u.frame == 0 {
		u.motionFrame = u.frame
		u.g.Execute(op.InvalidateCmd{})
	}
}
func (u *UI) anim(start time.Time, ms int) float64 {
	if start.IsZero() || u.db.ReduceMotion {
		return 1
	}
	v := u.g.Now.Sub(start).Seconds() * 1000 / float64(ms)
	v = min(1, max(0, v))
	if v < 1 {
		u.nextFrame()
	}
	return 1 - (1-v)*(1-v)*(1-v)
}
func (u *UI) target(id string) *hit {
	h := u.hits[id]
	if h == nil {
		h = &hit{}
		u.hits[id] = h
	}
	if h.frame+1 < u.frame {
		*h = hit{}
	}
	h.frame = u.frame
	h.moved = false
	h.released = false
	h.clicked = false
	h.secondary = false
	return h
}
func (u *UI) hot(id string, r R, tip string) *hit {
	if u.blocked || (u.drawer != "" && !u.overlay) || r.w <= 0 || r.h <= 0 {
		return &hit{}
	}
	h := u.target(id)
	h.bounds = r

	for {
		kind := pointer.Press | pointer.Release | pointer.Enter | pointer.Leave | pointer.Drag | pointer.Cancel
		if id == "barseek" || id == "timeline" || strings.HasPrefix(id, "card:") || strings.HasPrefix(id, "hot:") || strings.HasPrefix(id, "q:") {
			kind |= pointer.Move
		}
		e, ok := u.g.Event(pointer.Filter{Target: h, Kinds: kind})
		if !ok {
			break
		}
		ev := e.(pointer.Event)
		h.x, h.y = float64(ev.Position.X/u.scale), float64(ev.Position.Y/u.scale)
		h.frac = min(1, max(0, float64(ev.Position.X)/float64(max(1, u.p(r.w)))))
		switch ev.Kind {
		case pointer.Enter:
			h.over = true
			h.enter = u.g.Now
		case pointer.Leave:
			h.over = false
		case pointer.Drag:
			h.moved = true
		case pointer.Press:
			u.anchor = r
			if r.w > 165 {
				u.anchor = R{r.x + int(h.x), r.y + int(h.y), 1, 1}
			}
			h.startX, h.startY = h.x, h.y
			if ev.Buttons == pointer.ButtonSecondary {
				h.secondary = true
			} else {
				h.held = true
				h.pressAt = u.g.Now
			}
		case pointer.Release:
			if h.held {
				h.releaseAt = u.g.Now
			}
			h.released = h.held
			h.clicked = h.held && (h.over || ev.Source == pointer.Touch || id == "barseek" || id == "barvolume" || id == "timeline" || id == "sleeve")
			h.held = false
		case pointer.Cancel:
			h.held = false
			h.over = false
		}
	}
	defer op.Offset(u.px(r).Min).Push(u.g.Ops).Pop()
	defer clip.Rect{Max: u.px(r).Size()}.Push(u.g.Ops).Pop()
	event.Op(u.g.Ops, h)
	switch id {
	case "dialog", "scrim", "qOutside", "qBackground":
		pointer.CursorDefault.Add(u.g.Ops)
	case "timeline", "barseek", "barvolume":
		pointer.CursorColResize.Add(u.g.Ops)
	default:
		pointer.CursorPointer.Add(u.g.Ops)
	}
	if tip != "" {
		semantic.LabelOp(tr(tip)).Add(u.g.Ops)
	}
	if h.over && tip != "" {
		then := h.enter.Add(580 * time.Millisecond)
		if then.Before(u.g.Now) {
			u.tip = tip
			u.tipAt = r
		} else {
			u.later(then)
		}
	}
	return h
}
func (u *UI) hover(h *hit) float64 {
	return u.easeSwitch(&h.hoverMotion, h.over, 38)
}
func (u *UI) press(h *hit) float64 {
	if h.released && h.pressMotion.x < .32 && !u.db.ReduceMotion {
		h.pressMotion.x = .32
		h.pressMotion.v = 9
		h.pressMotion.at = u.g.Now
	}
	return u.easeSwitch(&h.pressMotion, h.held, 60)
}
func (u *UI) button(id string, r R, k, tip string, sz int, c C, fn func()) {
	h := u.hot(id, r, tip)
	if a := u.hover(h); a > 0 {
		hoverColor := fg
		if u.theatre.active && !u.overlay {
			hoverColor = ink
		}
		u.box(r, r.h/2, alpha(hoverColor, byte(22*a)))
		if c == sub || c == dim {
			c = fg
		}
	}
	defer u.zoomAt(r, 1-.13*u.press(h))()
	u.icon(r, k, sz, c)
	if h.clicked {
		u.intent = fn
	}
}
func (u *UI) pill(id string, r R, k, s string, main bool, fn func()) {
	label := tr(s)
	size := 13
	tw := u.labelWidth(label, size, bodyText)
	if k != "" && tw+40 > r.w {
		size = 12
		tw = u.labelWidth(label, size, bodyText)
	}
	// Keep a real gap between the glyph and the translated label. Prefer
	// the complete action name when a compact pill cannot fit both.
	if tw+36 > r.w {
		k = ""
	}
	tip := ""
	if tw+8 > r.w {
		tip = s
	}
	h := u.hot(id, r, tip)
	fill, txt := raised, fg
	if main {
		fill = fg
		txt = ink
	}
	if main {
		fill = mix(fill, accent, u.hover(h))
	} else {
		fill = mix(fill, fg, .09*u.hover(h))
	}
	defer u.zoomAt(r, 1-.045*u.press(h))()
	u.box(r, 10, fill)
	if k != "" {
		left := r.x + (r.w-tw-26)/2
		u.icon(R{left, r.y, 20, r.h}, k, 18, txt)
		r.x, r.w = left+26, tw
	} else {
		r.x, r.w = r.x+4, r.w-8
	}
	u.rawTypeset(r, label, size, txt, true, 1, bodyText, 1)
	if h.clicked {
		u.intent = fn
	}
}
func (u *UI) bar(id string, r R, f float64, fn func(float64), c C) {
	hint := ""
	if id == "volume" {
		hint = fmt.Sprintf("音量 %.0f%%", f*100)
	}
	h := u.hot("bar"+id, r, hint)
	if h.held || h.clicked {
		f = h.frac
	}
	strength := u.hover(h)
	if h.held {
		strength = 1
	}
	thick := 4 + int(math.Round(2*strength))
	b := R{r.x, r.y + (r.h-thick)/2, r.w, thick}
	rail := fg
	if u.theatre.active && !u.overlay {
		rail = ink
	}
	u.box(b, 4, alpha(rail, 48))
	b.w = int(float64(b.w) * max(0, min(1, f)))
	u.box(b, 4, c)
	if rad := int(math.Round(6 * strength)); rad > 0 {
		u.box(R{b.x + b.w - rad, r.y + r.h/2 - rad, rad * 2, rad * 2}, rad, c)
	}
	if h.clicked {
		u.intent = func() { fn(f) }
	} else if h.held && id == "volume" {
		fn(f)
	}
}
func (u *UI) scroll(id string, r R, offset *int, limit int, content func(int)) {
	maxScroll := max(0, limit-r.h)
	*offset = min(maxScroll, max(0, *offset))
	defer clip.Rect(u.px(r)).Push(u.g.Ops).Pop()
	// Keep fractional wheel input and velocity across events. Small trackpad
	// deltas already include momentum and should follow the finger directly.
	residual := 0.
	if !u.blocked && (u.drawer == "" || u.overlay) {
		h := u.target("scroll" + id)
		if h.rendered != *offset || h.wheel.IsZero() || id == "lyric" || u.db.ReduceMotion {
			h.scrollMotion = spring{x: float64(*offset)}
			h.goal = float64(*offset)
		}
		h.goal = min(float64(maxScroll), max(0., h.goal))
		for {
			ev, ok := u.g.Event(pointer.Filter{Target: h, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -100000, Max: 100000}})
			if !ok {
				break
			}
			d := float64(ev.(pointer.Event).Scroll.Y / u.scale)
			if d == 0 {
				continue
			}
			if u.theatre.active {
				u.theatre.lastInput = u.g.Now
				u.nextFrame()
			}
			if (h.goal-h.scrollMotion.x)*d < 0 {
				h.goal = h.scrollMotion.x
				h.scrollMotion.v = 0
			}
			h.goal = min(float64(maxScroll), max(0., h.goal+d))
			if id == "lyric" || u.db.ReduceMotion || math.Abs(d) < 16 {
				h.scrollMotion = spring{x: h.goal}
			}
			h.wheel = u.g.Now
			if id == "lyric" {
				u.lyricManual = u.g.Now.Add(4 * time.Second)
			}
		}
		curr := min(float64(maxScroll), max(0., u.follow(&h.scrollMotion, h.goal, 41, .18)))
		*offset = int(math.Round(curr))
		residual = float64(*offset) - curr
		h.rendered = *offset
		event.Op(u.g.Ops, h)
	}
	if maxScroll == 0 {
		content(r.y - *offset)
		return
	}
	bh := min(r.h, max(32, r.h*r.h/limit))
	br := R{r.x + r.w - 12, r.y, 12, r.h}
	h := u.target("scrollbar" + id)
	enable := !u.blocked && (u.drawer == "" || u.overlay)
	if enable {
		for {
			e, ok := u.g.Event(pointer.Filter{Target: h, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Leave})
			if !ok {
				break
			}
			p := e.(pointer.Event)
			py := int(p.Position.Y/u.scale) - r.y
			switch p.Kind {
			case pointer.Release, pointer.Cancel:
				h.held = false
				continue
			case pointer.Leave:
				h.over = false
				continue
			case pointer.Enter:
				h.over = true
				continue
			case pointer.Press:
				h.held = true
				h.dragTop = py - (r.h-bh)*(*offset)/maxScroll
				if h.dragTop < 0 || h.dragTop > bh {
					h.dragTop = bh / 2
				}
			}
			*offset = max(0, min(maxScroll, (py-h.dragTop)*maxScroll/max(1, r.h-bh)))
			u.hits["scroll"+id].wheel = time.Time{}
			residual = 0
			if id == "lyric" {
				u.lyricManual = u.g.Now.Add(4 * time.Second)
			}
		}
	}
	back := u.floatBy(0, residual)
	content(r.y - *offset)
	back()
	if enable {
		st := clip.Rect(u.px(br)).Push(u.g.Ops)
		event.Op(u.g.Ops, h)
		st.Pop()
	}
	strength := u.hover(h)
	if h.held {
		strength = 1
	}
	width := 4 + int(3*strength)
	color := alpha(fg, byte(45+72*strength))
	if u.theatre.active && !u.overlay {
		if id == "lyric" && !h.held && !h.over {
			return
		}
		color = alpha(ink, byte((50+65*strength)*u.theatre.chrome.x))
	}
	u.box(R{r.x + r.w - 3 - width, r.y + (r.h-bh)*(*offset)/maxScroll, width, bh}, 4, color)
}
func (u *UI) editor(id string, r R, e *widget.Editor, hint string, submit func()) {
	g := u.g
	if u.blocked || (u.drawer != "" && !u.overlay) {
		g = g.Disabled()
	}
	if u.focus == id {
		g.Execute(key.FocusCmd{Tag: e})
		u.focus = ""
	}
	for {
		ev, ok := e.Update(g)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			u.intent = submit
		case widget.ChangeEvent:
			if id == "filter" {
				u.screen.Offset = 0
				u.later(g.Now)
			}
		}
	}
	if g.Focused(e) {
		u.box(r, 11, alpha(accent, 115))
		u.box(r.shrink(1), 10, side)
	} else {
		u.box(r, 11, base)
	}
	pad := 17
	if id == "search" {
		u.icon(R{r.x + 8, r.y, 32, r.h}, "search", 19, sub)
		pad = 44
	}
	ed := material.Editor(u.th, e, tr(hint))
	ed.TextSize = 14
	ed.HintColor = dim
	if id == "login-code" && e.Len() > 0 {
		ed.TextSize = 22
	}
	if id == "search" && r.w < 275 {
		ed.TextSize = 13
	}
	tail := 18
	if id == "search" && e.Text() != "" {
		tail = 39
	} else if id == "search" && r.w >= 326 && !g.Focused(e) {
		tail = 66
	}
	if e.Len() == 0 && u.labelWidth(ed.Hint, int(ed.TextSize), bodyText) > r.w-pad-tail {
		switch id {
		case "search":
			ed.Hint = tr("搜索音乐")
			if u.labelWidth(ed.Hint, int(ed.TextSize), bodyText) > r.w-pad-tail {
				ed.Hint = tr("搜索")
			}
		case "filter":
			ed.Hint = tr("筛选")
		}
	}
	g.Constraints.Max = image.Pt(u.p(max(1, r.w-pad-tail)), u.p(r.h-4))
	g.Constraints.Min = image.Pt(g.Constraints.Max.X, 0)
	m := op.Record(g.Ops)
	d := ed.Layout(g)
	call := m.Stop()
	defer op.Offset(image.Pt(u.p(r.x+pad), u.p(r.y)+(u.p(r.h)-d.Size.Y)/2)).Push(g.Ops).Pop()
	call.Add(g.Ops)
}
