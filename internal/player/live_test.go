package player

import (
	"context"
	"fmt"
	"github.com/YushangLu/AM-Hub/internal/engine"
	"github.com/YushangLu/AM-Hub/internal/model"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// AMDL -> inherited pipes -> FFmpeg -> output. A server gate holds the rest
// of the song until a precise HTTP range seek arrives. No public network.
func TestLivePipe(t *testing.T)          { testLivePipe(t, false, false) }
func TestLosslessPipe(t *testing.T)      { testLivePipe(t, true, false) }
func TestAtmosFallbackPipe(t *testing.T) { testLivePipe(t, true, true) }
func testLivePipe(t *testing.T, alac, atmos bool) {
	bin := os.Getenv("MUSICDL_TEST_AMDL")
	if bin == "" {
		t.Skip("set MUSICDL_TEST_AMDL to the locally built helper")
	}
	data, e := os.ReadFile(bin)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	name := "amdl"
	if strings.HasSuffix(bin, ".exe") {
		name += ".exe"
	}
	if e = os.WriteFile(filepath.Join(dir, name), data, 0700); e != nil {
		t.Fatal(e)
	}
	engine.Configure(dir)
	defer engine.Configure("")
	cmd := exec.Command(tool("ffmpeg"), "-loglevel", "error", "-nostdin", "-f", "lavfi", "-i", "sine=frequency=380:duration=24", "-ac", "2", "-ar", "48000", "-c:a", "aac", "-b:a", "192k", "-f", "hls", "-hls_time", "1", "-hls_list_size", "0", "-hls_segment_type", "fmp4", "-hls_flags", "single_file", "-hls_segment_filename", "song.m4s", "audio.m3u8")
	ceiling := 0
	if alac {
		ceiling = -192000
		cmd = exec.Command(tool("ffmpeg"), "-loglevel", "error", "-nostdin", "-f", "lavfi", "-i", "sine=frequency=380:sample_rate=44100:duration=24", "-ac", "2", "-c:a", "alac", "-sample_fmt", "s32p", "-f", "hls", "-hls_time", "1", "-hls_list_size", "0", "-hls_segment_type", "fmp4", "-hls_flags", "single_file", "-hls_segment_filename", "song.m4s", "audio.m3u8")
	}
	cmd.Dir = dir
	hide(cmd)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	media, err := os.ReadFile(filepath.Join(dir, "song.m4s"))
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "audio.m3u8"))
	if err != nil {
		t.Fatal(err)
	}
	var seekRange, requests, gate atomic.Int64
	var allowIntro atomic.Bool
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/m3u8":
			requests.Add(1)
			fmt.Fprintf(w, `{"code":0,"data":{"m3u8":%q}}`, server.URL+"/master.m3u8")
		case "/master.m3u8":
			fmt.Fprint(w, `#EXTM3U
#EXT-X-STREAM-INF:BANDWIDTH=1200000,CODECS="alac",AUDIO="audio-alac-stereo-44100-24"
audio.m3u8
`)
		case "/webplayback":
			requests.Add(1)
			fmt.Fprintf(w, "{\"code\":0,\"data\":{\"m3u8\":%q}}", server.URL+"/audio.m3u8")
		case "/audio.m3u8":
			w.Write(manifest)
		case "/song.m4s":
			var lo, hi int
			if n, _ := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &lo, &hi); n != 2 || hi >= len(media) || lo < 0 || hi < lo {
				w.WriteHeader(416)
				return
			}
			if lo > len(media)/2 {
				seekRange.Store(int64(lo))
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", lo, hi, len(media)))
			w.Header().Set("Content-Length", fmt.Sprint(hi-lo+1))
			w.WriteHeader(206)
			if lo < 10000 && hi > len(media)/4 && !allowIntro.Load() {
				gate.Add(1)
				defer gate.Add(-1)
				length := 64000
				if alac {
					length = 240000
				}
				for pos := lo; pos < lo+length; pos += 8000 {
					if _, e := w.Write(media[pos : pos+8000]); e != nil {
						return
					}
					w.(http.Flusher).Flush()
					time.Sleep(18 * time.Millisecond)
				}
				select {
				case <-r.Context().Done():
				case <-time.After(12 * time.Second):
				}
				return
			}
			w.Write(media[lo : hi+1])
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	start := time.Now()
	live, e := engine.OpenSelected(ctx, model.Track{Region: "us", ID: "12345"}, server.Listener.Addr().(*net.TCPAddr).Port, engine.AudioPreference{Ceiling: ceiling, Atmos: atmos})
	if e != nil {
		t.Fatal(e)
	}
	defer live.Close()
	p := testPlayer(t)
	if os.Getenv("MUSICDL_TEST_OUTPUT") == "1" {
		p = New()
		p.SetVolume(0)
	}
	defer p.Close()
	if e := p.Stream(live, 0, 24); e != nil {
		t.Fatal(e)
	}
	wait(t, p, func(s State) bool { return s.Playing && s.Position > .05 })
	if alac {
		f := p.State().Signal
		if f.Codec != "ALAC" || f.Rate != 44100 || f.Bits != 24 || f.Fallback != atmos || f.AtmosFallback != atmos || f.Atmos {
			t.Fatalf("unexpected format %+v", f)
		}
	}
	if gate.Load() == 0 {
		t.Fatal("entire response consumed before playback")
	}
	t.Logf("cold start to first PCM with tail blocked %v", time.Since(start))
	start = time.Now()
	p.Seek(17.46)
	wait(t, p, func(s State) bool { return s.Playing && s.Position > 17.49 })
	if requests.Load() != 1 || seekRange.Load() == 0 {
		t.Fatalf("no session reuse or targeted range %d %d", requests.Load(), seekRange.Load())
	}
	t.Logf("seek to 17.46s -> PCM %v, range %d", time.Since(start), seekRange.Load())
	p.Pause()
	p.Seek(18.0)
	p.Seek(19.8)
	if !p.State().Paused || p.State().Position != 19.8 {
		t.Fatal("paused seek")
	}
	p.Resume()
	wait(t, p, func(s State) bool { return s.Playing && s.Position > 19.85 })
	if alac {
		if f := p.State().Signal; f.Codec != "ALAC" || f.Rate != 44100 || f.Bits != 24 || f.AtmosFallback != atmos || f.Atmos {
			t.Fatal(f)
		}
		end := wait(t, p, func(s State) bool { return s.Ended })
		if end.Position < 23.9 || end.Position > 24.12 {
			t.Fatalf("lossless seek drift %+v", end)
		}
		return
	}
	old := p.State()
	// A separate mock song uses a second real AMDL process. This checks that
	// both HLS sessions can decode concurrently, without any account or CDN.
	allowIntro.Store(true)
	nextLive, e := engine.OpenStream(ctx, model.Track{Region: "us", ID: "12346"}, server.Listener.Addr().(*net.TCPAddr).Port)
	if e != nil {
		t.Fatal(e)
	}
	defer nextLive.Close()
	next := testPlayer(t)
	if os.Getenv("MUSICDL_TEST_OUTPUT") == "1" {
		next = New()
		next.SetVolume(0)
	}
	defer next.Close()
	link := p.Arm(next)
	if link == nil {
		t.Fatal("unable to arm second HLS source")
	}
	select {
	case <-link.Warm():
	case <-time.After(3 * time.Second):
		t.Fatal("no prefetch")
	}
	if err := link.Prepare("", nextLive, 24); err != nil {
		t.Fatal(err)
	}
	end := wait(t, p, func(s State) bool { return s.Ended })
	if end.Position < 23.9 || end.Position > 24.12 {
		t.Fatalf("seek drift %v -> %v", old, end)
	}
	if st := next.State(); !end.Mixing || !st.Playing || st.Position < .2 || requests.Load() != 2 {
		t.Fatalf("missing live overlap %+v / %+v, sessions %d", end, st, requests.Load())
	} else {
		t.Logf("two HLS workers, second track %.2fs at handoff", st.Position)
	}
	next.Stop()
	allowIntro.Store(false)
	p.Seek(0)
	wait(t, p, func(s State) bool { return s.Playing && s.Position > .01 })
	start = time.Now()
	if e := p.Play(filepath.Join(dir, "song.m4s"), 0, 24); e != nil {
		t.Fatal(e)
	}
	wait(t, p, func(s State) bool { return s.Playing && s.Position > .04 })
	p.Stop()
	t.Logf("switch to local file %v", time.Since(start))
}
