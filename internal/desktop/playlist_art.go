package desktop

import (
	"context"
	"errors"
	"image"
	"time"

	"gioui.org/op/paint"
	"github.com/YushangLu/AM-Hub/internal/catalog"
	"github.com/YushangLu/AM-Hub/internal/model"
	"golang.org/x/image/draw"
)

type playlistSource interface {
	LibrarySession() (uint64, bool)
	PlaylistArtwork(context.Context, string, uint64) (*model.PlaylistArt, error)
	PlaylistSamples(context.Context, string, uint64) ([]string, error)
}

type playlistCovers struct {
	source     playlistSource
	epoch      uint64
	items      map[string]*playlistEntry
	active     int
	pauseUntil time.Time
}
type playlistEntry struct {
	art
	revision, primary string
	complete, done    bool
	after             time.Time
	cancel            context.CancelFunc
}

func (p *playlistCovers) drop(id string) {
	if x := p.items[id]; x != nil && x.cancel != nil {
		x.cancel()
	}
	delete(p.items, id)
}

func (p *playlistCovers) reset(epoch uint64) {
	for id := range p.items {
		p.drop(id)
	}
	p.epoch = epoch
	p.pauseUntil = time.Time{}
}

// All cache and job ownership changes run on the Gio thread. Only visible
// cards can start work. Keep finished covers when going into a playlist.
func (u *UI) trimPlaylistCovers() {
	p := &u.playlistImages
	if len(p.items) == 0 {
		return
	}
	if v, ok := p.source.LibrarySession(); !ok || p.epoch != v {
		p.reset(v)
		return
	}
	for id, x := range p.items {
		if x.seen != u.frame && !x.done {
			p.drop(id)
		}
	}
	limit := 40
	if u.theatre.active {
		limit = 6
	}
	for len(p.items) > limit {
		oldest, seen := "", u.frame
		for id, x := range p.items {
			if x.seen < seen {
				oldest, seen = id, x.seen
			}
		}
		if oldest == "" {
			break
		}
		p.drop(oldest)
	}
}

func (u *UI) playlistCover(primary string, meta *model.PlaylistArt) *art {
	if meta == nil {
		return u.imgs.get(primary)
	}
	p := &u.playlistImages
	if p.source == nil {
		p.source = u.client
	}
	epoch, ok := p.source.LibrarySession()
	if p.epoch != epoch || !ok {
		p.reset(epoch)
	}
	if !ok {
		return nil
	}
	if p.items == nil {
		p.items = make(map[string]*playlistEntry)
	}
	id, now := meta.ID, u.g.Now
	x := p.items[id]
	if x != nil && ((meta.Revision != "" && x.revision != "" && x.revision != meta.Revision) ||
		(primary != "" && primary != x.primary) ||
		(meta.Complete && !x.complete && x.pic.Size().X == 0) ||
		(!x.failed.IsZero() && !now.Before(x.failed.Add(time.Minute)))) {
		p.drop(id)
		x = nil
	}
	if x == nil {
		x = &playlistEntry{primary: primary, revision: meta.Revision, complete: meta.Complete, after: now.Add(70 * time.Millisecond)}
		p.items[id] = x
	}
	x.seen = u.frame
	if !x.failed.IsZero() {
		u.later(x.failed.Add(time.Minute))
	}
	if x.done || x.cancel != nil {
		return &x.art
	}
	if now.Before(x.after) {
		u.later(x.after)
		return &x.art
	}
	if now.Before(p.pauseUntil) {
		u.later(p.pauseUntil)
		return &x.art
	}
	if p.active >= 2 {
		return &x.art
	}
	p.active++
	ctx, cancel := context.WithTimeout(u.ctx, 18*time.Second)
	x.cancel = cancel
	src, imgs := p.source, u.imgs
	u.workers.Add(1)
	go func() {
		defer u.workers.Done()
		defer cancel()
		im, tone, err := resolvePlaylist(ctx, src, epoch, meta, func(s string) (*image.RGBA, C) {
			request, stop := context.WithTimeout(ctx, 4*time.Second)
			defer stop()
			return imgs.readContext(request, s, false)
		})
		u.post(func() {
			p.active--
			if p.epoch != epoch || p.items[id] != x {
				return
			}
			if v, ok := src.LibrarySession(); !ok || v != epoch {
				p.drop(id)
				return
			}
			x.cancel = nil
			x.done = true
			if errors.Is(err, catalog.ErrRateLimited) {
				p.pauseUntil = u.g.Now.Add(time.Minute)
			}
			if im == nil {
				x.failed = u.g.Now
			} else {
				x.pic = paint.NewImageOp(im)
				x.tone = tone
				x.arrived = u.g.Now
			}
		})
	}()
	return &x.art
}

