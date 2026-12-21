package engine

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Only a fresh, unconfigured base image. No account session or production
// library is ever connected during this test.
func TestAccountGuest(t *testing.T) {
	image := os.Getenv("MUSICDL_TEST_GUEST_IMAGE")
	base := os.Getenv("MUSICDL_TEST_GUEST_TOOLS")
	if image == "" || base == "" {
		t.Skip("optional QEMU smoke test")
	}
	Configure(base)
	defer Configure("")
	dir := t.TempDir()
	if err := copyImage(filepath.Join(guest(), "data.img"), filepath.Join(dir, "disk.img"), false); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 75*time.Second)
	defer stop()
	play, e := reserveLibraryPort(0)
	if e != nil {
		t.Fatal(e)
	}
	port, e := reserveLibraryPort(play)
	if e != nil {
		t.Fatal(e)
	}
	cmd := guestCmd(ctx, dir, play, false, port)
	for i, v := range cmd.Args {
		if v == "-initrd" {
			cmd.Args[i+1] = image
		}
	}
	start := time.Now()
	release, e := ownGuest(cmd)
	if e != nil {
		t.Fatal(e)
	}
	defer release()
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	defer func() { stop(); <-done }()
	for {
		select {
		case <-ctx.Done():
			t.Fatal("timeout waiting for bridge on empty image")
		case <-done:
			t.Fatal("guest process ended")
		case <-time.After(300 * time.Millisecond):
			link, err := libraryLink(ctx, dir, port)
			if err != nil {
				continue
			}
			client := &http.Client{Transport: link, Timeout: 4 * time.Second}
			response, err := client.Get("https://api.music.apple.com/v1/me/storefront")
			if err != nil {
				continue
			}
			response.Body.Close()
			if response.StatusCode != 401 {
				t.Fatalf("empty session status %d", response.StatusCode)
			}
			t.Log("private guest ready, missing account refused", time.Since(start))
			link.capability = "incorrect"
			res, e := client.Get("https://api.music.apple.com/v1/me/storefront")
			if e != nil {
				t.Fatal(e)
			}
			res.Body.Close()
			if res.StatusCode != 403 {
				t.Fatal("bad session accepted")
			}
			link.transport.CloseIdleConnections()
			return
		}
	}
}
func TestAccountPersistence(t *testing.T) {
	// Stand-in for the guest's writable disk. Never opens a user's session.
	root := t.TempDir()
	service := NewService(root)
	if err := os.MkdirAll(service.base, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "sample")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate(diskSize); err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString("synthetic MusicDL guest"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	b, err := sealImage(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(service.seal(), b, 0600); err != nil {
		t.Fatal(err)
	}
	next := NewService(root)
	if !next.HasSession() {
		t.Fatal("missing saved account")
	}
	dst := filepath.Join(root, "restored")
	if err = copyImage(next.seal(), dst, true); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	head := make([]byte, len("synthetic MusicDL guest"))
	if _, err = file.Read(head); err != nil || string(head) != "synthetic MusicDL guest" {
		t.Fatal("roundtrip")
	}
	if err = next.Forget(); err != nil || NewService(root).HasSession() {
		t.Fatal("logout did not clear saved session", err)
	}
}
