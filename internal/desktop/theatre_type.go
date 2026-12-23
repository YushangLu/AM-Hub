package desktop

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/op"

	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"
)

// Shape with the same fallback faces, scale and wrapping rules as the label.
// Measuring bytes or counting runes undersizes Latin and clips mixed scripts.
func (u *UI) typeExtent(value string, style textStyle, size, width int) (height, lines int) {
	f := font.Font{Typeface: u.th.Face, Weight: font.Bold}
	if size <= 16 {
		f.Weight = font.SemiBold
	}
	sh := u.th.Shaper
	sh.LayoutString(text.Parameters{Font: u.fontFor(style, f), PxPerEm: fixed.I(u.g.Sp(unit.Sp(size))), MaxWidth: u.p(width), MinWidth: u.p(width), Locale: u.g.Locale}, normalizeSpacing(strings.ReplaceAll(value, "\n", " ")))
	for {
		g, ok := sh.NextGlyph()
		if !ok {
			break
		}
		if g.Flags&text.FlagLineBreak != 0 {
			lines++
		}
		height = max(height, int(g.Y)+g.Descent.Ceil())
	}
	return int(math.Ceil(float64(height)/float64(u.scale))) + 2, max(1, lines)
}

type titleLayout struct {
	value               string
	area                R
	style               textStyle
	scale, sp           float32
	size, lines, height int
}

func (u *UI) theatreTitle(l theatreLayout, song T, art bool) {
	title := strings.TrimSpace(first(song.Title, tr("未在播放")))
	r := l.title
	centered := l.stacked || l.solo
	style := figureText
	if strings.ContainsFunc(title, func(r rune) bool {
		return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hangul, r) || unicode.Is(unicode.Katakana, r)
	}) {
		style = verseText
	}
	// Reserve side bearings for the italic capitals and rotated descenders.
	r.x += r.w / 40
	r.w -= r.w / 20
	key := &u.theatre.title
	if key.value != title || key.area != r || key.scale != u.scale || key.sp != u.g.Metric.PxPerSp {
		*key = titleLayout{value: title, area: r, style: style, scale: u.scale, sp: u.g.Metric.PxPerSp}
		maxSize := r.h
		if style == verseText {
			maxSize = max(18, r.h*80/100)
		}
		if !art {
			maxSize = min(maxSize, r.w/3)
		}
		maxLines := 2
		if !art {
			maxLines = 3
		}
		lo, hi := min(17, max(12, r.h/3)), maxSize
		key.size = lo
		extra := 0
		if style == figureText && !centered {
			extra = r.h / 8
		}
		for lo <= hi {
			size := (lo + hi) / 2
			h, n := u.typeExtent(title, style, size, r.w)
			if n <= maxLines && h <= r.h+extra {
				key.size = size
				lo = size + 1
			} else {
				hi = size - 1
			}
		}
		if style == verseText && utf8.RuneCountInString(title) <= 9 {
			// Avoid orphaning one CJK character on a short second line.
			key.size = min(key.size, max(15, (r.w-2)/max(1, utf8.RuneCountInString(title))))
		}
		key.height, key.lines = u.typeExtent(title, style, key.size, r.w)
		if key.lines > maxLines || key.height > r.h+extra {
			key.lines = min(maxLines, max(1, r.h*10/(key.size*14)))
			key.height = r.h
		}
	}
	align := 0
	if centered {
		align = 1
	}
	pivot := f32.Pt(float32(u.p(r.x+r.w/2)), float32(u.p(r.y+r.h/2)))
	angle := -.096
	if centered || key.lines > 1 {
		angle = -.05
	}
	if !art && centered {
		angle = 0
	}
	m := f32.Affine2D{}.Rotate(pivot, float32(angle))
	if style == verseText && !centered {
		m = m.Shear(pivot, -.063, 0)
	}
	defer op.Affine(m).Push(u.g.Ops).Pop()
	where := R{r.x, r.y + (r.h-key.height)/2, r.w, key.height}
	if centered && art {
		where.y -= l.cover.w / 23
	}
	u.rawTypeset(where, title, key.size, mix(ink, u.theatre.palette.accent, .073), true, key.lines, style, align)
}

