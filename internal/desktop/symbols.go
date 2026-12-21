package desktop

import (
	"gioui.org/op"
	"gioui.org/op/paint"
	"image"
	"math"
)

// The primary controls use the same 24-unit drawing grid. Strokes have
// round ends. Cache at device resolution, including fractional DPI scales.
type pathSegment struct{ x, y, dx, dy, inv, r float64 }

func symbol(k string) []pathSegment {
	var segments []pathSegment
	weight := 1.72
	line := func(p ...float64) {
		for i := 2; i < len(p); i += 2 {
			x, y := p[i-2], p[i-1]
			dx, dy := p[i]-x, p[i+1]-y
			segments = append(segments, pathSegment{x, y, dx, dy, 1 / math.Max(.000001, dx*dx+dy*dy), weight / 2})
		}
	}
	arc := func(cx, cy, rx, ry, start, end float64) {
		steps := int(math.Ceil(math.Abs(end-start) / 13))
		x, y := 0., 0.
		for i := 0; i <= steps; i++ {
			a := (start + (end-start)*float64(i)/float64(steps)) * math.Pi / 180
			xx, yy := cx+rx*math.Cos(a), cy+ry*math.Sin(a)
			if i > 0 {
				line(x, y, xx, yy)
			}
			x, y = xx, yy
		}
	}
	dot := func(x, y float64) { line(x, y, x, y) }
	switch k {
	case "artist", "profile":
		arc(12, 7.5, 4, 4, 0, 360)
		arc(12, 20.8, 8, 6, -180, 0)
		line(4, 20.8, 20, 20.8)
	case "set", "options":
		line(3, 7, 6, 7)
		line(11, 7, 21, 7)
		arc(8.5, 7, 2.5, 2.5, 0, 360)
		line(3, 17, 13, 17)
		line(18, 17, 21, 17)
		arc(15.5, 17, 2.5, 2.5, 0, 360)
	case "grip":
		weight = 2.15
		for _, y := range []float64{7, 12, 17} {
			dot(10, y)
			dot(14, y)
		}
	case "box":
		line(3, 6, 5, 8, 8, 4)
		line(11, 6, 21, 6)
		line(11, 12, 21, 12)
		line(11, 18, 21, 18)
		line(3, 16, 5, 18, 8, 14)
	case "more":
		weight = 3.6
		dot(5, 12)
		dot(12, 12)
		dot(19, 12)
	case "left":
		line(15, 5.5, 8.5, 12, 15, 18.5)
	case "right":
		line(9, 5.5, 15.5, 12, 9, 18.5)
	case "down":
		line(5.5, 9, 12, 15.5, 18.5, 9)
	case "up":
		line(5.5, 15, 12, 8.5, 18.5, 15)
	case "back":
		line(11, 5, 4, 12, 11, 19)
		line(4, 12, 21, 12)
	case "close":
		line(5, 5, 19, 19)
		line(19, 5, 5, 19)
	case "search":
		arc(10, 10, 6.8, 6.8, 0, 360)
		line(15, 15, 21, 21)
	case "list":
		line(3, 5, 21, 5)
		line(3, 12, 12, 12)
		line(3, 19, 12, 19)
		line(16.5, 11, 22, 15, 16.5, 19, 16.5, 11)
	case "download":
		line(12, 3, 12, 15)
		line(7, 10, 12, 15, 17, 10)
		line(3, 15, 3, 19, 4, 20, 20, 20, 21, 19, 21, 15)
	case "plus":
		line(4, 12, 20, 12)
		line(12, 4, 12, 20)
	case "automix":
		line(2, 12, 4, 12, 7, 5, 11, 19, 15, 5, 18, 15, 20, 12, 22, 12)
	case "shuffle":
		line(3, 6, 6, 6, 8.5, 8.5)
		line(3, 18, 6, 18, 16, 6, 21, 6)
		line(17.7, 2.7, 21, 6, 17.7, 9.3)
		line(13.6, 15, 16, 18, 21, 18)
		line(17.7, 14.7, 21, 18, 17.7, 21.3)
	case "repeat":
		line(3, 12, 3, 9)
		arc(6, 9, 3, 3, 180, 270)
		line(6, 6, 20, 6)
		line(16.7, 2.7, 20, 6, 16.7, 9.3)
		line(21, 12, 21, 15)
		arc(18, 15, 3, 3, 0, 90)
		line(18, 18, 4, 18)
		line(7.3, 14.7, 4, 18, 7.3, 21.3)
	case "loud", "mute":
		line(3, 9, 7, 9, 12, 4.5, 12, 19.5, 7, 15, 3, 15, 3, 9)
		if k == "loud" {
			arc(12, 12, 5, 5, -45, 45)
			arc(12, 12, 9, 9, -45, 45)
		} else {
			line(16, 9, 22, 15)
			line(16, 15, 22, 9)
		}
	case "heart":
		arc(7.5, 9.3, 5, 5, 141, 335)
		arc(16.5, 9.3, 5, 5, 205, 399)
		line(3.61, 12.45, 5.4, 14.7, 12, 20.3, 18.6, 14.7, 20.39, 12.45)
	case "check":
		line(4, 12, 9, 17, 20, 6)
	case "audio":
		for j, h := range []float64{2, 5, 9, 6, 3} {
			x := float64(4 + j*4)
			line(x, 12-h, x, 12+h)
		}
	case "disc":
		arc(12, 12, 9, 9, 0, 360)
		arc(12, 12, 2, 2, 0, 360)
		arc(12, 12, 5.7, 5.7, 188, 254)
		arc(12, 12, 5.7, 5.7, 8, 74)
	case "open":
		line(11, 4, 4, 4, 4, 20, 20, 20, 20, 13)
		line(15, 3, 21, 3, 21, 9)
		line(21, 3, 11, 13)
	case "folder":
		line(3, 5, 9, 5, 11, 7, 21, 7, 21, 19, 3, 19, 3, 5)
		line(3, 10, 21, 10)
	case "history":
		arc(12, 12, 9, 9, -145, 155)
		line(4, 3, 4, 8, 9, 8)
		line(12, 7, 12, 12, 16, 14)
	}
	return segments
}
func rasterSymbol(lines []pathSegment, n int, c C) paint.ImageOp {
	im := image.NewRGBA(image.Rect(0, 0, n, n))
	scale := float64(n) / 24
	for _, l := range lines {
		pad := l.r*scale + 1
		x0, y0 := l.x*scale, l.y*scale
		x1, y1 := x0+l.dx*scale, y0+l.dy*scale
		for py := max(0, int(math.Min(y0, y1)-pad)); py < min(n, int(math.Max(y0, y1)+pad)+1); py++ {
			y := (float64(py)+.5)/scale - l.y
			for px := max(0, int(math.Min(x0, x1)-pad)); px < min(n, int(math.Max(x0, x1)+pad)+1); px++ {
				x := (float64(px)+.5)/scale - l.x
				t := max(0., min(1., (x*l.dx+y*l.dy)*l.inv))
				a := int(float64(c.A)*min(1., max(0., .5+scale*(l.r-math.Hypot(x-t*l.dx, y-t*l.dy)))) + .5)
				ix := py*im.Stride + 4*px
				if a > int(im.Pix[ix+3]) {
					im.Pix[ix] = byte(int(c.R) * a / 255)
					im.Pix[ix+1] = byte(int(c.G) * a / 255)
					im.Pix[ix+2] = byte(int(c.B) * a / 255)
					im.Pix[ix+3] = byte(a)
				}
			}
		}
	}
	return paint.NewImageOp(im)
}
func (u *UI) lineGlyph(r R, k string, s int, c C) bool {
	n := u.p(s)
	if n < 1 {
		return true
	}
	key := iconKey{k, n, c}
	pic, ok := u.lineset[key]
	if !ok {
		lines := symbol(k)
		if len(lines) == 0 {
			return false
		}
		if u.lineset == nil || len(u.lineset) >= 280 {
			u.lineset = make(map[iconKey]paint.ImageOp)
		}
		pic = rasterSymbol(lines, n, c)
		u.lineset[key] = pic
	}
	off := op.Offset(image.Pt(u.p(r.x)+(u.p(r.w)-n)/2, u.p(r.y)+(u.p(r.h)-n)/2)).Push(u.g.Ops)
	pic.Add(u.g.Ops)
	paint.PaintOp{}.Add(u.g.Ops)
	off.Pop()
	return true
}
