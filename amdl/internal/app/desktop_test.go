package app

import (
	"amdl/internal/config"
	"os"
	"testing"
)

func TestDesktopAlbumConfig(t *testing.T) {
	url := "https://music.apple.com/us/album/1234567890?i=2222222222"
	sf, id := checkUrl(url, "album")
	if sf != "us" || id != "1234567890" {
		t.Fatalf("album url parsed as %s %s", sf, id)
	}
	r := NewRunner(config.ConfigSet{})
	if err := r.loadConfig(config.LoadOptions{ConfigFile: os.Getenv("DESKTOP_CONFIG")}); err != nil {
		t.Fatal(err)
	}
	if r.Config.Media.GetM3u8Mode != "all" || r.Config.Media.AlacMax != 192000 || r.Config.Paths.SongFile != "{SongId}" || r.Config.Paths.Alac != "./media" || r.Config.General.LiteServer != "http://127.0.0.1:12340" {
		t.Fatalf("desktop config %s %d %s %s %s", r.Config.Media.GetM3u8Mode, r.Config.Media.AlacMax, r.Config.Paths.SongFile, r.Config.Paths.Alac, r.Config.General.LiteServer)
	}
}
