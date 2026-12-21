package desktop

import (
	"context"
	"gioui.org/op/paint"
	"github.com/YushangLu/AM-Hub/internal/catalog"
	"image"
	"os"
	"strings"
	"testing"
	"time"
)

func TestOriginalCover(t *testing.T) {
	if os.Getenv("MUSICDL_TEST_PUBLIC_ART") != "1" {
		t.Skip("public artwork integration")
	}
	c := catalog.New()
	if c.Signed() {
		t.Fatal("only anonymous access allowed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	p, e := c.Charts(ctx, "us")
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Songs) == 0 {
		t.Fatal("missing public chart tracks")
	}
	song := p.Songs[0]
	t.Logf("catalog artwork %dx%d", song.ArtWidth, song.ArtHeight)
	dir := t.TempDir()
	im := fetchSleeve(ctx, dir, song)
	if im == nil {
		t.Fatal("missing original cover")
	}
	b := im.Bounds()
	t.Logf("player source %dx%d", b.Dx(), b.Dy())
	if b.Dx() <= 640 || b.Dy() <= 640 {
		t.Fatal("thumbnail used")
	}
	if song.ArtWidth > 640 && song.ArtWidth <= 6000 && b.Dx() != song.ArtWidth {
		t.Fatalf("expected native size, got %v", b)
	}
	song.ArtWidth = 0
	song.ArtHeight = 0
	im = fetchSleeve(ctx, dir, song)
	if im == nil || im.Bounds().Dx() <= 640 {
		t.Fatal("missing artwork for an old queue entry")
	}
	t.Log("legacy rendition", im.Bounds().Size())
}

func TestSleeveSources(t *testing.T) {
	track := T{Cover: "https://is1-ssl.mzstatic.com/image/thumb/media/cover.jpg/640x640bb.jpg?x=1", ArtWidth: 3000, ArtHeight: 3000}
	candidates := sleeveSources(track)
	if len(candidates) == 0 || !strings.HasSuffix(candidates[0], "/3000x3000bb.jpg?x=1") {
		t.Fatal(candidates)
	}
	track.Cover = "https://mzstatic.com.example.org/image/thumb/a/640x640bb.jpg"
	if len(sleeveSources(track)) > 0 {
		t.Fatal("unexpected host")
	}
	var u UI
	u.full = true
	im := image.NewRGBA(image.Rect(0, 0, 40, 40))
	u.detail.serial = 2
	u.acceptSleeve(1, im, paint.NewImageOp(im))
	if u.detail.original != nil {
		t.Fatal("old track overrode new artwork")
	}
	u.acceptSleeve(2, im, paint.NewImageOp(im))
	if u.detail.original == nil {
		t.Fatal("missing current cover")
	}
	u.dropSleeve()
	if u.detail.original != nil {
		t.Fatal("cover retained after closing")
	}
}
