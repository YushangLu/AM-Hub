package desktop

import (
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"github.com/YushangLu/AM-Hub/internal/player"
)

// Each sheet contains many subpixel strands but costs just one texture.
// Motion bends that texture in screen space, with continuous offsets across
// neighbouring strips. Neither screen size nor frame rate affects texture memory.
type resonance struct {
	far, near                     paint.ImageOp
	bevel                         [4]paint.ImageOp
	glow                          paint.ImageOp
	pulses                        [4]soundPulse
	shift                         [2][41]float64
	driven                        bool
	lastHit, lastAttack, baseline float64
	levels                        player.Levels
	envelope                      [4]spring
	frameAt, lastSound            time.Time
	phase, pos, tx, ty            float64
	waveform                      [256]uint8
}

func (f *resonance) resetTrack() {
	f.levels = player.Levels{}
	f.envelope = [4]spring{}
	f.frameAt, f.lastSound = time.Time{}, time.Time{}
	f.phase, f.pos = 0, -1
	f.waveform = [256]uint8{}
	f.clearPulses()
	f.driven = false
}

func (f *resonance) update(u *UI) {
	if u.db.ReduceMotion {
		f.clearPulses()
		f.driven = false
		f.envelope = [4]spring{}
		f.levels = player.Levels{}
		f.phase, f.tx, f.ty = 0, 0, 0
		return
	}
	// Interpolate between 32 ms audio reports using display time. Never
	// catch up in one jump following a seek, resize or a stalled decoder.
	now := u.g.Now
	dt := now.Sub(f.frameAt).Seconds()
	if f.frameAt.IsZero() {
		dt = 1. / 30
	}
	f.frameAt = now
	dt = min(1./24, max(0., dt))
	ease := 1 - math.Exp(-dt*6)
	f.tx += ease * (u.theatre.tiltX - f.tx)
	f.ty += ease * (u.theatre.tiltY - f.ty)
	if math.Abs(f.tx-u.theatre.tiltX)+math.Abs(f.ty-u.theatre.tiltY) > .01 {
		u.nextFrame()
	}
	st := u.progress
	if !st.Playing || st.Paused || u.buffering {
		return
	}
	if st.Position != f.pos {
		if st.Position < f.pos || st.Position-f.pos > .35 {
			f.clearPulses()
		}
		f.onset(st.Position, st.Levels)
		f.pos, f.lastSound = st.Position, now
	} else if now.Sub(f.lastSound) > 64*time.Millisecond || now.IsZero() {
		return
	}
	// The audio sets the speed of travel. The envelope controls the drape,
	// with continuous velocity through even the sharpest percussion.
	drive := func(i int, value, rate float64) float64 {
		e := &f.envelope[i]
		e.advance(value, rate, dt)
		if value == 0 && e.x < .0005 && math.Abs(e.v) < .003 {
			*e = spring{}
		}
		return e.x
	}
	l := &f.levels
	l.Energy = drive(0, st.Levels.Energy, 5.5)
	l.Bass = drive(1, st.Levels.Bass, 15)
	l.Treble = drive(2, st.Levels.Treble, 12)
	l.Attack = drive(3, st.Levels.Attack, 24)
	f.phase += dt * (.54*math.Sqrt(l.Energy) + .78*l.Bass + .33*l.Treble + 1.19*l.Attack)
	f.bend(dt)
	if st.Duration > 0 {
		k := min(len(f.waveform)-1, max(0, int(st.Position/st.Duration*float64(len(f.waveform)))))
		f.waveform[k] = max(f.waveform[k], byte(255*min(1., st.Levels.Energy)))
	}
}

// Each fold travels along the sheet. The slow layer lifts above the cover,
// the closer one returns under it. Keep the text column almost still.
func (f *resonance) targetLift(x float64, near bool) float64 {
	z, e := f.phase, f.levels
	edge := 1 - .70*bell((x-.67)/.18)
	if near {
		edge *= 1 - .64*bell((x-.305)/.093)
		z = .83*z + 2.1
	}
	swell := (.049 + .044*e.Bass) * math.Sin(z-x*7.3)
	turn := .022 * math.Sin(.71*z+x*11.2)
	detail := (.016*e.Treble + .009*e.Attack) * math.Sin(18*x-1.7*z)
	return edge * (swell + turn + detail + f.wakeAt(x, near))
}

const sheetHeight, sheetMargin = 500, 58

