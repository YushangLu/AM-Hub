package desktop

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// Preserve the vertical order of colours on the sleeve. The most colourful
// small region gets a separate swatch so it isn't lost in a grey average.
type sleevePalette struct{ top, middle, bottom, accent C }

func sampleSleeve(src image.Image) sleevePalette {
	if src == nil || src.Bounds().Empty() {
		return sleevePalette{}
	}
	bounds := src.Bounds()
	type sum struct{ r, g, b, n int }
	var bands [3]sum
	var spots [12]sum
	var best int
	add := func(s *sum, r, g, b, weight int) {
		s.r += r * weight
		s.g += g * weight
		s.b += b * weight
		s.n += weight
	}
	for j := range 24 {
		for i := range 24 {
			r, g, b, a := src.At(bounds.Min.X+(2*i+1)*bounds.Dx()/48, bounds.Min.Y+(2*j+1)*bounds.Dy()/48).RGBA()
			if a < 0x4000 {
				continue
			}
			x, y, z := int(r>>8), int(g>>8), int(b>>8)
			hi, lo := max(x, y, z), min(x, y, z)
			chroma := hi - lo
			add(&bands[j/8], x, y, z, 12+chroma)
			if chroma < 18 {
				continue
			}
			// Group nearby hues before choosing an accent. Ignore isolated pixels.
			angle := math.Atan2(1.732*float64(y-z), float64(2*x-y-z))
			k := (int(math.Round(angle*6/math.Pi)) + 12) % 12
			add(&spots[k], x, y, z, chroma*chroma*hi/255)
			if spots[k].n > spots[best].n {
				best = k
			}
		}
	}
	color := func(s sum) C {
		if s.n == 0 {
			return rgb(0x475464)
		}
		return C{R: byte(s.r / s.n), G: byte(s.g / s.n), B: byte(s.b / s.n), A: 255}
	}
	// Prefer a smaller contrasting highlight over a repeated dominant hue.
	dominant := best
	bestScore := spots[best].n
	for k, spot := range spots {
		d := max(k-dominant, dominant-k)
		weight := spot.n * (1 + min(d, 12-d))
		if spot.n > 4*255*255 && weight > bestScore {
			best, bestScore = k, weight
		}
	}
	p := sleevePalette{color(bands[0]), color(bands[1]), color(bands[2]), color(spots[best])}
	if spots[best].n < 4*255*255 {
		p.accent = mix(p.top, p.bottom, .4)
	}
	return p
}

// A fallback with the same lighting as the jacket view. No substitute
// artwork or invented artist imagery when a file has no embedded cover.
var defaultLight = sleevePalette{rgb(0x727394), rgb(0x306678), rgb(0x20273c), rgb(0xbb8482)}

func (u *UI) sleeveColors(a *art) sleevePalette {
	if a != nil && a.palette.middle.A != 0 {
		return a.palette
	}
	if u.detail.palette.middle.A != 0 {
		return u.detail.palette
	}
	return defaultLight
}

// Normalize the chroma of dark and near-white artwork, then cap the
// brightness where lyrics and controls will be drawn.
func tint(c C) C {
	hi, lo := float64(max(c.R, c.G, c.B)), float64(min(c.R, c.G, c.B))
	saturation := min(.88, (hi-lo)*1.25/max(65., hi))
	channel := func(v byte) byte {
		return byte(210 * (1 - saturation*(hi-float64(v))/max(1., hi-lo)))
	}
	return C{R: channel(c.R), G: channel(c.G), B: channel(c.B), A: 255}
}

// The background is a low-resolution light field, built once per palette.
// It stretches to the viewport, including portrait and ultrawide displays.
func coverLight(p sleevePalette) paint.ImageOp {
	const w, h = 320, 192
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	top, mid, low, glow := tint(p.top), tint(p.middle), tint(p.bottom), tint(p.accent)
	dark := rgb(0x080609)
	for j := range h {
		y := float64(j) / h
		for i := range w {
			x := float64(i) / w
			light := func(cx, cy, sx, sy float64) float64 {
				dx, dy := (x-cx)/sx, (y-cy)/sy
				return math.Exp(-dx*dx - dy*dy)
			}
			// Carry broad bands of the cover past its right edge. The lower
			// corners fall to ink, leaving room for the transport when visible.
			v := y + .13*math.Sin(6*x-.55)
			c := mix(top, mid, (v-.14)*2.7)
			c = mix(c, low, (v-.42)*2.5)
			c = mix(c, low, .84*light(.79, .22, .32, .45))
			c = mix(c, glow, .81*light(.31, .42, .32, .43))
			c = mix(c, glow, .48*light(.97, .82, .30, .36))
			intensity := .042 + .26*light(.055, .52, .28, .31) + .2*light(.14, .06, .38, .33) + .44*light(.337, .4, .227, .37) + .125*light(.98, .21, .23, .35) + .12*light(.52, .81, .25, .2)
			intensity *= 1 - .53*y*y*y
			c = mix(dark, c, intensity)
			lum := (int(c.R)*3 + int(c.G)*6 + int(c.B)) / 10
			limit := 52 + int(58*light(.29, .29, .27, .32))
			if lum > limit {
				c = mix(dark, c, float64(limit-10)/float64(lum-10))
			}
			at := j*img.Stride + 4*i
			img.Pix[at], img.Pix[at+1], img.Pix[at+2], img.Pix[at+3] = c.R, c.G, c.B, 255
		}
	}
	return paint.NewImageOp(img)
}

func (u *UI) backgroundLight(p sleevePalette) {
	t := &u.theatre
	if t.light.Size().X == 0 || t.palette != p {
		t.oldLight = t.light
		t.light = coverLight(p)
		t.field.far, t.field.near = weave(p, false), weave(p, true)
		t.field.glow = poolOfLight(p)
		t.palette = p
		t.lightAt = u.g.Now
	}
	draw := func(im paint.ImageOp) {
		size := u.g.Constraints.Max
		scale := f32.Pt(float32(size.X)/float32(im.Size().X), float32(size.Y)/float32(im.Size().Y))
		defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, scale)).Push(u.g.Ops).Pop()
		im.Add(u.g.Ops)
		paint.PaintOp{}.Add(u.g.Ops)
	}
	if t.oldLight.Size().X != 0 {
		if f := u.anim(t.lightAt, 460); f < 1 {
			draw(t.oldLight)
			defer paint.PushOpacity(u.g.Ops, float32(f)).Pop()
		} else {
			t.oldLight = paint.ImageOp{}
		}
	}
	defer clip.Rect{Max: u.g.Constraints.Max}.Push(u.g.Ops).Pop()
	draw(t.light)
}
