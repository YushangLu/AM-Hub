package desktop

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// Build a small colour field once for each jacket. The curves and grain are
// baked into the texture. Only its transform and the playhead move per frame.
func tideField(tone C) paint.ImageOp {
	const w, h = 832, 520
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	deep := rgb(0x080f1e)
	sea := mix(rgb(0x005063), tone, .22)
	light := mix(rgb(0x5cd7bd), tone, .22)
	sun := mix(rgb(0xe67f58), tone, .36)
	dusk := mix(rgb(0x372551), tone, .11)
	seed := uint32(1)
	for i := range w {
		x := float64(i) / w
		ridge := .35 + .19*math.Cos(5.5*x-.9) - .105*math.Sin(9*x+1.8)
		for j := range h {
			y := float64(j) / h
			fade := max(0., 1-1.25*x)
			wave := y - ridge
			sky := mix(deep, dusk, max(0., 1-2.2*math.Abs(y-.34))*(.25+.75*x))
			sky = mix(sky, sea, fade*max(0., 1.32-3*math.Abs(wave)))
			sky = mix(sky, sun, max(0., 1-2.8*math.Hypot((x-.39)*1.6, y-.26))*.95)
			sky = mix(sky, light, fade*max(0., .83-math.Abs(wave)*5))
			sky = mix(sky, deep, min(.94, max(0., wave*5.4))*fade)
			sky = mix(sky, rgb(0x192e4a), .42*max(0., 1-3*math.Abs(y-.74+.1*math.Cos(x*6))))
			sky = mix(sky, deep, max(0., y-.7)*2.6)
			seed = 1664525*seed + 1013904223
			d := int(seed>>28) - 7
			at := j*im.Stride + 4*i
			for k, v := range [3]uint8{sky.R, sky.G, sky.B} {
				im.Pix[at+k] = byte(max(0, min(255, int(v)+d)))
			}
			im.Pix[at+3] = 255
		}
	}
	return paint.NewImageOp(im)
}

func (u *UI) strokePath(c C, width float32, fn func(*clip.Path)) {
	var path clip.Path
	path.Begin(u.g.Ops)
	fn(&path)
	paint.FillShape(u.g.Ops, c, clip.Stroke{Path: path.End(), Width: width * u.scale}.Op())
}
func (u *UI) dpPoint(x, y float64) f32.Point { return f32.Pt(float32(x)*u.scale, float32(y)*u.scale) }
func (u *UI) tideBackground(l theatreLayout, tone C) {
	t := &u.theatre
	if !t.painting && (t.mesh.Size().X == 0 || t.meshTone != tone) {
		// Allow at most one background build, even during rapid skips. The
		// previous texture stays on screen until the next one is ready.
		t.painting = true
		u.workers.Add(1)
		go func() {
			defer u.workers.Done()
			next := tideField(tone)
			u.post(func() {
				t.painting = false
				if !t.active {
					return
				}
				if t.mesh.Size().X == 0 {
					t.meshReady = u.g.Now
				}
				t.mesh = next
				t.meshTone = tone
			})
		}()
	}
	pos, dur := u.playbackTime()
	phase := 0.
	if !u.db.ReduceMotion {
		phase = pos * .14
	}
	dx, dy := 13*math.Sin(phase), 14*math.Cos(phase*.83)
	offset := u.floatBy(dx, dy)
	f := u.anim(t.meshReady, 280)
	if t.mesh.Size().X == 0 || f < 1 {
		u.gradient(R{-19, -19, u.W + 38, u.H + 38}, 0, rgb(0x174456), rgb(0x11152b), false)
	}
	if t.mesh.Size().X > 0 {
		if f < 1 {
			blend := paint.PushOpacity(u.g.Ops, float32(f))
			u.image(R{-19, -19, u.W + 38, u.H + 38}, 0, t.mesh)
			blend.Pop()
		} else {
			u.image(R{-19, -19, u.W + 38, u.H + 38}, 0, t.mesh)
		}
	}
	offset()
	a := l.cover
	cx, cy, d := float64(a.x+a.w/2), float64(a.y+a.h/2), float64(a.w)
	// A tilted orbit doubles as a second playhead surrounding the sleeve.
	orbit := func(angle, spread float64) (float64, float64) {
		px, py := d*spread*math.Cos(angle), d*spread*.56*math.Sin(angle)
		return cx + px*.90 + py*.44, cy - px*.44 + py*.90
	}
	for j := range 3 {
		spread := .793 + .032*float64(j)
		u.strokePath(alpha(ink, []byte{78, 40, 22}[j]), .85, func(p *clip.Path) {
			for k := range 169 {
				x, y := orbit(float64(k)*math.Pi/84, spread)
				if k == 0 {
					p.MoveTo(u.dpPoint(x, y))
				} else {
					p.LineTo(u.dpPoint(x, y))
				}
			}
		})
	}
	theta := math.Pi * 2 * pos / max(1., dur)
	x, y := orbit(theta, .793)
	for _, n := range []int{28, 16, 7} {
		u.box(R{int(x) - n/2, int(y) - n/2, n, n}, n, alpha(ink, byte(255*49/(n*n))))
	}
	seed := uint32(939)
	for j := range 68 {
		seed = seed*1664525 + 1013904223
		x := int((seed >> 16) % uint32(max(1, u.W*515/1000)))
		y := l.header + int((seed&65535)%uint32(max(1, l.foot-l.header)))
		r := 1 + j%2
		u.box(R{x, y, r, r}, 1, alpha(ink, byte(69+int(seed%88))))
		if j%13 == 0 {
			u.box(R{x - 4, y, 9, 1}, 0, alpha(ink, 111))
			u.box(R{x, y - 4, 1, 9}, 0, alpha(ink, 131))
		}
	}
}

