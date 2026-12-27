package desktop

import (
	"fmt"
	"image"
	"math"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

func smoothUnit(t float64) float64 {
	t = max(0., min(1., t))
	return t * t * (3 - 2*t)
}

// Each word turns into the light in reading order. Time comes from the song
// so that a paused, buffered or manually positioned line never keeps moving.
func (u *UI) letterTurn(start, pos, end, along float64) (entry, exit float64) {
	if u.db.ReduceMotion || !u.progress.Playing || u.buffering || u.stage.scrubbing || pos < start || end <= start {
		return
	}
	span := min(.48, (end-start)*.22)
	if start > 0 {
		entry = 1 - smoothUnit(((pos-start)/span-.47*along)/.53)
	}
	exit = 1 - smoothUnit(((end-pos)/(.55*span)-.39*(1-along))/.61)
	return
}

// The playing phrase and its translation share a fixed optical centre.
// The small cue is an independent, right-aligned preview. It never slides
// into the main line; scrolling explicitly opens the browsable transcript.
func (u *UI) spotlight(v *verseLayout, active int, pos float64) {
	a := v.area
	current := max(0, active)
	b := &v.blocks[current]
	stacked := stackedTheatre(u.W, u.H)
	align := 0
	if stacked {
		align = 1
	}
	hit := func(idx int, r R) float64 {
		at := u.lines[idx].At + u.lyricShift
		h := u.hot(fmt.Sprint("lyric", idx), r, "跳到 "+clock(at))
		if h.clicked && !u.theatre.moved {
			u.intent = func() { u.jump(at) }
		}
		if u.theatre.chrome.x > .5 {
			return u.hover(h)
		}
		return 0
	}
	total := b.height + b.subHeight
	// Very long captions use the entire area and keep the transcript
	// available for scrolling, even if there is no room for a preview.
	cy := a.y + a.h*44/100
	top := max(a.y, cy-total/2)
	if total > a.h*78/100 {
		top = a.y + max(0, (a.h-total)/2)
	}
	main := R{a.x + 11, top, a.w - 22, b.height}
	col := ink
	strength := 1.
	if active < 0 {
		col = alpha(ink, 159)
		strength = 0
	}
	hit(current, R{a.x, top, a.w - 13, total})
	u.paintSungLine(main, b, col, strength, stacked)
	if b.subHeight > 0 {
		row := R{main.x, main.y + main.h, main.w, b.subHeight}
		shift := 0.
		if active >= 0 {
			_, end := u.playbackTime()
			if current+1 < len(u.lines) {
				end = u.lines[current+1].At
			}
			in, out := u.letterTurn(u.lines[current].At, pos-u.lyricShift, end, .64)
			shift = (in - out) * float64(b.sub) * .44
		}
		restore := u.floatBy(shift, 0)
		u.rawTypeset(row, b.translation, b.sub, alpha(mix(ink, u.theatre.palette.accent, .13), 213), false, 0, figureText, align)
		restore()
	}
	if active >= 0 && !u.db.ReduceMotion {
		_, end := u.playbackTime()
		if current+1 < len(u.lines) {
			end = u.lines[current+1].At
		}
		n := max(1, utf8.RuneCountInString(b.main))
		at := sungPosition(u.lines[current], n, pos-u.lyricShift, end) / float64(n)
		u.lyricThread(a, top+total, at)
	}
	if current+1 >= len(v.blocks) {
		return
	}
	next := &v.blocks[current+1]
	// Keep the second voice outside the focus block, including bilingual
	// lines. Use a quiet lead-in of light instead of a "next" label.
	size := min(max(15, v.size*42/100), max(15, next.size*60/100))
	y := max(top+total+a.h/8, a.y+a.h*69/100)
	height := min(size*3, a.y+a.h-y)
	if height < size*3/2 {
		return
	}
	width := a.w * 79 / 100
	x := a.x + a.w - width - 14
	if stacked {
		x = a.x + 11
		width = a.w - 22
	}
	row := R{x, y, width, height}
	over := hit(current+1, row)
	lead := smoothUnit(1 - (u.lines[current+1].At+u.lyricShift-pos)/1.05)
	if u.db.ReduceMotion {
		lead = 0
	}
	hint := alpha(mix(ink, u.theatre.palette.accent, .19), 135+8*byte(7*lead+6*over))
	alignment := 2
	if stacked {
		alignment = 1
	}
	restore := u.floatBy(-math.Pow(lead, 2)*float64(size)*.26, 0)
	u.rawTypeset(row, next.main, size, hint, true, 2, sungText, alignment)
	restore()
}

// The thin fold under the words carries the same pulse as the cover.
// Its focal point is the actual syllable position, including wrapped lines.
func (u *UI) lyricThread(a R, bottom int, at float64) {
	if bottom > a.y+a.h*71/100 || a.w < 150 {
		return
	}
	f := &u.theatre.field
	e := f.levels
	w := float32(u.p(a.w - 28))
	left := float32(u.p(a.x + 11))
	y := float32(u.p(bottom + a.h/14))
	h := float64(u.p(a.h)) * .036
	if h < 3 || e.Energy < .01 {
		return
	}
	ops := u.g.Ops
	base := mix(tint(u.theatre.palette.accent), ink, .38)
	for j := 0; j < 3; j++ {
		s := float64(j) - 1
		var path clip.Path
		path.Begin(ops)
		var points [49]f32.Point
		for k := 0; k <= 48; k++ {
			x := float64(k) / 48
			focus := bell((x - at) / .16)
			osc := math.Sin(x*13 - 2.1*f.phase + s*1.24)
			bend := (.26 + .64*e.Bass + .41*e.Attack) * osc * (.44 + focus*.68)
			fold := math.Sin(x*23-f.phase*2.8+s) * e.Treble * .25
			pt := f32.Pt(left+float32(x)*w, y+float32(h*math.Sin(math.Pi*x)*(bend+fold-.14*s)))
			points[k] = pt
		}
		mid := points[int(math.Round(48*at))]
		weight := float32(.73)
		if j == 1 {
			weight = 1.28
		}
		// Monotone x coordinates let us submit the two sides directly.
		// This avoids tessellating 144 round line joins every frame.
		d := f32.Pt(0, weight*u.scale*.5)
		path.MoveTo(points[0].Sub(d))
		for _, p := range points[1:] {
			path.LineTo(p.Sub(d))
		}
		for i := len(points) - 1; i >= 0; i-- {
			path.LineTo(points[i].Add(d))
		}
		path.Close()
		st := clip.Outline{Path: path.End()}.Op().Push(ops)
		strength := (75 + 89*e.Energy + 64*e.Attack) * (1 - .46*math.Abs(s))
		center := left + w*float32(at)
		for _, edge := range []float32{left, left + w} {
			if math.Abs(float64(edge-center)) < .1 {
				continue
			}
			bounds := clip.Rect(image.Rect(int(min(center, edge)), int(y)-int(h*2)-4, int(max(center, edge)), int(y)+int(h*2)+4)).Push(ops)
			paint.LinearGradientOp{Stop1: f32.Pt(center, y), Stop2: f32.Pt(edge, y), Color1: alpha(base, byte(strength)), Color2: alpha(base, 0)}.Add(ops)
			paint.PaintOp{}.Add(ops)
			bounds.Pop()
		}
		st.Pop()
		if j == 1 {
			u.caustic(float64(mid.X), float64(mid.Y), float64(w)*(.15+.12*e.Bass), h*(1+e.Attack*1.1), 0)
		}
	}
}
