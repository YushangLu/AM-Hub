package player

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/YushangLu/AM-Hub/internal/model"
)

func TestLyricServiceCacheAndRefresh(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/lyrics" || r.URL.Query().Get("syllable") != "0" || r.URL.Query().Get("adamId") != "12345" {
			t.Errorf("unexpected request %v", r.URL)
			http.Error(w, "", 404)
			return
		}
		lyrics := "<tt><head><p begin=\"0s\">metadata</p></head><body><div><p begin=\"01:02.243\">晚安</p><p><span begin=\"2640ms\">星</span><span>空</span></p><p>untimed</p></div></body></tt>"
		if count.Add(1) > 1 {
			lyrics = "[00:03.053]新版\n[01:03.480]下一行"
		}
		json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"adamId": "12345", "lyrics": lyrics}})
	}))
	defer srv.Close()
	ctx := context.Background()
	dir := t.TempDir()
	opt := LyricOptions{Dir: dir, Port: srv.Listener.Addr().(*net.TCPAddr).Port}
	track := model.Track{ID: "12345", Title: "测试", Artist: "样例", Seconds: 140}
	load := func(want string) LyricResult {
		t.Helper()
		// Both service URLs are local. Any unplanned fallback is a test error.
		v, err := loadLyrics(ctx, track, opt, srv.URL)
		if err != nil || v.Source != want || !v.Synced || len(v.Lines) != 2 {
			t.Fatalf("lookup %+v, %v", v, err)
		}
		return v
	}
	v := load("Apple Music")
	if v.Lines[0].At != 2.64 || v.Lines[0].Text != "星空" || v.Lines[1].At != 62.243 || filepath.Dir(v.Path) != filepath.Join(dir, "lyrics") {
		t.Fatal(v)
	}
	data, err := os.ReadFile(v.Path)
	if err != nil || string(data) != "[00:02.640]星空\n[01:02.243]晚安\n" {
		t.Fatal(err, string(data))
	}
	load("歌词缓存")
	opt.Offline = true
	opt.Refresh = true
	load("歌词缓存")
	if count.Load() != 1 {
		t.Fatal("cache or offline hit the network")
	}
	opt.Offline = false
	refreshed := load("Apple Music")
	if count.Load() != 2 || refreshed.Lines[0].Text != "新版" || refreshed.Path != v.Path {
		t.Fatal(refreshed)
	}
	opt.Offline = true
	if cached := load("歌词缓存"); cached.Lines[0].Text != "新版" {
		t.Fatal(cached)
	}
	track.ID = "12346"
	if _, e := loadLyrics(ctx, track, opt, srv.URL); e == nil {
		t.Fatal("cache used for wrong version")
	}
}

func TestLyricVersionMatching(t *testing.T) {
	dir := t.TempDir()
	track := model.Track{ID: "1234", Title: "Blue Sky (feat. A)", Artist: "Example", Album: "Sky", Seconds: 182.2, URL: "https://example.invalid/private", Path: filepath.Join(dir, "local-only.m4a")}
	if err := os.WriteFile(filepath.Join(dir, "local-only.txt"), []byte("本地纯文本"), 0600); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if strings.Contains(r.URL.String(), "private") || strings.Contains(r.URL.String(), "local-only") || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected private information")
		}
		switch r.URL.Path {
		case "/lyrics":
			json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"adamId": "99999", "lyrics": "[00:01]mismatch"}})
		case "/get":
			if r.URL.Query().Get("track_name") != track.Title || r.URL.Query().Get("duration") != "182" {
				t.Errorf("bad metadata %+v", r.URL)
			}
			json.NewEncoder(w).Encode(lyricCandidate{TrackName: track.Title, AlbumName: track.Album, ArtistName: track.Artist, Duration: 182, PlainLyrics: "plain"})
		case "/search":
			if r.URL.Query().Get("track_name") != "Blue Sky" || r.URL.Query().Get("artist_name") != track.Artist {
				t.Errorf("bad query %v", r.URL)
			}
			json.NewEncoder(w).Encode([]lyricCandidate{
				{TrackName: "Blue Sky Live", AlbumName: "Sky", ArtistName: "Example", Duration: 182, SyncedLyrics: "[00:01]live"},
				{TrackName: "Blue Sky", AlbumName: "Sky", ArtistName: "Different", Duration: 182, SyncedLyrics: "[00:01]cover"},
				{TrackName: "Blue Sky", AlbumName: "Sky", ArtistName: "Example", Duration: 189, SyncedLyrics: "[00:01]extended"},
				{TrackName: "BLUE SKY", AlbumName: "Sky", ArtistName: "Example", Duration: 183, SyncedLyrics: "[00:02.570]correct"},
			})
		default:
			t.Error("unexpected path")
		}
	}))
	defer srv.Close()
	opt := LyricOptions{Dir: dir, Port: srv.Listener.Addr().(*net.TCPAddr).Port}
	got, err := loadLyrics(context.Background(), track, opt, srv.URL)
	if err != nil || got.Source != "LRCLIB" || !got.Synced || len(got.Lines) != 1 || got.Lines[0].Text != "correct" || requests.Load() != 3 {
		t.Fatal(got, err, requests.Load())
	}
}

