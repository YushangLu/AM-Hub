package desktop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"gioui.org/op/paint"
	"github.com/YushangLu/AM-Hub/internal/catalog"
	"github.com/YushangLu/AM-Hub/internal/player"
	"golang.org/x/image/draw"
	"image"
	stdraw "image/draw"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const maxCoverBytes = 32 << 20
const maxCoverPixels = 40_000_000

type sleeveDetail struct {
	palette  sleevePalette
	key      string
	serial   uint64
	cancel   context.CancelFunc
	ready    time.Time
	retryAt  time.Time
	original image.Image
	display  paint.ImageOp
	lensAt   time.Time
	magnify  bool
	tiles    map[image.Point]paint.ImageOp
}

// Editorial artwork can have compound suffixes such as SC.DN02.jpg.
var sizeTail = regexp.MustCompile(`(?i)/[0-9]+x[0-9]+([a-zA-Z0-9_.-]*\.(?:jpeg|jpg|png|webp|avif))$`)

// Replace only the final size segment. Preserve escaped path components
// (including %2F) and the storefront/language query exactly.
func artworkVariants(t T, hd bool) []string {
	v, err := url.Parse(t.Cover)
	if err != nil || !catalog.ArtworkHost(v) {
		return nil
	}
	path := v.EscapedPath()
	tail := sizeTail.FindStringSubmatch(path)
	if len(tail) == 0 {
		return []string{t.Cover}
	}
	base := strings.TrimSuffix(path, tail[0]) + "/"
	var out []string
	add := func(name string) {
		v.RawPath = base + name
		v.Path, _ = url.PathUnescape(v.RawPath)
		val := v.String()
		for _, s := range out {
			if s == val {
				return
			}
		}
		out = append(out, val)
	}
	if !hd {
		add(tail[0][1:])
		add("512x512" + tail[1])
		add("400x400bb.jpg")
		return out
	}
	w, h := t.ArtWidth, t.ArtHeight
	if w > 0 && h > 0 && w <= 12000 && h <= 12000 && int64(w)*int64(h) <= maxCoverPixels {
		add(fmt.Sprintf("%dx%d%s", w, h, tail[1]))
	}
	add("0x0ss.jpg")
	for _, n := range []int{3000, 2000, 1200} {
		if min(w, h) <= 0 || n < max(w, h) {
			add(fmt.Sprintf("%dx%d%s", n, n, tail[1]))
		}
	}
	add("1200x1200bb.jpg")
	return out
}

func sleeveSources(t T) []string { return artworkVariants(t, true) }

func decodeOriginal(ctx context.Context, b []byte) image.Image {
	if ctx.Err() != nil || len(b) == 0 || len(b) > maxCoverBytes {
		return nil
	}
	cfg, _, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 12000 || cfg.Height > 12000 || int64(cfg.Width)*int64(cfg.Height) > maxCoverPixels {
		return nil
	}
	im, _, e := image.Decode(bytes.NewReader(b))
	if e != nil || ctx.Err() != nil {
		return nil
	}
	return im
}

var sleeveHTTP = &http.Client{Timeout: 9 * time.Second, CheckRedirect: func(r *http.Request, hops []*http.Request) error {
	if len(hops) >= 4 || !catalog.ArtworkHost(r.URL) {
		return http.ErrUseLastResponse
	}
	return nil
}}

func fetchSleeve(ctx context.Context, dir string, t T) image.Image {
	for _, src := range sleeveSources(t) {
		if ctx.Err() != nil {
			return nil
		}
		path := filepath.Join(dir, fmt.Sprintf("%x", sha256.Sum256([]byte(src)))[:32]+".hdart")
		if st, e := os.Stat(path); e == nil && st.Size() <= maxCoverBytes {
			if b, e := os.ReadFile(path); e == nil {
				if im := decodeOriginal(ctx, b); im != nil {
					return im
				}
			}
		}
		req, e := http.NewRequestWithContext(ctx, "GET", src, nil)
		if e != nil {
			continue
		}
		res, e := sleeveHTTP.Do(req)
		if e != nil {
			continue
		}
		if res.StatusCode != http.StatusOK || res.ContentLength > maxCoverBytes {
			res.Body.Close()
			if res.StatusCode == http.StatusTooManyRequests {
				break
			}
			continue
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, maxCoverBytes+1))
		res.Body.Close()
		if e != nil {
			continue
		}
		if im := decodeOriginal(ctx, b); im != nil {
			if ctx.Err() == nil && os.WriteFile(path, b, 0600) == nil {
				trimSleeveCache(dir)
			}
			return im
		}
	}
	if t.Path != "" && ctx.Err() == nil {
		if b, e := player.OriginalArtwork(ctx, t.Path); e == nil {
			return decodeOriginal(ctx, b)
		}
	}
	return nil
}