// Deposit light on a smooth sheet at subpixel precision. Crossing strands
// brighten additively. The lyric and credit regions are shaded in the texture.
func weave(p sleevePalette, near bool) paint.ImageOp {
	const w, h = 1600, sheetHeight
	img := image.NewRGBA(image.Rect(0, 0, w, h-2*sheetMargin))
	var light [h]float64
	base := tint(p.accent)
	rim := mix(tint(p.top), ink, .43)
	for x := range w {
		clear(light[:])
		s := float64(x) / w
		// Centre, spread and tension of the folded sheet.
		mid, span, twist := foldGeometry(s, near)
		gain := 1.06 - .80*bell((s-.692)/.18)
		if near {
			gain *= 1 - .76*bell((s-.28)/.10)
		}
		focus := .5 + .33*math.Sin(10*s)
		for j := range 72 {
			q := float64(j) / 71
			y := float64(h) * (mid + span*(2*q-1) + twist*(1-4*(q-.5)*(q-.5)))
			row := int(y)
			if row < 0 || row+1 >= h {
				continue
			}
			b := (.145 + .108*math.Sin(math.Pi*q) + .38*bell((q-focus)/.105) + .26*bell((q-.845)/.052))
			light[row] += b * (1 - y + float64(row))
			light[row+1] += b * (y - float64(row))
		}
		c := mix(base, rim, .7*bell((s-.16)/.094)+.65*bell((s-.945)/.088))
		for i, v := range light {
			// Gentle, deterministic bloom confined to the bright folds.
			if i >= 3 && i < h-3 {
				v += .11*(light[i-1]+light[i+1]) + .046*(light[i-3]+light[i+3])
			}
			if i < sheetMargin || i >= h-sheetMargin || v < .002 {
				continue
			}
			// Fade the outer strands before the fixed-height strip boundary.
			a := min(1., gain*(1-math.Exp(-1.80*v))) * min(1., float64(max(0, min(i, h-i-1)-59))/23.)
			col := mix(c, ink, min(.79, (v-.48)*.32))
			k := (i-sheetMargin)*img.Stride + x*4
			img.Pix[k], img.Pix[k+1], img.Pix[k+2], img.Pix[k+3] = byte(float64(col.R)*a), byte(float64(col.G)*a), byte(float64(col.B)*a), byte(255*a)
		}
	}
	return paint.NewImageOp(img)
}
func bell(x float64) float64 { return math.Exp(-x * x) }

func (u *UI) ribbon(near bool, l theatreLayout) {
	f := &u.theatre.field
	im, top := f.far, -.067
	if near {
		im, top = f.near, .387
	}
	if im.Size().X == 0 {
		return
	}
	sz := u.g.Constraints.Max
	w, h := float64(sz.X), float64(sz.Y)
	length := .59
	// On narrow displays keep both ribbons around the art, above the lyrics.
	if l.stacked && !l.solo {
		length = .337
		if near {
			top = .17
		}
	}
	height := func(x float64) float64 {
		lift := f.lift(x, near)
		if near && (l.solo || l.stacked) {
			lift *= .61
		}
		return h * (top + length*lift)
	}
	// Make every GPU clip the same size: Gio packs non-rectangular
	// transforms into reusable mask atlases. Tight moving bounds used to
	// resize the atlas on every frame, retaining many retired driver buffers.
	strips := 40
	bandHeight := int(h * length * .79)
	y0 := height(0)
	sx := float32(w / float64(im.Size().X))
	sy := float32(h * length / sheetHeight)
	for i := range strips {
		left, right := i*sz.X/strips, (i+1)*sz.X/strips
		y1 := height(float64(right) / w)
		slope := (y1 - y0) / float64(max(1, right-left))
		topPx := max(0, min(sz.Y-bandHeight, int((y0+y1)*.5+.107*h*length)))
		c := clip.Rect(image.Rect(left, topPx, right, topPx+bandHeight)).Push(u.g.Ops)
		m := f32.NewAffine2D(sx, 0, 0, sx*float32(slope), sy, float32(y0-float64(left)*slope)+sheetMargin*sy)
		st := op.Affine(m).Push(u.g.Ops)
		im.Add(u.g.Ops)
		paint.PaintOp{}.Add(u.g.Ops)
		st.Pop()
		c.Pop()
		y0 = y1
	}
	u.reflections(near, top, length, l)
}

func (u *UI) glassTransform(r R) func() {
	f := &u.theatre.field
	c := f32.Pt(float32(u.p(r.x+r.w/2)), float32(u.p(r.y+r.h/2)))
	angle := -.136 + .009*f.tx
	shift := float32(u.p(r.w)) * .004
	m := f32.Affine2D{}.Scale(c, f32.Pt(float32(.973+.009*f.tx), 1)).Shear(c, float32(.009*f.ty), 0).Rotate(c, float32(angle)).Offset(f32.Pt(shift*float32(f.tx), shift*float32(f.ty)))
	return op.Affine(m).Push(u.g.Ops).Pop
}

// Draw each transparent layer as one unclipped quad. A separate
// rotated rounded clip for every highlight requires large stencil atlases.
func (u *UI) squareLayer(r R, im paint.ImageOp) {
	if im.Size().X == 0 {
		return
	}
	k := float32(u.p(r.w)) / float32(im.Size().X)
	m := f32.NewAffine2D(k, 0, float32(u.p(r.x)), 0, k, float32(u.p(r.y)))
	defer op.Affine(m).Push(u.g.Ops).Pop()
	im.Add(u.g.Ops)
	paint.PaintOp{}.Add(u.g.Ops)
}

