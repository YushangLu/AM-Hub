package live

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestSpatialPlaylist(t *testing.T) {
	m := `#EXTM3U
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="sound",NAME="JOC",DEFAULT=YES,CHANNELS="16/JOC",URI="joc.m3u8"
#EXT-X-STREAM-INF:BANDWIDTH=870000,CODECS="ec-3",AUDIO="sound"
alternate
#EXT-X-STREAM-INF:BANDWIDTH=680000,CODECS="ec-3",AUDIO="audio-atmos-2640"
atmos
#EXT-X-STREAM-INF:BANDWIDTH=980000,CODECS="ec-3",AUDIO="audio-dolby-5.1"
ordinary
#EXT-X-STREAM-INF:BANDWIDTH=990000,CODECS="mp4a.40.2",AUDIO="audio-atmos-256"
other
#EXT-X-STREAM-INF:BANDWIDTH=1000000,CODECS="ec-3",AUDIO="audio-atmos-2768"
https://other.invalid/invalid
`
	v := spatialRenditions("https://audio.apple.com/music/master", []byte(m))
	if len(v) != 2 || v[0].url != "https://audio.apple.com/music/joc.m3u8" || v[1].url != "https://audio.apple.com/music/atmos" {
		t.Fatal(v)
	}
}

func TestAtmosChoice(t *testing.T) {
	var mode atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/m3u8":
			if mode.Load() == 3 {
				w.WriteHeader(403)
				return
			}
			fmt.Fprintf(w, `{"code":0,"data":{"m3u8":%q}}`, srv.URL+"/master")
		case "/master":
			fmt.Fprint(w, `#EXTM3U
#EXT-X-STREAM-INF:BANDWIDTH=1400000,CODECS="alac",AUDIO="audio-alac-stereo-48000-24"
lossless
#EXT-X-STREAM-INF:BANDWIDTH=800000,CODECS="ec-3",AUDIO="audio-atmos-2768"
spatial
`)
		case "/lossless", "/spatial":
			fmt.Fprintf(w, "#EXTM3U\n#EXT-X-TARGETDURATION:3\n#EXT-X-MAP:URI=\"%s-init\"\n#EXTINF:3,\nseg\n#EXT-X-ENDLIST\n", r.URL.Path)
		case "/lossless-init":
			fmt.Fprint(w, "test audio alac init")
		case "/spatial-init":
			fmt.Fprint(w, "mock frmaec-3")
			switch mode.Load() {
			case 0:
				w.Write([]byte{0, 0, 0, 15, 'd', 'e', 'c', '3', 24, 0, 32, 15, 0, 1, 16})
			case 1:
				w.Write([]byte{0, 0, 0, 13, 'd', 'e', 'c', '3', 24, 0, 32, 15, 0})
			case 2:
				w.Write([]byte{0, 0, 0, 16, 'd', 'e', 'c', '3', 24, 0, 32, 15, 0, 1, 16})
			}
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	for i := range 4 {
		mode.Store(int32(i))
		x, err := chooseStream(context.Background(), srv.URL, "1", 0, true)
		if i == 3 {
			if ExitStatus(err) != 27 {
				t.Fatal("unauthorized fallback")
			}
			continue
		}
		if err != nil || x.segmented == nil || x.segmented.atmos != (i == 0) || x.fallback != (i != 0) || x.segmented.rate != 48000 {
			t.Fatal(i, err)
		}
		if i == 0 && x.segmented.kbps != 768 {
			t.Fatal("bitrate")
		}
	}
}