// A detail response may omit the image shown in the originating card.
// Reuse the card and existing collection art, without any new catalog
// lookups. Private playlists keep their session-bound resolver and cache.
func (u *UI) detailCover(p Page) *art {
	if p.PlaylistArt != nil {
		return u.playlistCover(p.Cover, p.PlaylistArt)
	}
	primary := u.imgs.get(p.Cover)
	if primary != nil && primary.pic.Size().X > 0 {
		return primary
	}
	if src := u.screen.CardCover; src != "" && src != p.Cover {
		if card := u.imgs.get(src); card != nil && card.failed.IsZero() {
			return card
		}
	}
	if primary != nil && primary.failed.IsZero() {
		return primary
	}
	// Only try a few distinct covers, one at a time. Large playlists
	// should never cause a burst of requests just to fill the header.
	seen := map[string]bool{"": true, p.Cover: true, u.screen.CardCover: true}
	try := func(src string) *art {
		if !seen[src] && len(seen) < 7 {
			seen[src] = true
			if a := u.imgs.get(src); a != nil && a.failed.IsZero() {
				return a
			}
		}
		return nil
	}
	for _, album := range p.Albums[:min(8, len(p.Albums))] {
		if a := try(album.Cover); a != nil {
			return a
		}
	}
	for _, song := range p.Songs[:min(16, len(p.Songs))] {
		if a := try(song.Cover); a != nil {
			return a
		}
	}
	return primary
}

// Try Apple artwork before building a tile. Do not send library headers to
// artwork servers or store the association between a playlist and its tracks.
func resolvePlaylist(ctx context.Context, src playlistSource, epoch uint64, meta *model.PlaylistArt, read func(string) (*image.RGBA, C)) (*image.RGBA, C, error) {
	tried := make(map[string]bool)
	load := func(s string) (*image.RGBA, C) {
		if s == "" || tried[s] || ctx.Err() != nil {
			return nil, C{}
		}
		tried[s] = true
		return read(s)
	}
	for _, s := range meta.Direct {
		if im, c := load(s); im != nil {
			return im, c, nil
		}
	}
	var lookupErr error
	samples := meta.Samples
	needTracks := !meta.Complete
	if !meta.Complete && ctx.Err() == nil {
		info, err := src.PlaylistArtwork(ctx, meta.ID, epoch)
		lookupErr = err
		if err == nil && info != nil {
			needTracks = !info.Complete
			for _, s := range info.Direct {
				if im, c := load(s); im != nil {
					return im, c, nil
				}
			}
			if len(info.Samples) > 0 {
				samples = info.Samples
			}
		}
	}
	var tiles []*image.RGBA
	var tone C
	collect := func(urls []string) {
		for _, s := range urls {
			if len(tiles) == 4 || ctx.Err() != nil {
				break
			}
			if im, c := load(s); im != nil {
				tiles = append(tiles, im)
				tone = c
			}
		}
	}
	collect(samples)
	if len(tiles) == 0 && needTracks && lookupErr == nil && ctx.Err() == nil {
		more, err := src.PlaylistSamples(ctx, meta.ID, epoch)
		lookupErr = err
		collect(more)
	}
	if len(tiles) == 0 {
		return nil, C{}, lookupErr
	}
	if len(tiles) == 1 {
		return tiles[0], tone, lookupErr
	}
	im, c := tileCovers(tiles)
	return im, c, lookupErr
}

// Cover-crop each panel around the centre. No stretching, empty cells or
// duplicated tiles when only two or three distinct albums are available.
func tileCovers(tiles []*image.RGBA) (*image.RGBA, C) {
	const half = 192
	const side = 2 * half
	out := image.NewRGBA(image.Rect(0, 0, side, side))
	panels := []image.Rectangle{image.Rect(0, 0, half, half), image.Rect(half, 0, side, half), image.Rect(0, half, half, side), image.Rect(half, half, side, side)}
	switch len(tiles) {
	case 2:
		panels[0].Max.Y, panels[1].Max.Y = side, side
	case 3:
		panels[0].Max.Y = side
		panels[2] = panels[3]
	}
	for i, im := range tiles {
		rect, b := panels[i], im.Bounds()
		w, h := min(b.Dx(), max(1, b.Dy()*rect.Dx()/rect.Dy())), min(b.Dy(), max(1, b.Dx()*rect.Dy()/rect.Dx()))
		crop := image.Rect(0, 0, w, h).Add(b.Min.Add(image.Pt((b.Dx()-w)/2, (b.Dy()-h)/2)))
		draw.ApproxBiLinear.Scale(out, rect, im, crop, draw.Src, nil)
	}
	return out, coverTone(out)
}