func (u *UI) prism(r R, pic paint.ImageOp) {
	f := &u.theatre.field
	if f.bevel[0].Size().X == 0 {
		f.bevel = glassBevel()
	}
	rim := max(2, r.w/40)
	u.squareLayer(r.shrink(-r.w/10).move(-rim, rim*2), u.imgs.shadows[0])
	if pic.Size().X == pic.Size().Y {
		u.squareLayer(r, pic)
	} else {
		u.image(r, 0, pic)
	}
	outer := r.shrink(-rim)
	k := float32(u.p(outer.w)) / bevelSize
	for i, tile := range f.bevel {
		corner := bevelRects[i].Min
		x := float32(u.p(outer.x)) + float32(corner.X)*k
		y := float32(u.p(outer.y)) + float32(corner.Y)*k
		tr := op.Affine(f32.NewAffine2D(k, 0, x, 0, k, y)).Push(u.g.Ops)
		tile.Add(u.g.Ops)
		paint.PaintOp{}.Add(u.g.Ops)
		tr.Pop()
	}
}

// Retain the exact texels of the four edges, without backing the
// transparent centre of the sleeve with a second full-size bitmap.
const bevelSize = 840

var bevelRects = [4]image.Rectangle{
	image.Rect(0, 0, bevelSize, 25), image.Rect(0, bevelSize-25, bevelSize, bevelSize),
	image.Rect(0, 25, 104, bevelSize-25), image.Rect(bevelSize-25, 25, bevelSize, bevelSize-25),
}

func glassBevel() (result [4]paint.ImageOp) {
	const n = bevelSize
	values := [...]byte{94, 136, 216, 243, 218, 242, 245, 236, 237, 236, 244, 231, 236, 244, 243, 248, 245, 232, 220, 202, 134, 103, 72, 36, 19}
	for side, r := range bevelRects {
		img := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				dx, dy := min(x, n-1-x), min(y, n-1-y)
				d := min(dx, dy)
				if dx < 23 && dy < 23 {
					d = 23 - int(math.Round(math.Hypot(float64(23-dx), float64(23-dy))))
				}
				if d < 0 {
					continue
				}
				if d >= len(values) {
					if x >= 104 {
						continue
					}
					i := float64((x-25)%16) / 16
					a := 1 - float64(x)/122
					if i < .36 {
						img.Set(x-r.Min.X, y-r.Min.Y, alpha(ink, byte(147*a*(1-i/.36))))
					} else {
						img.Set(x-r.Min.X, y-r.Min.Y, alpha(rgb(0x261927), byte(130*a*i*i*i)))
					}
					continue
				}
				s := float64(x+y) / n
				k := bell((s-.26)/.049) + bell((s-.82)/.065) + bell((s-1.45)/.048)
				core := mix(rgb(0xe9b088), rgb(0x85aece), .5+.5*math.Sin(s*16))
				bright := .45 + .33*math.Sin(s*14+float64(d)*.23) + .14*math.Cos(s*27)
				col := mix(rgb(0x120f1f), core, bright)
				if d == 2 || d == 3 || d == 10 || d == 11 || d == 18 || d == 19 || d >= 21 {
					col = ink
				}
				if d >= 5 && d <= 8 || d == 15 || d == 16 {
					col = mix(col, rgb(0x180e15), .68)
				}
				col = mix(col, ink, k*.97)
				col.A = values[d]
				img.Set(x-r.Min.X, y-r.Min.Y, col)
			}
		}
		result[side] = paint.NewImageOp(img)
	}
	return result
}

// Only plot the energy actually measured on this playthrough. The unplayed
// rail stays a time scale, so streaming songs never require a second decoder.
func (u *UI) soundRail(rail R, width, extra int) {
	levels := &u.theatre.field.waveform
	y := rail.y + rail.h/2
	n := min(len(levels), max(1, rail.w/3))
	active := mix(tint(u.theatre.palette.accent), ink, .47)
	for i := 0; i < n; i++ {
		x := (2*i + 1) * rail.w / (2 * n)
		lo, hi := i*len(levels)/n, (i+1)*len(levels)/n
		var a byte
		for _, v := range levels[lo:hi] {
			a = max(a, v)
		}
		dy := 2 + extra + int(a)*9/255
		if i%8 == 0 {
			dy += 2
		}
		c := alpha(ink, 74)
		if x <= width {
			c = active
		}
		u.box(R{rail.x + x, y - dy, 1, dy * 2}, 0, c)
	}
	u.box(R{rail.x + width - 1, y - 12 - extra, 2, 24 + extra*2}, 0, ink)
}
