package catalog

import (
	"context"
	"github.com/YushangLu/AM-Hub/internal/model"
	"os"
	"strings"
	"testing"
)

func TestManifestSpecs(t *testing.T) {
	text, err := parseSpecs(`#EXTM3U
#EXT-X-STREAM-INF:BANDWIDTH=10300,AUDIO="audio-alac-stereo-44100-16"
first.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=12000,AUDIO="audio-alac-stereo-44100-24"
second.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=8000,AUDIO="audio-stereo-256"
third.m3u8`)
	if err != nil || !strings.Contains(text, "24 位 / 44.1 kHz") || !strings.Contains(text, "16 位") || !strings.Contains(text, "256") {
		t.Fatal(text, err)
	}
	if _, e := parseSpecs("no data"); e == nil {
		t.Fatal("missing specs")
	}
}
func TestPublicSpecCheck(t *testing.T) {
	if os.Getenv("MUSICDL_TEST_SPECS") != "1" {
		t.Skip("online public metadata only")
	}
	c := New()
	s, e := c.TrackSpecs(context.Background(), model.Track{ID: "1440808312", Region: "us"}, 0)
	if e != nil {
		t.Fatal(e)
	}
	t.Log(s)
}
