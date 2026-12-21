package live

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestRenditionOrder(t *testing.T) {
	const master = `#EXTM3U
#EXT-X-STREAM-INF:BANDWIDTH=1700000,CODECS="alac",AUDIO="audio-alac-stereo-44100-16"
low
#EXT-X-STREAM-INF:BANDWIDTH=1200000,CODECS="alac",AUDIO="audio-alac-stereo-44100-24"
good
#EXT-X-STREAM-INF:BANDWIDTH=9100000,CODECS="alac",AUDIO="audio-alac-stereo-96000-24"
better
#EXT-X-STREAM-INF:BANDWIDTH=12100000,CODECS="alac",AUDIO="audio-alac-stereo-192000-24"
best
#EXT-X-STREAM-INF:BANDWIDTH=9800000,CODECS="ec-3",AUDIO="audio-alac-stereo-48000-24"
bad
#EXT-X-STREAM-INF:BANDWIDTH=2000000,CODECS="alac",AUDIO="audio-alac-stereo-48000-24"
https://other.invalid/audio
`
	for limit, expected := range map[int]int{48000: 44100, 96000: 96000, 192000: 192000} {
		v, e := renditions("https://audio.apple.com/path/master", []byte(master), limit)
		if e != nil || len(v) < 2 || v[0].hz != expected || v[0].bits != 24 || v[len(v)-1].bits != 16 {
			t.Fatal(limit, e, v)
		}
	}
}
func TestStrictAndFallback(t *testing.T) {
	var calls, denied atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/m3u8":
			if code := denied.Load(); code != 0 {
				w.WriteHeader(int(code))
				return
			}
			fmt.Fprintf(w, `{"code":0,"data":{"m3u8":%q}}`, srv.URL+"/master")
		case "/master":
			fmt.Fprint(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=270000,CODECS=\"mp4a.40.2\"\naac\n")
		case "/webplayback":
			calls.Add(1)
			fmt.Fprintf(w, `{"code":0,"data":{"m3u8":%q}}`, srv.URL+"/aac")
		case "/aac":
			fmt.Fprint(w, "#EXTM3U\n#EXT-X-TARGETDURATION:5\n#EXT-X-MAP:URI=\"init\"\n#EXTINF:4,\nmedia\n#EXT-X-ENDLIST\n")
		case "/init":
			fmt.Fprint(w, "init")
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	if _, err := selectStream(ctx, srv.URL, "1", -192000); ExitStatus(err) != 30 || calls.Load() != 0 {
		t.Fatal("strict mode tried AAC", err)
	}
	v, e := selectStream(ctx, srv.URL, "1", 48000)
	if e != nil || !v.fallback || v.segmented != nil || calls.Load() != 1 {
		t.Fatal("missing fallback", e)
	}
	v, e = chooseStream(ctx, srv.URL, "1", 0, true)
	if e != nil || !v.fallback || v.segmented != nil || calls.Load() != 2 {
		t.Fatal("missing Atmos to AAC fallback", e)
	}
	for code, status := range map[int32]int{401: 27, 403: 27, 429: 29} {
		denied.Store(code)
		if _, err := selectStream(ctx, srv.URL, "1", 48000); ExitStatus(err) != status || calls.Load() != 2 {
			t.Fatal("denied request was retried", code, err)
		}
		if _, err := chooseStream(ctx, srv.URL, "1", 0, true); ExitStatus(err) != status || calls.Load() != 2 {
			t.Fatal("denied Atmos request was retried", code, err)
		}
	}
}
func TestLongRangeTimeline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/init" {
			fmt.Fprint(w, "test init alac 123456789")
			return
		}
		fmt.Fprint(w, "#EXTM3U\n#EXT-X-TARGETDURATION:15\n#EXT-X-MAP:URI=\"init\"\n")
		for j := range 16 {
			fmt.Fprintf(w, "#EXTINF:14.95365,\n#EXT-X-BYTERANGE:3000000@%d\nsong.m4s\n", 1020+j*3000000)
		}
		fmt.Fprint(w, "#EXT-X-ENDLIST\n")
	}))
	defer srv.Close()
	v, e := segmentedTrack(context.Background(), srv.URL, "1", rendition{url: srv.URL + "/audio", hz: 44100, bits: 24})
	if e != nil {
		t.Fatal(e)
	}
	idx, skip := v.start(101.5)
	if idx != 6 || math.Abs(skip-11.7781) > .00001 || v.parts[idx].offset != 18001020 {
		t.Fatal(idx, skip)
	}
}
