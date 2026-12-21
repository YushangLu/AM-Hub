package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise the real serial channel without ever sending a password or
// invoking the authentication binary. The disk is a new blank copy.
func TestLoginTransport(t *testing.T) {
	base := os.Getenv("MUSICDL_TEST_GUEST_TOOLS")
	if base == "" {
		t.Skip("optional blank guest")
	}
	Configure(base)
	defer Configure("")
	d := t.TempDir()
	if err := copyImage(filepath.Join(guest(), "data.img"), filepath.Join(d, "disk.img"), false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := guestCmd(ctx, d, 0, true, 0)
	args := strings.Join(cmd.Args, " ")
	if !strings.Contains(args, "-display none -serial stdio") || strings.Contains(args, "sdl") || cmd.SysProcAttr.CreationFlags&0x08000000 == 0 {
		t.Fatal("interactive console")
	}
	fields := 0
	err := guestLogin(ctx, d, 0, func(ctx context.Context, f LoginField) ([]byte, error) {
		fields++
		if f == Account {
			return []byte("test@example.invalid"), nil
		}
		return nil, context.Canceled
	}, func(string) {})
	if !errors.Is(err, context.Canceled) || fields != 2 || ctx.Err() != nil {
		t.Fatal("unexpected prompt count", fields, err)
	}
	t.Log("no window; received account and password prompts; cancelled before authentication")
}
