package desktop

import (
	"gioui.org/op/paint"
	"image"
	"image/color"
	"image/draw"
	"math"
	"math/rand/v2"
)

// Illustration for discovery and tracks without an embedded sleeve. Render once
// per colourway, independently of the frame rate and screen pixel density.
func (u *UI) landscape(r R, index int) {
	i := index % len(u.deck.prints)
	img := &u.deck.prints[i]
	if img.Size().X == 0 {
		u.gradient(r, 0, rgb(0xc7e1f1), rgb(0xffe2c4), true)
		return
	}
	u.image(r, 0, *img)
	if f := u.anim(u.deck.printReady[i], 210); f < 1 {
		tint := byte(math.Round(255 * (1 - f)))
		u.gradient(r, 0, alpha(rgb(0xc7e1f1), tint), alpha(rgb(0xffe2c4), tint), true)
	}
}

// Cold image generation must never block a pointer event or layout pass.
func (u *UI) preparePrints() {
	u.workers.Add(1)
	go func() {
		defer u.workers.Done()
		if u.ctx.Err() != nil {
			return
		}
		shadows := [2]paint.ImageOp{softShadow(false), softShadow(true)}
		disc := renderVinyl()
		u.post(func() { u.imgs.disc = disc; u.imgs.shadows = shadows })
		if u.ctx.Err() != nil {
			return
		}
		plate := paint.NewImageOp(coast(0))
		u.post(func() { u.deck.prints[0] = plate; u.deck.printReady[0] = u.g.Now })
	}()
}

func softShadow(round bool) paint.ImageOp {
	const n = 256
	im := image.NewRGBA(image.Rect(0, 0, n, n))
	rad := 9.
	if round {
		rad = 111
	}
	for y := range n {
		for x := range n {
			dx := math.Abs(float64(x)-127.5) - 111 + rad
			dy := math.Abs(float64(y)-130.5) - 111 + rad
			d := math.Hypot(max(dx, 0), max(dy, 0)) + min(0, max(dx, dy)) - rad
			if d < -9 {
				continue
			}
			opacity := byte(46 * math.Exp(-max(d, 0)*max(d, 0)/61))
			im.SetRGBA(x, y, color.RGBA{opacity / 9, opacity / 8, opacity / 5, opacity})
		}
	}
	return paint.NewImageOp(im)
}

