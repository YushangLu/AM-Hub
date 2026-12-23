package desktop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/YushangLu/AM-Hub/internal/player"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/op/paint"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

type art struct {
	palette sleevePalette
	cancel  context.CancelFunc
	pic     paint.ImageOp
	tone    C
	seen    uint64
	failed  time.Time
	arrived time.Time
}
type artRequest struct {
	src   string
	ctx   context.Context
	entry *art
}
type Artwork struct {
	items       map[string]*art
	index       uint64
	visibleFrom uint64
	ch          chan artRequest
	later       func(time.Time)
	dir         string
	ctx         context.Context
	post        func(func())
	disc        paint.ImageOp
	shadows     [2]paint.ImageOp
}

func pictures(u *UI) *Artwork {
	a := &Artwork{items: map[string]*art{}, ch: make(chan artRequest, 80), ctx: u.ctx, dir: filepath.Join(u.dir, "covers"), post: u.post, later: u.later}
	os.MkdirAll(a.dir, 0700)
	for range 3 {
		go a.worker()
	}
	go a.clean()
	return a
}
func (a *Artwork) clean() {
	fs, _ := os.ReadDir(a.dir)
	if len(fs) < 400 {
		return
	}
	for _, f := range fs {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".art") && len(f.Name()) == 36 {
			if s, e := f.Info(); e == nil && time.Since(s.ModTime()) > 7*24*time.Hour {
				os.Remove(filepath.Join(a.dir, f.Name()))
			}
		}
	}
}
func (a *Artwork) get(src string) *art {
	if src == "" {
		return nil
	}
	a.index++
	if x := a.items[src]; x != nil && (x.failed.IsZero() || time.Since(x.failed) < time.Minute) {
		if !x.failed.IsZero() && a.later != nil {
			a.later(x.failed.Add(time.Minute))
		}
		x.seen = a.index
		return x
	}
	if strings.HasPrefix(src, "embedded:") {
		return nil
	}
	for len(a.items) >= 46 && a.items[src] == nil {
		var oldest string
		seq := a.index
		if a.visibleFrom > 0 {
			seq = a.visibleFrom
		}
		for k, v := range a.items {
			if v.seen < seq {
				seq = v.seen
				oldest = k
			}
		}
		if oldest == "" {
			break
		}
		if old := a.items[oldest]; old != nil && old.cancel != nil {
			old.cancel()
		}
		delete(a.items, oldest)
	}
	ctx, cancel := context.WithCancel(a.ctx)
	entry := &art{seen: a.index, cancel: cancel}
	select {
	case a.ch <- artRequest{src, ctx, entry}:
		a.items[src] = entry
	default:
		cancel()
		if a.later != nil {
			a.later(time.Now().Add(150 * time.Millisecond))
		}
	}
	return a.items[src]
}

// In the lyric view only one sleeve is on screen. Keep a few recent
// neighbours for track changes, including local embedded covers. The
// compressed copies on disk remain available when the library reopens.
func (a *Artwork) trimBehindPlayer(current string) {
	if len(a.items) <= 8 {
		return
	}
	for src, item := range a.items {
		if src == current || a.index-item.seen < 8 {
			continue
		}
		if item.cancel != nil {
			item.cancel()
		}
		delete(a.items, src)
	}
}
func (a *Artwork) worker() {
	for {
		select {
		case <-a.ctx.Done():
			return
		case job := <-a.ch:
			if job.ctx.Err() != nil {
				continue
			}
			im, c := a.readContext(job.ctx, job.src, true)
			var palette sleevePalette
			if im != nil {
				palette = sampleSleeve(im)
			}
			job.entry.cancel()
			a.post(func() {
				if t := a.items[job.src]; t == job.entry {
					t.cancel = nil
					if im != nil {
						t.pic = paint.NewImageOp(im)
						t.tone = c
						t.palette = palette
						t.arrived = time.Now()
					} else {
						t.failed = time.Now()
					}
				}
			})
		}
	}
}
func (a *Artwork) readContext(parent context.Context, src string, cache bool) (*image.RGBA, C) {
	return a.readFrom(parent, sleeveHTTP, src, cache)
}
func (a *Artwork) readFrom(parent context.Context, client *http.Client, src string, cache bool) (*image.RGBA, C) {
	sources := artworkVariants(T{Cover: src}, false)
	if len(sources) == 0 || parent.Err() != nil {
		return nil, C{}
	}
	path := filepath.Join(a.dir, fmt.Sprintf("%x.art", sha256.Sum256([]byte(src)))[:32]+".art")
	if buf, err := os.ReadFile(path); err == nil {
		if im := decodeThumbnail(buf); im != nil {
			return makeCover(im)
		}
	}
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	for _, candidate := range sources {
		if ctx.Err() != nil {
			break
		}
		attempt, stop := context.WithTimeout(ctx, 5*time.Second)
		im, buf, status := fetchThumbnail(attempt, client, candidate)
		stop()
		if status == http.StatusTooManyRequests {
			break
		}
		if im != nil && ctx.Err() == nil {
			if cache && len(buf) < 1<<20 {
				os.WriteFile(path, buf, 0600)
			}
			return makeCover(im)
		}
	}
	return nil, C{}
}

