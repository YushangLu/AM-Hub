package engine

import (
	"context"
	"fmt"
	"github.com/YushangLu/AM-Hub/internal/model"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Invoke the test binary as a local fixture instead of contacting a subscription.
func TestMain(m *testing.M) {
	if file := os.Getenv("MUSICDL_TEST_FIXTURE"); file != "" && len(os.Args) > 1 && os.Args[1] == "-c" {
		config, err := os.ReadFile("config.yaml")
		if err != nil || !strings.Contains(string(config), "lite-server") {
			os.Exit(4)
		}
		data, e := os.ReadFile(file)
		if e != nil {
			os.Exit(5)
		}
		if os.Mkdir("media", 0700) != nil {
			os.Exit(6)
		}
		if os.WriteFile("media/track.m4a", data, 0600) != nil {
			os.Exit(7)
		}
		if os.WriteFile("media/track.lrc", []byte("[00:00.20]测试"), 0600) != nil {
			os.Exit(8)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestAlbumPipeline(t *testing.T) {
	for _, k := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(k); err != nil {
			t.Skip(k)
		}
	}
	folder := t.TempDir()
	old := toolsDir()
	Configure(folder)
	defer Configure(old)
	binary := "amdl"
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err = createExclusive(path, filepath.Join(folder, binary)); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err = os.Chmod(filepath.Join(folder, binary), 0700); err != nil {
			t.Fatal(err)
		}
	}
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/status" {
			t.Errorf("unexpected path %s", r.URL.Path)
			return
		}
		fmt.Fprint(w, `{"code":0,"data":{"regions":["US"]}}`)
	}))
	defer service.Close()
	fixture := filepath.Join(folder, "sample.m4a")
	t.Setenv("MUSICDL_TEST_FIXTURE", fixture)
	encode := func(codec string) {
		args := []string{"-v", "error", "-y", "-nostdin", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo", "-t", "1", "-c:a", codec}
		if codec == "alac" {
			args = append(args, "-sample_fmt", "s32p")
		}
		if out, e := exec.Command("ffmpeg", append(args, fixture)...).CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	encode("alac")
	cfg := model.Defaults()
	cfg.Folder = folder
	cfg.Port = service.Listener.Addr().(*net.TCPAddr).Port
	ctx := context.Background()
	track := model.Track{ID: "8765", Title: "夜", Region: "us", Artist: "测试", Seconds: 1, AlbumURL: "https://music.apple.com/us/album/1234"}
	job := model.Job{Track: track, Index: 1, Group: "合成专辑", Settings: cfg}
	for j := range 2 {
		got, e := Download(ctx, job, nil)
		if e != nil || !strings.Contains(got.Info, "24 位 / 44.1 kHz") || !strings.Contains(got.Info, "自动适配") {
			t.Fatal(e, got.Info)
		}
		stem := filepath.Join(folder, "合成专辑", "01 测试 - 夜")
		if j == 1 {
			stem += " (2)"
		}
		if got.Path != stem+".m4a" {
			t.Fatal(got.Path)
		}
		if _, e = os.Stat(stem + ".lrc"); e != nil {
			t.Fatal(e)
		}
	}
	encode("aac")
	if _, e := Download(ctx, job, nil); e == nil {
		t.Fatal("lossy substitution")
	}
	if stale, _ := filepath.Glob(filepath.Join(folder, ".musicdl-*")); len(stale) > 0 {
		t.Fatal("staging not cleaned up")
	}
}
