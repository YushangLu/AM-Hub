package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

func endpoint(port int) string { return fmt.Sprintf("http://127.0.0.1:%d", port) }

var regionPattern = regexp.MustCompile("^[A-Za-z]{2}$")

// Probe checks loopback only. Never follow redirects or send login data.
func Probe(port int) string                             { return probe(context.Background(), port) }
func ProbeContext(ctx context.Context, port int) string { return probe(ctx, port) }
func probe(ctx context.Context, port int) string {
	if port < 1024 || port > 65535 {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 1250*time.Millisecond)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "GET", endpoint(port)+"/status", nil)
	if e != nil {
		return ""
	}
	client := http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, e := client.Do(req)
	if e != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return ""
	}
	var status struct {
		Code *int
		Data struct{ Regions []string }
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&status) != nil || status.Code == nil || *status.Code != 0 {
		return ""
	}
	seen := map[string]bool{}
	var codes []string
	for _, region := range status.Data.Regions {
		c := strings.ToUpper(region)
		if regionPattern.MatchString(region) && !seen[c] {
			seen[c] = true
			codes = append(codes, c)
		}
	}
	return strings.Join(codes, " / ")
}

type Service struct {
	base    string
	mu      sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
	library *libraryTransport
	region  string
}

func NewService(dataDir string) *Service {
	base := filepath.Join(dataDir, "wrapper")
	if abs, err := filepath.Abs(base); err == nil {
		base = abs
	}
	return &Service{base: base}
}
func guest() string { return filepath.Join(toolsDir(), "wrapper-lite", "qemu") }
func installed() bool {
	if runtime.GOOS != "windows" {
		return false
	}
	for _, name := range []string{"bin/qemu-system-x86_64.exe", "data.img", "vmlinuz-lite-qemu", "lite-initramfs.cpio.gz"} {
		if f, e := os.Stat(filepath.Join(guest(), name)); e != nil || !f.Mode().IsRegular() {
			return false
		}
	}
	return true
}
func (s *Service) Installed() bool { return installed() }
func (s *Service) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.done != nil
}
func (s *Service) seal() string { return filepath.Join(s.base, "session.dpapi") }

func (s *Service) HasSession() bool {
	f, e := os.Lstat(s.seal())
	return e == nil && f.Mode().IsRegular() && f.Size() > 0
}

// Forget only removes the encrypted session managed by this app.
func (s *Service) Forget() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done != nil {
		return errors.New("请先停止本机服务")
	}
	err := os.Remove(s.seal())
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Region returns the last validated status of the running playback service.
func (s *Service) Region() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.region
}

// Start returns when playback is ready. The caller's context controls
// startup only; after that Stop owns the worker's lifetime.
// A saved account can verify the private library as soon as the guest
// publishes its authenticated bridge. Playback readiness is independent.
func (s *Service) Start(ctx context.Context, port int, prompt LoginPrompt, progress func(string), libraryReady func()) error {
	if libraryReady == nil {
		libraryReady = func() {}
	}
	if progress == nil {
		progress = func(string) {}
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	if port < 1024 || port > 65535 {
		return errors.New("服务端口无效")
	}
	if !s.Installed() {
		return errors.New("未安装本机服务，请连接外部 wrapper-lite")
	}
	s.mu.Lock()
	if s.done != nil {
		s.mu.Unlock()
		return errors.New("本机服务正在运行或启动")
	}
	life, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.cancel = cancel
	s.done = done
	s.mu.Unlock()
	ready := make(chan error, 1)
	detach := context.AfterFunc(ctx, cancel)
	go func() {
		e := s.serve(life, port, prompt, func() { ready <- nil }, progress, libraryReady)
		cancel()
		s.mu.Lock()
		s.cancel = nil
		s.region = ""
		if s.library != nil {
			s.library.transport.CloseIdleConnections()
			s.library = nil
		}
		s.done = nil
		close(done)
		s.mu.Unlock()
		if e != nil {
			select {
			case ready <- e:
			default:
			}
		}
	}()
	e := <-ready
	detach()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return e
}
func (s *Service) Stop() {
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

func vacant(port int) bool {
	listener, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if e != nil {
		return false
	}
	listener.Close()
	return true
}
