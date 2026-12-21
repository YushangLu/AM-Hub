// Package appicon draws the AM Hub mark for the desktop installers.
package appicon

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

func PNG(n int) []byte {
	im := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			px, py := (float64(x)+.5)*100/float64(n)-50, (float64(y)+.5)*100/float64(n)-50
			corner := math.Hypot(max(math.Abs(px)-24, 0), max(math.Abs(py)-24, 0)) - 24
			opacity := min(1., max(0., .5-corner*float64(n)/100))
			if opacity <= 0 {
				continue
			}
			glow := 0.
			for i, h := range []float64{22, 34, 26} {
				d := math.Hypot(px*.969+py*.247-float64(i-1)*21, max(0, math.Abs(py*.969-px*.247)-h+8)) - 8
				glow = max(glow, min(1., max(0., .5-d*float64(n)/100)))
			}
			im.SetNRGBA(x, y, color.NRGBA{R: byte(163 + 92*glow), G: byte(49 + 206*glow), B: byte(63 + 192*glow), A: byte(255 * opacity)})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		panic(err)
	}
	return b.Bytes()
}