func coast(n int) *image.RGBA {
	const w, h = 1240, 640
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewPCG(241, 86+uint64(n)))
	rnd := rng.IntN
	// sky, horizon, sun, distant and near peaks, water, cape, forest
	inks := [...][9]uint32{
		{0x9acbe5, 0xffecd2, 0xff623e, 0x849bc2, 0x496cb1, 0x4d8cc6, 0x2358a1, 0x112e67, 0x0c224d},
		{0xffb9ab, 0xffe8be, 0xff7046, 0xbd8d9a, 0x836699, 0xaa85ac, 0x673f70, 0x402f61, 0x242143},
		{0x9ed8ce, 0xfff1cf, 0xef8740, 0x67a19b, 0x448489, 0x59b6af, 0x1b767c, 0x0b505c, 0x093442},
	}[n]
	pal := func(i int) C { return rgb(inks[i]) }
	sand := rgb(0xfff4df)
	rect := func(x, y, dx, dy int, c C) {
		if dx < 1 || dy < 1 {
			return
		}
		draw.Draw(m, image.Rect(x, y, x+dx, y+dy), &image.Uniform{C: c}, image.Point{}, draw.Src)
	}
	line := func(x, y, xx, yy, s int, c C) {
		dist := max(1, int(math.Ceil(math.Hypot(float64(xx-x), float64(yy-y)))))
		for j := 0; j <= dist; j++ {
			px, py := x+(xx-x)*j/dist, y+(yy-y)*j/dist
			for l := 0; l < s; l++ {
				for k := 0; k < s; k++ {
					m.SetRGBA(px+l, py+k, color.RGBA(c))
				}
			}
		}
	}
	for y := 0; y < 438; y++ {
		c := mix(pal(0), pal(1), math.Pow(float64(y)/415, .82))
		rect(0, y, w, 1, c)
	}
	// Filaments of back-lit cloud.
	for _, p := range [][3]int{{90, 227, 189}, {410, 276, 215}, {1130, 126, 162}, {665, 99, 67}, {810, 219, 170}, {1132, 265, 93}, {705, 294, 220}} {
		for j := 0; j < 160; j++ {
			d := rnd(p[2]*2) - p[2]
			y := p[1] + rnd(7) + int(float64(p[2]-max(d, -d))*.10*rng.Float64())
			rect(p[0]+d, y, rnd(65), 1+rnd(3), mix(sand, pal(0), .45-float64(y)/740))
		}
	}
	cx, cy, radius := 903, 197, 119
	if n == 1 {
		cx, cy, radius = 855, 177, 101
	}
	if n == 2 {
		cx, cy, radius = 963, 227, 134
	}
	for dy := -radius; dy <= radius; dy++ {
		dx := int(math.Sqrt(float64(radius*radius - dy*dy)))
		rect(cx-dx, cy+dy, 2*dx, 1, mix(pal(2), rgb(0xffb67a), float64(dy+radius)/460))
	}
	for _, y := range []int{237, 242, 250, 262, 263} {
		x := cx - 173 + rnd(50)
		rect(x, y, rnd(139)+68, 1+rnd(3), mix(pal(0), sand, .8))
	}
	for _, b := range [][3]int{{550, 170, 18}, {599, 133, 13}, {637, 161, 8}, {713, 202, 11}, {669, 181, 17}, {526, 193, 9}, {744, 199, 6}} {
		x, y, d := b[0], b[1], b[2]
		line(x-d, y-d/3, x-d/2, y-d/3, 2, pal(7))
		line(x-d/2, y-d/3, x, y, 2, pal(7))
		line(x, y, x+d/3, y-d/2, 2, pal(7))
		line(x+d/3, y-d/2, x+d, y-d*2/3, 2, pal(7))
	}
	type pt struct{ x, y int }
	ridge := func(knots []pt, dev int) []int {
		arr := make([]int, w)
		for i := 1; i < len(knots); i++ {
			a, b := knots[i-1], knots[i]
			for x := a.x; x < b.x; x++ {
				arr[x] = a.y + (x-a.x)*(b.y-a.y)/(b.x-a.x)
			}
		}
		for step := 46; step > 0; step /= 2 {
			mag := max(1, dev*step/46)
			a := 0
			for j := 0; j < w; j += step {
				b := rnd(2*mag+1) - mag
				for x := 0; x < step && j+x < w; x++ {
					arr[j+x] += a + (b-a)*x/step
				}
				a = b
			}
		}
		return arr
	}
	far := ridge([]pt{{0, 350}, {170, 381}, {390, 347}, {480, 355}, {603, 287}, {650, 325}, {779, 268}, {875, 352}, {930, 321}, {1100, 290}, {w, 314}}, 10)
	mountain := ridge([]pt{{0, 330}, {213, 365}, {353, 400}, {484, 372}, {587, 363}, {710, 323}, {751, 328}, {852, 295}, {947, 248}, {1008, 196}, {1030, 212}, {1062, 197}, {1168, 267}, {w, 281}}, 7)
	near := ridge([]pt{{0, 371}, {183, 421}, {396, 426}, {511, 405}, {578, 409}, {675, 369}, {739, 373}, {829, 335}, {953, 316}, {1029, 249}, {1120, 263}, {w, 191}}, 6)
	for x := 0; x < w; x++ {
		rect(x, far[x], 1, h-far[x], pal(3))
		rect(x, mountain[x], 1, h-mountain[x], pal(4))
	}
	// Fluted snow down the western face. Each broken brushstroke follows the ridge.
	for x := 435; x < w; x++ {
		y := mountain[x]
		ln := int(float64(379-y)*(.3+.15*math.Cos(float64(x)*.104)+.1*math.Sin(float64(x)*.223))) + rnd(8)
		if x > 1009 {
			ln /= 3
		}
		for t := 0; t < ln; t++ {
			dx := t * (6 + x%9) / 10
			if x > 1009 {
				dx = -dx
			}
			if t < 9 || (x%9) < 7 {
				m.SetRGBA(x-dx, y+t, color.RGBA(mix(sand, pal(0), float64(t)/float64(ln)*.5)))
			}
		}
	}
	for x := 0; x < w; x++ {
		y := near[x]
		rect(x, y, 1, h-y, pal(6))
		if x%2 == 0 && x > 630 {
			ln := rnd(38) + 12
			line(x, y+1, x-ln, y+ln, 1, mix(pal(6), pal(4), .8))
		}
	}
	// A luminous strip of water, darkening toward the viewer.
	for y := 426; y < h; y++ {
		c := mix(pal(5), pal(7), float64(y-426)/228)
		rect(0, y, w, 1, c)
		for j := 0; j < 23; j++ {
			x := rnd(w)
			cc := mix(c, sand, rng.Float64()*.38)
			if max(cx-x, x-cx) < 88-rnd(43) {
				cc = mix(sand, pal(2), rng.Float64()*.66)
			}
			rect(x, y, rnd(67), 1+rnd(2), cc)
		}
		if y < 540 {
			for j := 0; j < 2; j++ {
				rect(cx-39+rnd(62), y, 4+rnd(30), 1, mix(sand, pal(2), rng.Float64()*.7))
			}
		}
	}
	// Tiny islands and their reflections.
	for _, p := range [][3]int{{913, 433, 94}, {406, 447, 129}, {970, 446, 33}, {58, 439, 160}, {653, 429, 53}} {
		for x := -p[2]; x < p[2]; x++ {
			a := rnd(4) + (p[2]-max(x, -x))/10
			rect(x+p[0], p[1]-a, 1, a, pal(7))
			if rnd(3) == 1 {
				rect(x+p[0], p[1]+rnd(10), rnd(10), 1, pal(6))
			}
		}
	}
	for _, b := range [][3]int{{730, 509, 81}, {590, 463, 34}} {
		x, y, s := b[0], b[1], b[2]
		line(x, y-2, x, y-s, 2, pal(8))
		for j := 0; j < s-7; j++ {
			wide := j * 44 / 100
			rect(x-2-wide, y-s+j, wide, 1, sand)
			rect(x+3, y-s+j, max(0, (j-13)*4/10), 1, mix(sand, pal(1), .7))
		}
		for j := 0; j < s/10; j++ {
			rect(x-s*46/100+j, y+j, s*85/100-2*j, 1, pal(8))
		}
		for j := 0; j < s/2; j++ {
			rect(x-s/3+rnd(s*2/3), y+s/9+rnd(s/2), 1+rnd(13), 1, pal(0))
		}
	}
	pine := func(x, y, ht int, c C) {
		line(x, y-ht, x, y, 1+ht/47, c)
		for i := 5; i < ht*91/100; i++ {
			spread := max(2, i*24/100)
			rad := spread/3 + rnd(spread)
			if i%2 == 0 {
				rad = -rad
			}
			line(x, y-ht+i, x+rad, y-ht+i+max(1, spread/2), 1+ht/85, c)
		}
	}
	for j, knots := range [][]pt{
		{{0, 405}, {90, 450}, {272, 477}, {420, 525}, {567, 583}, {722, 627}, {925, 518}, {1053, 489}, {w, 348}},
		{{0, 487}, {144, 554}, {319, 581}, {698, 674}, {829, 601}, {990, 556}, {w, 463}},
	} {
		a := ridge(knots, 4)
		for x := 0; x < w; x++ {
			y := a[x]
			rect(x, y, 1, h-y, pal(7+j))
			if rnd(8) == 0 && (x < 431 || x > 842) {
				scale := max(x-838, 402-x)
				pine(x, y+9, 16+rnd(max(3, scale/(6-j*3))), pal(7+j))
			}
		}
		if j == 1 {
			for _, p := range [][2]int{{29, 108}, {87, 93}, {946, 97}, {1011, 139}, {1114, 238}, {1188, 285}, {1224, 198}} {
				pine(p[0], a[p[0]]+10, p[1], pal(8))
			}
		}
	}
	// Grain is baked into the texture. No continuous repaint is needed.
	for i := 0; i < len(m.Pix); i += 4 {
		grain := rnd(17) + rnd(15) - 15
		for k := 0; k < 3; k++ {
			m.Pix[i+k] = uint8(min(255, max(0, int(m.Pix[i+k])+grain)))
		}
	}
	return m
}
