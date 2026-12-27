package desktop

import (
	"math"
	"strings"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/YushangLu/AM-Hub/internal/player"
	"golang.org/x/image/math/fixed"
)

// Locate the light along the original text. A wrapped phrase keeps one
// continuous clock. Plain LRC gets a single sweep ending at the next line.
func sungPosition(line player.Line, runes int, pos, end float64) float64 {
	if runes == 0 || pos < line.At {
		return 0
	}
	if end <= line.At {
		end = line.At + 5
	}
	from, t := 0, line.At
	for _, cue := range line.Cues {
		if cue.At < t || cue.At > end || cue.Rune < from || cue.Rune > runes {
			continue
		}
		if cue.At > pos {
			return float64(from) + float64(cue.Rune-from)*(pos-t)/(cue.At-t)
		}
		from, t = cue.Rune, cue.At
	}
	if pos >= end || end <= t {
		return float64(runes)
	}
	return float64(from) + float64(runes-from)*(pos-t)/(end-t)
}

// Paint the shaped glyph outlines, keeping kerning, ligatures, marks and
// line breaks. Only the current phrase needs separate moving clusters.
func (u *UI) paintSungLine(area R, b *verseBlock, color C, strength float64, centered bool) {
	value := normalizeSpacing(strings.ReplaceAll(b.main, "\n", " "))
	count := utf8.RuneCountInString(value)
	if count == 0 {
		return
	}
	ops := u.g.Ops
	semantic.LabelOp(value).Add(ops)
	line := u.lines[b.index]
	pos, end := u.playbackTime()
	if b.index+1 < len(u.lines) {
		end = u.lines[b.index+1].At
	}
	play := sungPosition(line, count, pos-u.lyricShift, end)
	moving := strength > 0 && !u.db.ReduceMotion && count <= 200
	face := u.fontFor(b.style, font.Font{Typeface: u.th.Face, Weight: font.Bold})
	em := u.g.Sp(unit.Sp(b.size))
	params := text.Parameters{Font: face, PxPerEm: fixed.I(em), MaxWidth: u.p(area.w), MinWidth: u.p(area.w), Locale: u.g.Locale}
	if centered {
		params.Alignment = text.Middle
	}
	sh := u.th.Shaper
	sh.LayoutString(params, value)
	// Pearl white at the crossing point, warm reflected light in its wake.
	// The unvoiced tail keeps enough contrast even on a grayscale cover.
	col := tint(u.theatre.palette.accent)
	wake := mix(col, ink, .51)
	tail := mix(tint(u.theatre.palette.top), ink, .78)
	width := min(3.2, max(1.25, float64(count)*.14))
	light := func(x float64) C {
		d := (x - play) / width
		base := mix(wake, tail, .5+.5*math.Tanh(d*2.1))
		base = mix(base, ink, bell(d*.96))
		base.A = color.A
		return mix(color, base, strength)
	}
	var storage [64]text.Glyph
	group := storage[:0]
	offset := 0
	for {
		g, ok := sh.NextGlyph()
		if !ok {
			break
		}
		group = append(group, g)
		if g.Flags&text.FlagLineBreak == 0 && !(g.Flags&text.FlagClusterBreak != 0 && (moving || len(group) >= 60)) {
			continue
		}
		start := group[0]
		x, y := float32(u.p(area.x))+float32(start.X)/64, float32(u.p(area.y))+float32(start.Y)
		sx, skew, fade := 1., 0., 1.
		if moving {
			mid := float64(offset) + float64(g.Runes)*.5
			l := u.theatre.field.levels
			// The highlight and the crest use the same sung grapheme.
			roll := bell((mid - play) / width)
			rise := (.042 + .059*l.Attack + .031*l.Treble) * roll * strength
			y -= float32(rise * float64(em))
			if !u.g.Now.Before(u.lyricManual) {
				entry, exit := u.letterTurn(line.At, pos-u.lyricShift, end, mid/float64(count))
				x += float32((.36*entry - .25*exit) * float64(em))
				skew = .31*entry - .18*exit + .052*(mid-play)/width*roll
				sx = 1 - .23*entry - .14*exit + .035*roll
				fade = 1 - .66*entry - .73*exit
			}
		}
		transform := f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(float32(sx), 1)).Shear(f32.Point{}, float32(skew), 0).Offset(f32.Pt(x, y))
		trans := op.Affine(transform).Push(ops)
		shape := clip.Outline{Path: sh.Shape(group)}.Op().Push(ops)
		if moving {
			a, c := light(float64(offset)), light(float64(offset+int(g.Runes)))
			a.A = byte(float64(a.A) * fade)
			c.A = byte(float64(c.A) * fade)
			if g.Flags&text.FlagTowardOrigin != 0 {
				a, c = c, a
			}
			dx := max(float32(1), float32(g.X+g.Advance-start.X)/64)
			paint.LinearGradientOp{Stop1: f32.Pt(0, -float32(em)*.42), Stop2: f32.Pt(dx, -float32(em)*.50), Color1: a, Color2: c}.Add(ops)
		} else {
			paint.ColorOp{Color: color}.Add(ops)
		}
		paint.PaintOp{}.Add(ops)
		shape.Pop()
		if bitmaps := sh.Bitmaps(group); bitmaps != (op.CallOp{}) {
			bitmaps.Add(ops)
		}
		trans.Pop()
		offset += int(g.Runes)
		group = group[:0]
	}
}