func TestLyricLocalAndExport(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "local.lrc")
	var raw = []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune("[offset:+40]\r\n[00:00.96]星\r\n[00:00.96]star\r\n[00:01.12]月")) {
		raw = binary.LittleEndian.AppendUint16(raw, u)
	}
	if e := os.WriteFile(target, raw, 0600); e != nil {
		t.Fatal(e)
	}
	track := model.Track{Path: filepath.Join(dir, "local.m4a")}
	got, e := LoadLyrics(context.Background(), track, LyricOptions{Dir: dir, Offline: true})
	if e != nil || !got.Synced || got.Path != target || len(got.Lines) != 2 || got.Lines[0].Text != "星  /  star" || math.Abs(got.Lines[0].At-1) > 1e-6 {
		t.Fatal(got, e)
	}
	f, e := ExportLyrics(dir, track, got.Lines)
	if e != nil || filepath.Base(f) != "local (2).lrc" {
		t.Fatal(f, e)
	}
	rows := sidecar(f)
	if len(rows) != 2 || math.Abs(rows[1].At-1.16) > .001 {
		t.Fatal(rows)
	}
	if data, _ := os.ReadFile(target); string(data) != string(raw) {
		t.Fatal("original changed")
	}
	if _, e = ExportLyrics(dir, track, []Line{{At: -1, Text: "plain"}}); e == nil {
		t.Fatal("fabricated timestamps")
	}
	f, e = ExportLyrics(dir, model.Track{Title: "../../MusicDL:Test"}, []Line{{At: 59.9999, Text: "round"}})
	if e != nil || filepath.Dir(f) != dir || sidecar(f)[0].At != 60 {
		t.Fatal(f, e)
	}
}

func TestLyricCancelAndRedirect(t *testing.T) {
	start := make(chan struct{})
	var redirected atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/get":
			http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
		case "/search":
			close(start)
			<-r.Context().Done()
		default:
			redirected.Store(true)
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, e := loadLyrics(ctx, model.Track{Title: "Song", Artist: "Artist"}, LyricOptions{}, srv.URL)
		done <- e
	}()
	select {
	case <-start:
	case <-time.After(2 * time.Second):
		t.Fatal("lookup did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err != context.Canceled || redirected.Load() {
			t.Fatal(err, redirected.Load())
		}
	case <-time.After(1 * time.Second):
		t.Fatal("lookup did not stop")
	}
}

func TestLyricPlainTextAndBoundaries(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	tk := model.Track{Path: filepath.Join(dir, "source.m4a"), Title: "Blue (feat. Test)", Artist: "Example", Album: "Sky", Seconds: 200}
	if e := os.WriteFile(filepath.Join(dir, "source.txt"), []byte("no timing\nsecond line"), 0600); e != nil {
		t.Fatal(e)
	}
	got, e := LoadLyrics(ctx, tk, LyricOptions{Dir: dir, Offline: true})
	if e != nil || got.Synced || got.Path != "" || len(got.Lines) != 2 || got.Lines[1].At != -1 {
		t.Fatal(got, e)
	}
	if _, e = os.Stat(filepath.Join(dir, "lyrics")); !os.IsNotExist(e) {
		t.Fatal("plain text should not create LRC cache")
	}
	bad := lyricCandidate{TrackName: "Blue (feat. Test) - Live", ArtistName: tk.Artist, AlbumName: tk.Album, Duration: tk.Seconds}
	if bad.score(tk, false) >= 0 {
		t.Fatal("dropped version label")
	}
	bad.TrackName = "Blue"
	bad.Duration = 0
	if bad.score(tk, false) >= 0 {
		t.Fatal("unverified alternate credit")
	}
	if len(parseLRC(strings.Repeat("a\n", maxLyricLines+1))) != 0 {
		t.Fatal("excessive line count")
	}
	if lines := parseTTML("<tt><p begin=\"2\">truncated"); len(lines) != 0 {
		t.Fatal("truncated TTML accepted")
	}
}
