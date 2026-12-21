package desktop

import (
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/op/clip"
	"math"
	"time"
)

// The input area is in window coordinates, so moving the player cannot
// feed back into the distance reported by the pointer.
type liftGesture struct {
	origin, base, last, velocity      float64
	seen                              time.Time
	down, dragging, wasOpen, consumed bool
	id                                pointer.ID
}

func (u *UI) dragPlayer() bool {
	d := &u.deck
	g := &d.gesture
	g.consumed = false
	if u.drawer != "" || d.queue || d.slide.progress > 0 || g.down && g.wasOpen != u.full {
		*g = liftGesture{}
		return false
	}
	distance := float64(max(1, u.H-transportH))
	for {
		ev, ok := u.g.Event(pointer.Filter{Target: g, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e := ev.(pointer.Event)
		y := float64(e.Position.Y / u.scale)
		if e.Kind == pointer.Cancel {
			g.down = false
			g.dragging = false
			continue
		}
		if e.Kind == pointer.Press {
			if !g.down && (e.Source == pointer.Touch || e.Buttons == pointer.ButtonPrimary) {
				*g = liftGesture{down: true, id: e.PointerID, wasOpen: u.full, origin: y, last: y, base: d.openProgress, seen: u.g.Now}
			}
			continue
		}
		if !g.down || g.id != e.PointerID {
			continue
		}
		delta := g.origin - y
		if !g.dragging && math.Abs(delta) > 7 {
			g.dragging = true
			if e.Kind == pointer.Drag {
				u.g.Execute(pointer.GrabCmd{Tag: g, ID: e.PointerID})
			}
		}
		if g.dragging {
			dt := u.g.Now.Sub(g.seen).Seconds()
			if dt > .09 {
				g.velocity = 0
			}
			if y != g.last {
				v := max(-3., min(3., (g.last-y)/(distance*max(1./144, dt))))
				g.velocity = .6*v + .4*g.velocity
				g.last = y
				g.seen = u.g.Now
			}
			d.lift = spring{x: min(1., max(0., g.base+delta/distance))}
			d.openProgress = d.lift.x
			g.consumed = true
			u.tip = ""
		}
		if e.Kind == pointer.Release {
			g.down = false
			if !g.dragging {
				continue
			}
			g.dragging = false
			// Project a short flick, but respect a drag that returned home.
			projected := d.lift.x + .11*g.velocity
			expand := projected > .5
			if math.Abs(delta) < 24 {
				expand = g.wasOpen
			}
			d.lift.v = g.velocity
			if expand && !g.wasOpen {
				u.expand("lyrics")
			}
			if !expand {
				u.full = false
			}
			u.wake()
		}
	}
	return g.dragging
}

func (u *UI) liftRegion() {
	d := &u.deck
	if u.drawer != "" || d.queue || d.slide.progress > 0 {
		return
	}
	var r R
	switch {
	case d.gesture.down:
		r = R{0, 0, u.W, u.H}
	case d.openProgress == 0:
		margin := min(47, u.margin)
		end := (u.W-min(316, u.W*29/100))/2 - 16
		r = R{margin - 5, u.H - transportH + transportH/2 - 32, end - margin - 42, 66}
	case d.openProgress == 1:
		layout := newStageLayout(u.W, u.H)
		r = R{layout.art.x + 36, 0, layout.split - layout.art.x - 36, layout.top - 7}
	default:
		return
	}
	area := clip.Rect(u.px(r)).Push(u.g.Ops)
	pass := pointer.PassOp{}.Push(u.g.Ops)
	event.Op(u.g.Ops, &d.gesture)
	if d.gesture.dragging {
		pointer.CursorGrabbing.Add(u.g.Ops)
	} else if d.openProgress == 1 {
		pointer.CursorGrab.Add(u.g.Ops)
	}
	pass.Pop()
	area.Pop()
}
