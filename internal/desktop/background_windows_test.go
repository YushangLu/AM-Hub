package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/system"
	"gioui.org/op"
	"golang.org/x/sys/windows"
)

// Use the real Windows event pump, but only generated silence and an
// isolated profile. IsIconic verifies the OS state independently of Gio.
func TestMinimizedAutoMix(t *testing.T) {
	if os.Getenv("AMHUB_TEST_MINIMIZED") != "1" {
		t.Skip("optional minimized window and muted device test")
	}
	w := new(app.Window)
	w.Option(app.Title("AM Hub background test"), app.Size(820, 560), app.Minimized.Option())
	u := newUI(t.TempDir(), w.Invalidate)
	defer u.shutdown()
	u.db.OfflineLyrics, u.db.AutoMix, u.db.ReduceMotion = true, true, true
	u.db.Volume = 0
	u.audio.SetVolume(0)
	path := filepath.Join(u.dir, "silence.wav")
	if err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo", "-t", "14", path).Run(); err != nil {
		t.Fatal(err)
	}
	first := u.audio
	u.screen = screen{Key: "local", Tab: "songs"}
	u.play([]T{
		{ID: "local-1", Title: "one", Path: path, Cover: "embedded:1", Seconds: 14},
		{ID: "local-2", Title: "two", Path: path, Cover: "embedded:2", Seconds: 14},
		{ID: "local-3", Title: "three", Path: path, Cover: "embedded:3", Seconds: 14},
	}, 0)
	u.pendingSeek = 7
	var ops op.Ops
	var hwnd uintptr
	var started time.Time
	var frames uint64
	type observations struct{ minimized, total int }
	samples := make(chan observations, 1)
	isIconic := windows.NewLazySystemDLL("user32.dll").NewProc("IsIconic")
	u.runEvents(w.Event, func(ev event.Event) {
		switch e := ev.(type) {
		case app.Win32ViewEvent:
			if e.HWND != 0 && hwnd == 0 {
				hwnd = e.HWND
				started = time.Now()
				// The process startup show mode can override the first
				// ShowWindow. Minimize again after Gio finishes creating it.
				time.AfterFunc(400*time.Millisecond, func() { w.Perform(system.ActionMinimize) })
				// Windows may issue incidental repaints or none at all. Check
				// the native window throughout playback, independently of Event.
				go func(window uintptr) {
					var seen observations
					ticker := time.NewTicker(time.Second)
					defer ticker.Stop()
					for seen.total < 30 {
						<-ticker.C
						seen.total++
						if v, _, _ := isIconic.Call(window); v != 0 {
							seen.minimized++
						}
					}
					samples <- seen
					w.Perform(system.ActionClose)
				}(hwnd)
			}
		case app.FrameEvent:
			u.draw(app.NewContext(&ops, e))
			e.Frame(&ops)
			u.commit()
		case app.DestroyEvent:
			if e.Err != nil {
				t.Error(e.Err)
			}
		}
		if hwnd != 0 && time.Since(started) > time.Second && time.Since(started) < 29*time.Second {
			if _, ok := ev.(app.FrameEvent); ok {
				frames++
			}
		}
	})
	select {
	case seen := <-samples:
		t.Logf("minimized=%d/%d, frames after startup=%d, index=%d, recent=%d, handoff=%t", seen.minimized, seen.total, frames, u.db.Current, len(u.db.Recent), u.audio != first)
		if seen.minimized != seen.total {
			t.Error("window did not stay minimized")
		}
	default:
		t.Error("window closed early")
	}
	if u.db.Current != 2 || len(u.db.Recent) != 3 || u.audio == first || u.toast != "" {
		t.Fatalf("background handoff failed: %+v %q", u.progress, u.toast)
	}
}
