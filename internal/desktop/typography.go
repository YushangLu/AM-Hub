package desktop

import (
	"gioui.org/font"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"
	"math"
	"strings"
)

var spacing = strings.NewReplacer("\u00a0", " ", "\u202f", " ", "\u2007", " ", "\u200b", "", "\ufeff", "")

func normalizeSpacing(s string) string {
	if !strings.ContainsAny(s, "\u00a0\u202f\u2007\u200b\ufeff") {
		return s
	}
	return spacing.Replace(s)
}

type measureKey struct {
	value     string
	size      int
	style     textStyle
	scale, sp float32
}

func (u *UI) labelWidth(s string, size int, style textStyle) int {
	k := measureKey{s, size, style, u.scale, u.g.Metric.PxPerSp}
	if n, ok := u.labelWidths[k]; ok {
		return n
	}
	if u.labelWidths == nil || len(u.labelWidths) > 512 {
		u.labelWidths = map[measureKey]int{}
	}
	f := font.Font{Typeface: u.th.Face, Weight: font.Bold}
	if size <= 16 {
		f.Weight = font.SemiBold
	}
	f = u.fontFor(style, f)
	sh := u.th.Shaper
	sh.LayoutString(text.Parameters{Font: f, PxPerEm: fixed.I(u.g.Sp(unit.Sp(size))), MaxWidth: 1 << 20, Locale: u.g.Locale}, normalizeSpacing(s))
	var width fixed.Int26_6
	for {
		g, ok := sh.NextGlyph()
		if !ok {
			break
		}
		width += g.Advance
	}
	n := int(math.Ceil(float64(width.Ceil())/float64(u.scale))) + 1
	u.labelWidths[k] = n
	return n
}