func fetchThumbnail(ctx context.Context, client *http.Client, src string) (image.Image, []byte, int) {
	req, e := http.NewRequestWithContext(ctx, "GET", src, nil)
	if e != nil {
		return nil, nil, 0
	}
	res, e := client.Do(req)
	if e != nil {
		return nil, nil, 0
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.ContentLength > 5<<20 {
		return nil, nil, res.StatusCode
	}
	buf, e := io.ReadAll(io.LimitReader(res.Body, (5<<20)+1))
	if e != nil || ctx.Err() != nil {
		return nil, nil, res.StatusCode
	}
	return decodeThumbnail(buf), buf, res.StatusCode
}

func decodeThumbnail(buf []byte) image.Image {
	if len(buf) > 5<<20 {
		return nil
	}
	info, _, err := image.DecodeConfig(bytes.NewReader(buf))
	if err != nil || info.Width < 1 || info.Height < 1 || info.Width > 2048 || info.Height > 2048 {
		return nil
	}
	im, _, err := image.Decode(bytes.NewReader(buf))
	if err != nil {
		return nil
	}
	return im
}
func (a *Artwork) store(key string, im *image.RGBA, c C) {
	if len(a.items) >= 46 {
		for k := range a.items {
			if strings.HasPrefix(k, "embedded:") {
				delete(a.items, k)
				break
			}
		}
	}
	a.index++
	a.items[key] = &art{seen: a.index, pic: paint.NewImageOp(im), tone: c, palette: sampleSleeve(im)}
}
func localArt(ctx context.Context, path string) (*image.RGBA, C) {
	b, e := player.Artwork(ctx, path)
	if e != nil {
		return nil, C{}
	}
	im, _, e := image.Decode(bytes.NewReader(b))
	if e != nil {
		return nil, C{}
	}
	return makeCover(im)
}
func makeCover(im image.Image) (*image.RGBA, C) {
	w := min(432, im.Bounds().Dx())
	h := max(1, w*im.Bounds().Dy()/max(1, im.Bounds().Dx()))
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(out, out.Bounds(), im, im.Bounds(), draw.Src, nil)
	return out, coverTone(out)
}
func coverTone(out *image.RGBA) C {
	w, h := out.Bounds().Dx(), out.Bounds().Dy()
	r, g, b, n := 0, 0, 0, 0
	for x := 4; x < w; x += 11 {
		for y := 4; y < h; y += 11 {
			p := out.RGBAAt(x, y)
			weight := 1 + int(max(p.R, p.G, p.B)-min(p.R, p.G, p.B))/15
			r += int(p.R) * weight
			g += int(p.G) * weight
			b += int(p.B) * weight
			n += weight
		}
	}
	n = max(1, n)
	hi := max(r, g, b) / n
	light := max(0, 100-hi)
	return C{R: byte(min(255, r/n+light)), G: byte(min(255, g/n+light)), B: byte(min(255, b/n+light+5)), A: 255}
}
func renderVinyl() paint.ImageOp {
	im := image.NewRGBA(image.Rect(0, 0, 600, 600))
	// Two opposing highlights and a fine etched runout. Evaluate the
	// directional light with dot products instead of trig per pixel.
	for y := range 600 {
		for x := range 600 {
			dx, dy := float64(x)-299.5, float64(y)-299.5
			d := math.Sqrt(dx*dx + dy*dy)
			if d >= 300.5 {
				continue
			}
			l := (dx*.828 - dy*.561) / d
			p := l * l
			p4 := p * p * p * p
			grad := p4 * p4
			reflection := grad * (.58 + .42*p4)
			groove := math.Sin(1.69*d) * 3.1
			c := 13. + 5*p + (47+4*groove)*reflection + groove
			if d < 121 || d > 289 || (d > 165 && d < 168) || (d > 217 && d < 219) || (d > 250 && d < 253) {
				c = 20 + 18*reflection
			}
			if d > 295.5 {
				c = 13 + 18*p
			}
			if d > 298.2 {
				c = 59 + 14*p
			}
			if d > 119.5 && d < 121 {
				c += 19
			}
			m := byte(max(6., min(245., c)))
			im.SetRGBA(x, y, color.RGBA{m, m, m + 2, 255})
		}
	}
	return paint.NewImageOp(im)
}
