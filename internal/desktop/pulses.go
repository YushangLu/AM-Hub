package desktop

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/paint"
	"github.com/YushangLu/AM-Hub/internal/player"
)

type soundPulse struct {
	age, weight, speed float64
}

func (f *resonance) clearPulses() {
	f.pulses = [4]soundPulse{}
	f.lastHit, f.lastAttack, f.baseline = -1, 0, 0
}

// A new front starts only on a rise above the recording's own recent floor.
// The refractory interval keeps sustained cymbals from firing a strobe.
func (f *resonance) onset(pos float64, l player.Levels) {
	power := l.Kick*(.76+.36*l.Bass) + .16*l.Attack
	f.baseline += .055 * (power - f.baseline)
	if pos-f.lastHit > .23 && power > max(.32, f.baseline*1.41) && power > f.lastAttack+.064 && l.Energy > .045 {
		copy(f.pulses[1:], f.pulses[:len(f.pulses)-1])
		f.pulses[0] = soundPulse{weight: min(1., .16+power), speed: .62 + .23*l.Treble}
		f.lastHit = pos
	}
	f.lastAttack = power
}

func (p soundPulse) travel(near bool) (x, light float64) {
	if p.weight == 0 {
		return
	}
	origin := .295
	speed := p.speed
	if near {
		speed *= 1.13
	}
	x = origin + speed*p.age
	light = p.weight * smoothUnit(p.age/.085) * smoothUnit((1.13-x)/.32)
	return
}

func (f *resonance) wakeAt(x float64, near bool) float64 {
	wave := 0.
	for _, p := range f.pulses {
		if p.weight == 0 {
			continue
		}
		c, g := p.travel(near)
		wave += g * (bell((x-c)/.14) - .66*bell((x-c+.18)/.127))
	}
	if !near {
		return -.042 * wave
	}
	return .057 * wave
}

// Bound displacement independently of how hard the recording is mastered.
// The ridge can catch the light instantly while the fabric itself has inertia.
func (f *resonance) bend(dt float64) {
	for i := range f.pulses {
		p := &f.pulses[i]
		p.age += dt
		if p.age > 1.45 {
			*p = soundPulse{}
		}
	}
	for n := range f.shift {
		for i, old := range f.shift[n] {
			x := float64(i) / 40
			if !f.driven {
				old = f.targetLift(x, n == 1)
			}
			diff := f.targetLift(x, n == 1) - old
			limit := min(.0058, dt*.173)
			if limit > 0 {
				old += limit * math.Tanh(diff*dt*14/limit)
			}
			f.shift[n][i] = old
		}
	}
	f.driven = true
}
func (f *resonance) lift(x float64, near bool) float64 {
	if !f.driven {
		return f.targetLift(x, near)
	}
	n := 0
	if near {
		n = 1
	}
	z := max(0., min(40., x*40))
	k := min(39, int(z))
	a := f.shift[n][k]
	return a + (f.shift[n][k+1]-a)*(z-float64(k))
}

// One small, premultiplied, soft-edged texture for the backlight and moving
// caustics. Scaling it is cheaper than a new blurred framebuffer on each hit.
func poolOfLight(p sleevePalette) paint.ImageOp {
	const w, h = 192, 128
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	hue := mix(tint(p.accent), tint(p.top), .26)
	for y := range h {
		for x := range w {
			dx, dy := float64(2*x+1-w)/w, float64(2*y+1-h)/h
			r := dx*dx + dy*dy
			strength := max(0., math.Exp(-4.9*r)-.008)
			c := mix(hue, ink, .38*math.Exp(-17*r))
			a := .46 * strength
			k := y*im.Stride + x*4
			im.Pix[k], im.Pix[k+1], im.Pix[k+2], im.Pix[k+3] = byte(float64(c.R)*a), byte(float64(c.G)*a), byte(float64(c.B)*a), byte(255*a)
		}
	}
	return paint.NewImageOp(im)
}
func (u *UI) caustic(cx, cy, width, height, angle float64) {
	im := u.theatre.field.glow
	if width < 1 || height < 1 || im.Size().X == 0 {
		return
	}
	center := f32.Pt(float32(cx), float32(cy))
	m := f32.NewAffine2D(float32(width/float64(im.Size().X)), 0, float32(cx-width/2), 0, float32(height/float64(im.Size().Y)), float32(cy-height/2))
	m = m.Rotate(center, float32(angle))
	defer op.Affine(m).Push(u.g.Ops).Pop()
	im.Add(u.g.Ops)
	paint.PaintOp{}.Add(u.g.Ops)
}

func (u *UI) backlight(l theatreLayout) {
	f := &u.theatre.field
	e := f.levels
	body := .70*e.Bass + .30*e.Energy
	if body < .01 {
		return
	}
	n := float64(u.p(l.cover.w))
	if n <= 0 {
		return
	}
	cx, cy := float64(u.p(l.cover.x))+n*.46, float64(u.p(l.cover.y))+n*.47
	width := n * (1.66 + body*1.19)
	u.caustic(cx+.15*n*math.Cos(f.phase), cy-.08*n, width, width*.84, -.38)
}

// Centre line of the dense group of strands in weave. Sampling the local
// tangent keeps the reflections embedded in the curves as the music bends them.
func foldGeometry(x float64, near bool) (float64, float64, float64) {
	mid := .447 + .309*bell((x-.217)/.155) - .123*bell((x-.82)/.164) + .082*bell((x-1)/.082)
	span := .178*math.Cos(10.5*x-.176) + .053*math.Cos(18.6*x)
	twist := .078 * math.Sin(14.5*x-.25)
	if near {
		mid = .61 - .258*bell((x-.07)/.102) + .087*math.Sin(8.94*x-1.82)
		span = .161*math.Cos(11.3*x-.12) + .052*math.Sin(19*x-.4)
		twist = .091 * math.Sin(13*x+1.08)
	}
	return mid, span, twist
}
func (f *resonance) fold(x float64, near bool) float64 {
	mid, span, twist := foldGeometry(x, near)
	q := .66 * math.Sin(10*x)
	return mid + span*q + twist*(1-q*q)
}
func (u *UI) reflections(near bool, top, length float64, l theatreLayout) {
	f := &u.theatre.field
	sz := u.g.Constraints.Max
	w, h := float64(sz.X), float64(sz.Y)
	height := func(x float64) float64 {
		dy := f.lift(x, near)
		if near && (l.solo || l.stacked) {
			dy *= .61
		}
		return h * (top + length*(f.fold(x, near)+dy))
	}
	for _, p := range f.pulses {
		if p.weight == 0 {
			continue
		}
		x, light := p.travel(near)
		light *= smoothUnit((x - .32) / .16)
		if light < .026 {
			continue
		}
		y := height(x)
		angle := math.Atan2(height(x+.014)-height(x-.014), w*.028)
		if !near {
			light *= .72
		}
		span := min(w, h*2) * (.22 + .10*f.levels.Treble) * math.Sqrt(light)
		u.caustic(w*x, y, span, h*length*.16*light, angle)
		u.caustic(w*x, y, span*.52, h*length*.025*light, angle)
	}
}
