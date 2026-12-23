package desktop

import (
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/op"
	"math"
	"runtime"
	"time"
)

type textStyle uint8

const (
	bodyText textStyle = iota
	displayText
	figureText
	verseText
	sungText
)

func (u *UI) fontFor(style textStyle, f font.Font) font.Font {
	if style == bodyText {
		return f
	}
	family := "Book, Song"
	switch runtime.GOOS {
	case "darwin":
		family = "Georgia, Songti SC"
	case "linux":
		family = "Liberation Serif, Noto Serif CJK SC"
	}
	if style == sungText {
		family = "Lyrical, Yao, Latin, Chinese, " + family
		f.Style = font.Regular
		f.Weight = font.Bold
	}
	f.Typeface = font.Typeface(family + ", " + string(u.th.Face))
	switch style {
	case figureText:
		f.Style = font.Italic
		f.Weight = font.Normal
	case verseText:
		f.Weight = font.Bold
	}
	return f
}

// A critically damped spring integrated exactly for a fixed goal over dt.
// A new target retains both current position and velocity. Idle springs
// have no clock and request no frames.
type spring struct {
	x, v float64
	at   time.Time
}

func (s *spring) advance(goal, rate, dt float64) {
	diff := s.x - goal
	k := s.v + rate*diff
	expo := math.Exp(-rate * dt)
	s.x = goal + (diff+k*dt)*expo
	s.v = (s.v - rate*k*dt) * expo
}
func (u *UI) follow(s *spring, goal, rate, tol float64) float64 {
	now := u.g.Now
	if u.db.ReduceMotion || s.x == goal && s.v == 0 {
		*s = spring{x: goal}
		return goal
	}
	dt := now.Sub(s.at).Seconds()
	if s.at.IsZero() || dt < 0 {
		dt = .009
	}
	s.advance(goal, rate, dt)
	s.at = now
	if math.Abs(s.x-goal) < tol && math.Abs(s.v) < rate*tol {
		*s = spring{x: goal}
		return goal
	}
	u.nextFrame()
	return s.x
}
func (u *UI) easeSwitch(s *spring, on bool, rate float64) float64 {
	to := 0.
	if on {
		to = 1
	}
	return min(1., max(0., u.follow(s, to, rate, .003)))
}

// Animate the drawing only. Input always covers the full stationary target.
func (u *UI) zoomAt(r R, scale float64) func() {
	if scale == 1 {
		return func() {}
	}
	center := f32.Pt(float32(u.p(r.x))+float32(u.p(r.w))*.5, float32(u.p(r.y))+float32(u.p(r.h))*.5)
	z := float32(scale)
	x := op.Affine(f32.Affine2D{}.Scale(center, f32.Pt(z, z))).Push(u.g.Ops)
	return x.Pop
}
func (u *UI) floatBy(dx, dy float64) func() {
	if dx == 0 && dy == 0 {
		return func() {}
	}
	x := op.Affine(f32.Affine2D{}.Offset(f32.Pt(float32(dx)*u.scale, float32(dy)*u.scale))).Push(u.g.Ops)
	return x.Pop
}

// The audio sink reports progress in blocks. Interpolate only the rotating
// label between those samples. Controls and lyrics keep the true audio time.
type rotationClock struct {
	at       time.Time
	raw, pos float64
}

func (c *rotationClock) read(now time.Time, sample float64, running bool) float64 {
	dt := now.Sub(c.at).Seconds()
	if !running || c.at.IsZero() || dt < 0 || dt > .12 || sample < c.raw || sample-c.raw > .12 {
		c.at = now
		c.raw = sample
		c.pos = sample
		if !running {
			c.at = time.Time{}
		}
		return sample
	}
	next := c.pos + dt
	if sample != c.raw {
		next += .2 * (sample - next)
	}
	c.pos = max(c.pos, min(sample+.040, next))
	c.raw = sample
	c.at = now
	return c.pos
}
