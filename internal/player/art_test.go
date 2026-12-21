package player

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestEmbeddedOriginal(t *testing.T) {
	track := sample(t)
	dir := t.TempDir()
	cover := filepath.Join(dir, "cover.jpg")
	audio := filepath.Join(dir, "带封面.m4a")
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 1800, 1800)), nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cover, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	c := exec.Command(tool("ffmpeg"), "-nostdin", "-v", "error", "-i", track, "-i", cover, "-map", "0:a", "-map", "1:v", "-c", "copy", "-disposition:v:0", "attached_pic", audio)
	hide(c)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	data, err := OriginalArtwork(context.Background(), audio)
	if err != nil || !bytes.Equal(data, b.Bytes()) {
		t.Fatalf("original image changed: %v", err)
	}
	data, err = Artwork(context.Background(), audio)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 480 || cfg.Height != 480 {
		t.Fatalf("thumbnail: %v %+v", err, cfg)
	}
}