var cacheName = regexp.MustCompile(`^[0-9a-f]{32}\.hdart$`)

// The disk budget is for our own compressed player covers only.
func trimSleeveCache(dir string) {
	var list []os.FileInfo
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !cacheName.MatchString(e.Name()) || !e.Type().IsRegular() {
			continue
		}
		if s, err := e.Info(); err == nil {
			list = append(list, s)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ModTime().After(list[j].ModTime()) })
	var total int64
	for _, s := range list {
		total += s.Size()
		if total > 64<<20 {
			os.Remove(filepath.Join(dir, s.Name()))
		}
	}
}

// Keep a single original in CPU memory, a display-size preview on the GPU,
// and only the tiles under the lens at original resolution.
func displaySleeve(src image.Image, pixels int) paint.ImageOp {
	b := src.Bounds()
	w := min(b.Dx(), max(1200, min(2400, pixels*2)))
	h := max(1, b.Dy()*w/b.Dx())
	// The decoded original is immutable. Reuse its pixels for the GPU
	// upload and the magnifier when a resize or conversion isn't needed.
	if rgba, ok := src.(*image.RGBA); ok && w == b.Dx() && b.Min == (image.Point{}) && rgba.Stride == w*4 {
		return paint.NewImageOp(rgba)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	if w == b.Dx() {
		stdraw.Draw(out, out.Bounds(), src, b.Min, stdraw.Src)
	} else {
		draw.ApproxBiLinear.Scale(out, out.Bounds(), src, b, draw.Src, nil)
	}
	return paint.NewImageOp(out)
}
func (u *UI) dropSleeve() {
	old := &u.detail
	if old.cancel != nil {
		old.cancel()
	}
	*old = sleeveDetail{serial: old.serial + 1}
}
func (u *UI) syncSleeve() {
	if !u.full {
		if u.detail.key != "" {
			u.dropSleeve()
		}
		return
	}
	t := u.now()
	if t.Path == "" {
		t.Path = u.local(t).Path
	}
	if t.Title == "" || (t.Cover == "" && t.Path == "") || strings.HasPrefix(t.Cover, "embedded:") {
		if u.detail.key != "" {
			u.dropSleeve()
		}
		return
	}
	key := ident(t) + "\x00" + t.Cover + "\x00" + t.Path
	if key == u.detail.key {
		if u.detail.retryAt.IsZero() {
			return
		}
		if u.g.Now.Before(u.detail.retryAt) {
			u.later(u.detail.retryAt)
			return
		}
	}
	u.dropSleeve()
	ctx, cancel := context.WithTimeout(u.ctx, 22*time.Second)
	u.detail.key = key
	u.detail.cancel = cancel
	serial := u.detail.serial
	pixels := u.p(newStageLayout(u.W, u.H).art.w)
	dir := u.imgs.dir
	u.workers.Add(1)
	go func() {
		defer u.workers.Done()
		defer cancel()
		// Do not start a download for a track that is merely being skipped.
		select {
		case <-ctx.Done():
			return
		case <-time.After(85 * time.Millisecond):
		}
		im := fetchSleeve(ctx, dir, t)
		if im == nil || ctx.Err() != nil {
			if u.ctx.Err() == nil && len(sleeveSources(t)) > 0 {
				u.post(func() {
					if u.detail.serial == serial {
						u.detail.retryAt = time.Now().Add(time.Minute)
					}
				})
			}
			return
		}
		pic := displaySleeve(im, pixels)
		if ctx.Err() != nil {
			return
		}
		u.post(func() { u.acceptSleeve(serial, im, pic) })
	}()
}
func (u *UI) acceptSleeve(serial uint64, im image.Image, pic paint.ImageOp) {
	if !u.full || u.detail.serial != serial {
		return
	}
	u.detail.original = im
	u.detail.palette = sampleSleeve(im)
	u.detail.display = pic
	u.detail.ready = u.g.Now
}

func (u *UI) sleeveLens(r R, h *hit) bool {
	d := &u.detail
	if u.blocked || u.drawer != "" || (!u.theatre.active && u.db.Vinyl) || u.stage.modeValue > 0 || d.original == nil || u.deck.openProgress < 1 {
		d.magnify = false
		return false
	}
	if !h.held {
		was := d.magnify
		d.magnify = false
		return was && h.released
	}
	if !d.magnify {
		if math.Hypot(h.x-h.startX, h.y-h.startY) > 6 {
			return false
		}
		deadline := h.pressAt.Add(310 * time.Millisecond)
		if u.g.Now.Before(deadline) {
			u.later(deadline)
			return false
		}
		d.magnify = true
		d.lensAt = u.g.Now
	}
	u.tip = ""
	return true
}

func (u *UI) loupe(r R, h *hit) {
	d := &u.detail
	if !d.magnify || d.original == nil {
		return
	}
	u.tip = ""
	b := d.original.Bounds()
	factor := u.anim(d.lensAt, 145)
	diameter := max(4, int(float64(min(212, r.w*52/100))*factor))
	x, y := min(r.w, max(0, int(h.x))), min(r.h, max(0, int(h.y)))
	cx := r.x + max(diameter/2, min(r.w-diameter/2, x))
	cy := r.y + max(diameter/2, min(r.h-diameter/2, y))
	ring := R{cx - diameter/2, cy - diameter/2, diameter, diameter}
	u.box(ring.shrink(-6), diameter, alpha(fg, 48))
	u.box(ring.shrink(-3), diameter, ink)
	cut := u.round(ring, diameter).Push(u.g.Ops)
	const tile = 384
	minSide := min(b.Dx(), b.Dy())
	width := max(1, u.p(diameter))
	if width > minSide {
		u.image(ring, diameter, d.display)
		cut.Pop()
		return
	}
	sx := (b.Dx()-minSide)/2 + x*minSide/r.w - width/2
	sy := (b.Dy()-minSide)/2 + y*minSide/r.h - width/2
	sx = min(max(0, sx), max(0, b.Dx()-width))
	sy = min(max(0, sy), max(0, b.Dy()-width))
	if d.tiles == nil || len(d.tiles) > 16 {
		d.tiles = map[image.Point]paint.ImageOp{}
	}
	dp := func(px int) int { return int(math.Round(float64(px) / float64(u.scale))) }
	for ty := sy / tile * tile; ty < sy+width && ty < b.Dy(); ty += tile {
		for tx := sx / tile * tile; tx < sx+width && tx < b.Dx(); tx += tile {
			key := image.Pt(tx, ty)
			img, ok := d.tiles[key]
			if !ok {
				tex := image.NewRGBA(image.Rect(0, 0, tile, tile))
				stdraw.Draw(tex, tex.Bounds(), d.original, b.Min.Add(key), stdraw.Src)
				img = paint.NewImageOp(tex)
				d.tiles[key] = img
			}
			x0, y0 := dp(tx-sx), dp(ty-sy)
			u.image(R{ring.x + x0, ring.y + y0, dp(tx+tile-sx) - x0, dp(ty+tile-sy) - y0}, 0, img)
		}
	}
	cut.Pop()
	label := R{r.x + (r.w-138)/2, r.y + r.h - 43, 138, 30}
	if h.startY > float64(r.h)/2 {
		label.y = r.y + 13
	}
	u.box(label, 15, alpha(fg, 211))
	u.text(label, fmt.Sprintf("%d × %d", b.Dx(), b.Dy()), 13, ink, true, 1)
}
