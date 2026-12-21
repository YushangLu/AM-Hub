package engine

import (
	"context"
	"fmt"
	"github.com/YushangLu/AM-Hub/internal/model"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUnavailablePlaybackSource(t *testing.T) {
	bin := os.Getenv("MUSICDL_TEST_AMDL")
	if bin == "" {
		t.Skip("supply built AMDL for streaming protocol test")
	}
	b, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	name := "amdl"
	if strings.HasSuffix(bin, ".exe") {
		name += ".exe"
	}
	if err = os.WriteFile(filepath.Join(dir, name), b, 0700); err != nil {
		t.Fatal(err)
	}
	Configure(dir)
	defer Configure("")
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/webplayback" {
			t.Error("unexpected call")
		}
		fmt.Fprint(w, `{"code":404,"msg":"private-text-not-for-display"}`)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	live, err := OpenStream(ctx, model.Track{ID: "1234", Region: "us"}, srv.Listener.Addr().(*net.TCPAddr).Port)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	_, _, err = live.Open(ctx, 0)
	if err == nil || !strings.Contains(err.Error(), "未返回这首歌的音源") || strings.Contains(err.Error(), "private-text") || requests.Load() != 1 {
		t.Fatalf("unexpected error %v attempts %d", err, requests.Load())
	}
}