func (u *UI) theatreCredits(l theatreLayout, song T) {
	r := l.info
	artist, album := strings.Join(strings.Fields(song.Artist), " "), song.Album
	if artist == "未知艺人" {
		artist = tr(artist)
	}
	if artist == "" {
		artist, album = album, ""
	}
	if artist == "" {
		return
	}
	align := 0
	if l.stacked || l.solo {
		align = 1
	}
	size := max(15, min(35, r.w/19, r.h/2))
	small := max(13, size*2/3)
	w := u.labelWidth(artist, size, displayText)
	if album != "" && album != song.Title && album != song.Artist {
		aw := u.labelWidth(album, small, bodyText)
		space := size * 3
		if w+space+aw <= r.w {
			if align == 1 {
				r.x += (r.w - w - space - aw) / 2
			}
			u.rawTypeset(R{r.x, r.y, w + 1, r.h}, artist, size, ink, true, 1, displayText)
			u.line(r.x+w+size*3/4, r.y+r.h/2, r.x+w+space-size*3/4, r.y+r.h/2, alpha(ink, 134))
			u.rawTypeset(R{r.x + w + space, r.y, aw + 1, r.h}, album, small, alpha(ink, 195), false, 1, bodyText)
			return
		}
	}
	lines := 1
	if w > r.w {
		size = max(14, size*4/5)
		if size*3 <= r.h {
			lines = 2
		}
	}
	u.rawTypeset(r, artist, size, ink, true, lines, displayText, align)
}

// Move the type and the baseline together, starting and ending at rest.
func (u *UI) verseEase(start time.Time, ms int) float64 {
	if !u.theatre.active {
		return u.anim(start, ms)
	}
	if start.IsZero() || u.db.ReduceMotion {
		return 1
	}
	t := max(0., u.g.Now.Sub(start).Seconds()/.48)
	if t >= 1 {
		return 1
	}
	u.nextFrame()
	return t * t * (3 - 2*t)
}

type verseBlock struct {
	main, translation                   string
	size, height, sub, subHeight, index int
	style                               textStyle
}

func (u *UI) theatreVerses(v *verseLayout, timed bool) {
	area := v.area
	width := area.w - 22
	size := max(20, min(108, width*11/100, area.h/8))
	if !timed {
		size = max(17, size*2/3)
	}
	v.size = size
	v.blocks = make([]verseBlock, len(u.lines))
	for j, line := range u.lines {
		b := &v.blocks[j]
		// The parser joins different strings sharing a timestamp with this
		// separator. Preserve actual translations. Never synthesize missing text.
		b.main, b.translation, _ = strings.Cut(line.Text, "  /  ")
		b.size, b.index, b.style = size, j, verseText
		if timed {
			b.style = sungText
		}
		var count int
		for {
			b.height, count = u.typeExtent(b.main, b.style, b.size, width)
			if b.translation != "" {
				b.sub = max(13, b.size*45/100)
				b.subHeight, _ = u.typeExtent(b.translation, figureText, b.sub, width)
				b.subHeight += b.size / 8
			}
			if b.size <= 17 || (b.height+b.subHeight <= area.h*39/100 && (count < 2 || b.size <= size*83/100)) {
				break
			}
			b.size = max(17, b.size*9/10)
		}
		gap := max(8, size/3)
		if timed {
			gap = max(gap, area.h/5-b.height-b.subHeight)
		}
		v.edges[j+1] = v.edges[j] + b.height + b.subHeight + gap
	}
}

func (u *UI) drawVerse(b *verseBlock, area, row R, scale, strength, hover float64, timed bool) {
	center := row.y + row.h/2
	edge := min(center-area.y, area.y+area.h-center)
	if edge <= 0 && row.h < area.h {
		return
	}
	distance := math.Abs(float64(center-area.y-area.h/2)) / float64(area.h/2)
	col := alpha(ink, 209)
	stacked := stackedTheatre(u.W, u.H)
	width := area.w - 22
	align := 0
	if timed {
		nearby := max(.0, 1-distance)
		col = mix(alpha(ink, byte(57+125*nearby)), ink, max(strength, hover))
		// Stagger the lines along a shallow arc. The focused line always has
		// the full measured width and the hit rectangles stay stationary.
		if !stacked {
			row.x += int(float64(width) * min(.23, distance*.26) * (1 - scale) * 1.9)
		}
	}
	if edge < row.h/2 && row.h < area.h {
		col.A = byte(float64(col.A) * math.Min(1, float64(edge)/float64(max(1, row.h/2))))
	}
	anchor := row.x
	if stacked {
		align = 1
		row.x += 11
		anchor = row.x + width/2
	}
	pivot := f32.Pt(float32(u.p(anchor)), float32(u.p(center)))
	defer op.Affine(f32.Affine2D{}.Scale(pivot, f32.Pt(float32(scale), float32(scale)))).Push(u.g.Ops).Pop()
	main := R{row.x, center - (b.height+b.subHeight)/2, width, b.height}
	if timed {
		u.paintSungLine(main, b, col, strength, stacked)
	} else {
		u.rawTypeset(main, b.main, b.size, col, true, 0, b.style, align)
	}
	if b.subHeight > 0 {
		sub := mix(col, u.theatre.palette.accent, .14)
		sub.A = byte(int(col.A) * 83 / 100)
		u.rawTypeset(R{row.x, main.y + main.h, width, b.subHeight}, b.translation, b.sub, sub, false, 0, figureText, align)
	}
}
