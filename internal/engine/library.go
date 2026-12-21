package engine

import (
	"context"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The readiness file only requires a local boot. The playback service
// does additional network initialization and gets its own time budget.
func bootLimit(fresh, bridge bool) time.Duration {
	if fresh {
		return 90 * time.Second
	}
	if bridge {
		return 42 * time.Second
	}
	return 30 * time.Second
}

func reserveLibraryPort(exclude int) (int, error) {
	for range 5 {
		listener, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			return 0, e
		}
		p := listener.Addr().(*net.TCPAddr).Port
		listener.Close()
		if p != exclude {
			return p, nil
		}
	}
	return 0, errors.New("无法连接本机资料库")
}

// Each process has its own loopback port and a random per-boot capability.
// Never send requests to an independently started wrapper or a browser URL.
type libraryTransport struct {
	life             context.Context
	host, capability string
	transport        *http.Transport
}

func libraryLink(life context.Context, folder string, port int) (*libraryTransport, error) {
	b, e := os.ReadFile(filepath.Join(folder, "library.ready"))
	if e != nil {
		return nil, e
	}
	defer clear(b)
	fields := strings.Fields(string(b))
	if len(fields) != 2 || fields[0] != "LIB1" || len(fields[1]) != 64 {
		return nil, errors.New("资料库未就绪")
	}
	if _, err := hex.DecodeString(fields[1]); err != nil {
		return nil, errors.New("资料库未就绪")
	}
	return &libraryTransport{life: life, host: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), capability: fields[1],
		transport: &http.Transport{MaxIdleConnsPerHost: 4, IdleConnTimeout: 20 * time.Second, ResponseHeaderTimeout: 17 * time.Second}}, nil
}

func (s *Service) Library() http.RoundTripper {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.library == nil || s.library.life.Err() != nil {
		return nil
	}
	return s.library
}

func (t *libraryTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.life.Err() != nil || r.URL.Scheme != "https" || r.URL.Host != "api.music.apple.com" || !strings.HasPrefix(r.URL.Path, "/v1/me/") || r.URL.User != nil {
		return nil, errors.New("资料库会话不可用")
	}
	copy := r.Clone(r.Context())
	copy.URL.Scheme = "http"
	copy.URL.Host = t.host
	copy.Host = t.host
	copy.Header = make(http.Header)
	copy.Header.Set("X-MusicDL-Session", t.capability)
	resp, e := t.transport.RoundTrip(copy)
	if e == nil {
		resp.Request = r
	}
	return resp, e
}