func (u *UI) printBackground(l theatreLayout) {
	paper := rgb(0xf6f1e6)
	u.box(R{0, 0, u.W, u.H}, 0, paper)
	if u.playerTab == "queue" {
		return
	}
	a := l.cover
	cut := clip.Rect(u.px(R{u.W / 2, l.header + 3, u.W/2 - l.margin, l.foot - l.header - 12})).Push(u.g.Ops)
	defer cut.Pop()
	// Offset the colour plate like a two-ink record sleeve.
	n := a.w * 117 / 100
	disk := R{a.x + a.w*31/100, a.y - a.w/9, n, n}
	orange := rgb(0xe54826)
	u.box(disk, n, orange)
	for i := range 13 {
		r := disk.move(-a.w*19/100, a.w*17/100).shrink(i * 6)
		paint.FillShape(u.g.Ops, alpha(rgb(0x9f351d), 90), clip.Stroke{Path: clip.Ellipse(u.px(r)).Path(u.g.Ops), Width: max(1, u.scale*.72)}.Op())
	}
	// Printed index and fine rule marks use the same time base as seeking.
	pos, dur := u.playbackTime()
	k := int(60 * pos / max(1., dur))
	for j := range 61 {
		x := u.W/2 + int(float64(a.w)*.78*float64(j)/60)
		h := 5
		if j%5 == 0 {
			h = 11
		}
		col := alpha(fg, 110)
		if j <= k {
			col = orange
		}
		u.box(R{x, l.foot - 19 - h, 1, h}, 0, col)
	}
}
func (u *UI) pressNeedle(a R) {
	// A pivoted arm gradually follows the run-out groove. It lifts on pause.
	pos, dur := u.playbackTime()
	x, y := float64(a.x)+float64(a.w)*.967, float64(a.y)+float64(a.h)*.145
	angle := -.028 + .39*min(1., pos/max(1., dur))
	engaged := u.easeSwitch(&u.theatre.arm, u.progress.Playing || u.stage.scrubbing, 15)
	angle = -.18 + engaged*(angle+.18)
	center := u.dpPoint(x, y)
	defer op.Affine(f32.Affine2D{}.Rotate(center, float32(angle))).Push(u.g.Ops).Pop()
	n := float64(a.h)
	path := func(dx float64) func(*clip.Path) {
		return func(p *clip.Path) {
			p.MoveTo(u.dpPoint(x+dx, y))
			p.LineTo(u.dpPoint(x+dx, y+n*.385))
			p.LineTo(u.dpPoint(x+dx-n*.057, y+n*.457))
		}
	}
	u.strokePath(alpha(fg, 76), 13, path(4))
	u.strokePath(rgb(0x181817), 10, path(0))
	u.strokePath(rgb(0x97948a), 6, path(0))
	u.strokePath(rgb(0xece9db), 2, path(-1.5))
	for _, v := range []struct {
		size float64
		c    C
	}{{.112, fg}, {.09, rgb(0xb4b0a4)}, {.075, rgb(0x312f2a)}, {.030, rgb(0xe0dccd)}} {
		s := int(n * v.size)
		u.box(R{int(x) - s/2, int(y) - s/2, s, s}, s, v.c)
	}
	end := u.dpPoint(x-.052*n, y+.45*n)
	defer op.Affine(f32.Affine2D{}.Rotate(end, .66)).Push(u.g.Ops).Pop()
	r := R{int(x-.052*n) - 10, int(y+.45*n) - 16, 20, 40}
	u.box(r, 3, rgb(0x2b2926))
	u.box(r.shrink(3), 2, rgb(0x4b4840))
	u.box(R{r.x + 3, r.y + 27, 14, 10}, 2, rgb(0xff5427))
}
