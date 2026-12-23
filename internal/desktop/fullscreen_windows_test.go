package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/system"
	"gioui.org/op"
	"golang.org/x/sys/windows"
)

// Opt-in: drives this test's own HWND, with a muted local stream and a
// disposable profile. Exercise both sides of the real Windows event pump.
func TestNativeFullscreen(t *testing.T) {
	if os.Getenv("AMHUB_CHECK_FULLSCREEN") != "1" {
		t.Skip("optional Windows monitor and playback test")
	}
	w := new(app.Window)
	var renderer windowRenderer
	renderer.configure(w)
	defer renderer.close()
	w.Option(app.Title("AM Hub · Fullscreen test"), app.Size(900, 600), app.MinSize(820, 560))
	u := newUI(t.TempDir(), w.Invalidate)
	defer u.shutdown()
	u.theatre.window = w
	u.screen = screen{Key: "local", Tab: "songs"}
	u.db.Volume = 0
	u.audio.SetVolume(0)
	listeningSample(u, 0)
	u.readOnly = true
	path := filepath.Join(u.dir, "silent.flac")
	if err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo", "-t", "235", path).Run(); err != nil {
		t.Fatal(err)
	}
	if err := u.audio.Play(path, 75, 235); err != nil {
		t.Fatal(err)
	}
	u.started = true
	n := &u.theatre.native
	post := user32.NewProc("PostMessageW")
	key := func(code uintptr) {
		post.Call(n.hwnd, 0x100, code, 1)
		post.Call(n.hwnd, 0x101, code, 0xc0000001)
	}
	type snapshot struct {
		style, ex     uintptr
		placement     windowPlacement
		frame, client windows.Rect
	}
	inspect := func() (s snapshot) {
		s.style, _, _ = getStyle.Call(n.hwnd, styleIndex)
		s.ex, _, _ = getStyle.Call(n.hwnd, exStyleIndex)
		s.placement.length = uint32(unsafe.Sizeof(s.placement))
		getPlacement.Call(n.hwnd, uintptr(unsafe.Pointer(&s.placement)))
		user32.NewProc("GetWindowRect").Call(n.hwnd, uintptr(unsafe.Pointer(&s.frame)))
		user32.NewProc("GetClientRect").Call(n.hwnd, uintptr(unsafe.Pointer(&s.client)))
		return
	}
	var before snapshot
	step := 0
	next := time.Now().Add(650 * time.Millisecond)
	var ops op.Ops
	guard := time.AfterFunc(22*time.Second, func() { w.Perform(system.ActionClose) })
	defer guard.Stop()
	u.runEvents(w.Event, func(ev event.Event) {
		switch e := ev.(type) {
		case app.ViewEvent:
			n.view(e)
		case app.ConfigEvent:
			if !u.theatre.active {
				u.theatre.previous = e.Config.Mode
			}
		case app.FrameEvent:
			g := app.NewContext(&ops, e)
			u.draw(g)
			if err := renderer.frame(u, e, &ops); err != nil {
				t.Error(err)
				w.Perform(system.ActionClose)
				return
			}
			u.commit()
			if time.Now().Before(next) || n.hwnd == 0 {
				return
			}
			next = time.Now().Add(550 * time.Millisecond)
			snap := inspect()
			switch step {
			case 0, 3:
				before = snap
				if (step == 3) != (before.placement.show == 3) {
					t.Errorf("unexpected starting state %+v", before)
				}
				key(0x7a) // F11
			case 1, 4:
				screen, ok := n.monitor()
				t.Logf("fullscreen rect=%+v client=%+v monitor=%+v style=%x extended=%x", snap.frame, snap.client, screen, snap.style, snap.ex)
				if !ok || !u.theatre.active || !u.theatre.nativeFull || screen != snap.frame || snap.client.Right != screen.Right-screen.Left || snap.client.Bottom != screen.Bottom-screen.Top || snap.style&windowFrame != 0 || snap.ex&extendedFrame != 0 || snap.placement.show == 3 {
					t.Errorf("not borderless fullscreen %+v", snap)
				}
				if !u.progress.Playing {
					t.Errorf("playback interrupted: %+v", u.progress)
				}
				if step == 1 {
					next = time.Now().Add(3600 * time.Millisecond)
					step = 6
					return
				}
				key(0x1b)
			case 6:
				t.Logf("after idle opacity=%.3f playback=%.2f", u.theatre.chrome.x, u.progress.Position)
				if u.theatre.chrome.x != 0 {
					t.Error("expected hidden controls after idle")
				}
				key(0x41) // A wakes the player without changing playback.
				step = 7
				return
			case 7:
				if u.theatre.chrome.x < .95 {
					t.Error("keyboard did not wake controls")
				}
				key(0x1b)
				step = 2
				return
			case 2, 5:
				t.Logf("restore before=%+v after=%+v", before, snap)
				if u.theatre.active || before.style != snap.style || before.ex != snap.ex || before.frame != snap.frame || before.placement.normal != snap.placement.normal || before.placement.show != snap.placement.show {
					t.Error("window not restored")
				}
				if step == 2 {
					w.Option(app.Maximized.Option())
				} else {
					step = 8
					w.Perform(system.ActionClose)
					return
				}
			}
			step++
		case app.DestroyEvent:
			if e.Err != nil {
				t.Error(e.Err)
			}
		}
	})
	if step != 8 {
		t.Errorf("premature close, step=%d", step)
	}
}
