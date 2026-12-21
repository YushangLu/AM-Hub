package desktop

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/input"
	"github.com/YushangLu/AM-Hub/internal/catalog"
	"github.com/YushangLu/AM-Hub/internal/model"
)

type coverFixture struct {
	epoch            uint64
	info             model.PlaylistArt
	tracks           []string
	details, samples int
	err              error
}

func (f *coverFixture) LibrarySession() (uint64, bool) { return f.epoch, f.epoch != 0 }
func (f *coverFixture) PlaylistArtwork(context.Context, string, uint64) (*model.PlaylistArt, error) {
	f.details++
	return &f.info, f.err
}
func (f *coverFixture) PlaylistSamples(context.Context, string, uint64) ([]string, error) {
	f.samples++
	return f.tracks, nil
}
func colorTile(key string) (*image.RGBA, C) {
	if key == "bad" {
		return nil, C{}
	}
	im := image.NewRGBA(image.Rect(0, 0, 16, 12))
	draw.Draw(im, im.Bounds(), image.NewUniform(color.RGBA{R: key[0], A: 255}), image.Point{}, draw.Src)
	return im, C{R: key[0], A: 255}
}

func TestPlaylistFallback(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		direct, detail, embedded, tracks []string
		complete                         bool
		pixels                           string
		details, samples                 int
	}{
		{"list wins", []string{"a", "b"}, nil, nil, nil, false, "aaaa", 0, 0},
		{"broken primary", []string{"bad", "b"}, nil, nil, nil, false, "bbbb", 0, 0},
		{"detail wins", nil, []string{"z"}, []string{"a", "b"}, nil, false, "zzzz", 1, 0},
		{"deduplicate and skip broken", []string{"bad"}, []string{"bad"}, nil, []string{"a", "a", "bad", "b", "c", "d", "e"}, false, "abcd", 1, 1},
		{"two albums", nil, nil, []string{"a", "b"}, nil, false, "abab", 1, 0},
		{"three albums", nil, nil, []string{"a", "b", "c"}, nil, false, "abac", 1, 0},
		{"one album", nil, nil, nil, []string{"a", "a"}, false, "aaaa", 1, 1},
		{"no artwork", nil, nil, nil, nil, false, "", 1, 1},
		{"complete detail", nil, nil, []string{"a", "b", "c", "d"}, nil, true, "abcd", 0, 0},
		{"empty detail", nil, nil, nil, nil, true, "", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &coverFixture{info: model.PlaylistArt{Direct: tc.detail, Samples: tc.embedded}, tracks: tc.tracks}
			m := &model.PlaylistArt{ID: "p.1", Direct: tc.direct, Complete: tc.complete}
			if tc.complete {
				m.Samples = tc.embedded
			}
			seen := map[string]bool{}
			im, _, err := resolvePlaylist(context.Background(), f, 1, m, func(key string) (*image.RGBA, C) {
				if seen[key] || key == "e" {
					t.Fatalf("unexpected load %s", key)
				}
				seen[key] = true
				return colorTile(key)
			})
			if err != nil || f.samples != tc.samples || f.details != tc.details {
				t.Fatalf("request count %+v error %v", f, err)
			}
			pixels := ""
			if im != nil {
				w, h := im.Bounds().Dx(), im.Bounds().Dy()
				for _, y := range []int{h / 4, 3 * h / 4} {
					for _, x := range []int{w / 4, 3 * w / 4} {
						pixels += string([]byte{im.RGBAAt(x, y).R})
					}
				}
			}
			if pixels != tc.pixels {
				t.Fatalf("got %q want %q", pixels, tc.pixels)
			}
		})
	}
}
func TestPlaylistCancelAndQuota(t *testing.T) {
	f := &coverFixture{err: catalog.ErrRateLimited}
	meta := &model.PlaylistArt{ID: "p.test"}
	if _, _, err := resolvePlaylist(context.Background(), f, 1, meta, colorTile); !errors.Is(err, catalog.ErrRateLimited) || f.samples != 0 {
		t.Fatal("continued after rate limit")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	meta.Direct = []string{"a"}
	if im, _, _ := resolvePlaylist(ctx, f, 1, meta, colorTile); im != nil || f.details != 1 {
		t.Fatal("continued after cancel")
	}
}

type waitingLibrary struct{ started chan context.Context }

func (*waitingLibrary) LibrarySession() (uint64, bool) { return 1, true }
func (l *waitingLibrary) PlaylistArtwork(ctx context.Context, _ string, _ uint64) (*model.PlaylistArt, error) {
	l.started <- ctx
	<-ctx.Done()
	return nil, ctx.Err()
}
func (*waitingLibrary) PlaylistSamples(context.Context, string, uint64) ([]string, error) {
	panic("unexpected track request")
}
func TestPlaylistVisibilityAndConcurrency(t *testing.T) {
	l := &waitingLibrary{started: make(chan context.Context, 4)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	u := &UI{Core: Core{ctx: ctx, wake: func() {}, pending: make(chan func(), 8)}}
	u.playlistImages.source = l
	var router input.Router
	u.g.Source = router.Source()
	u.g.Now = time.Now()
	meta := []*model.PlaylistArt{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	render := func() {
		u.frame++
		for _, m := range meta {
			u.playlistCover("", m)
		}
		u.trimPlaylistCovers()
		u.g.Now = u.g.Now.Add(time.Second)
	}
	render()
	if u.playlistImages.active != 0 {
		t.Fatal("loaded during fast scroll")
	}
	render()
	render()
	if u.playlistImages.active != 2 {
		t.Fatal("expected two jobs")
	}
	for range 2 {
		select {
		case <-l.started:
		case <-time.After(time.Second):
			t.Fatal("worker did not start")
		}
	}
	u.frame++
	u.trimPlaylistCovers()
	for range 2 {
		select {
		case fn := <-u.pending:
			fn()
		case <-time.After(time.Second):
			t.Fatal("worker did not cancel")
		}
	}
	u.workers.Wait()
	if u.playlistImages.active != 0 || len(u.playlistImages.items) != 0 {
		t.Fatal("stale callback after leaving grid")
	}
}

func TestPlaylistMemoryCacheAndLogout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &coverFixture{epoch: 1}
	u := &UI{Core: Core{ctx: ctx, wake: func() {}, pending: make(chan func(), 8)}}
	u.playlistImages.source = f
	var router input.Router
	u.g.Source = router.Source()
	u.g.Now = time.Now()
	u.imgs = &Artwork{dir: t.TempDir(), ctx: ctx}
	var tracks []string
	for _, id := range []string{"a", "b", "c", "d"} {
		s := "https://a.mzstatic.com/" + id + ".png"
		tracks = append(tracks, s)
		file, err := os.Create(filepath.Join(u.imgs.dir, fmt.Sprintf("%x.art", sha256.Sum256([]byte(s)))[:32]+".art"))
		if err != nil {
			t.Fatal(err)
		}
		im, _ := colorTile(id)
		if err = png.Encode(file, im); err != nil {
			t.Fatal(err)
		}
		file.Close()
	}
	f.tracks = tracks
	m := &model.PlaylistArt{ID: "p.f", Revision: "a"}
	render := func(meta *model.PlaylistArt) *art {
		u.frame++
		u.g.Now = u.g.Now.Add(100 * time.Millisecond)
		a := u.playlistCover("", meta)
		u.trimPlaylistCovers()
		return a
	}
	render(m)
	pic := render(m)
	select {
	case fn := <-u.pending:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("timeout")
	}
	u.workers.Wait()
	if pic.pic.Size() != image.Pt(384, 384) || f.details != 1 || f.samples != 1 {
		t.Fatal("missing composed artwork")
	}
	if render(&model.PlaylistArt{ID: m.ID, Revision: "a", Complete: true, Samples: tracks}) != pic || render(m) != pic || u.playlistImages.active != 0 {
		t.Fatal("did not reuse grid picture in detail")
	}
	if files, err := os.ReadDir(u.imgs.dir); err != nil || len(files) != 4 {
		t.Fatal("wrote a private composite to disk")
	}
	if next := render(&model.PlaylistArt{ID: m.ID, Revision: "b"}); next == pic || next.pic.Size().X != 0 {
		t.Fatal("stale revision")
	}
	f.epoch = 0
	if render(m) != nil || len(u.playlistImages.items) != 0 {
		t.Fatal("logout did not clear cache")
	}
}
