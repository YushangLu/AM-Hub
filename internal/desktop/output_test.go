package desktop

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/YushangLu/AM-Hub/internal/locale"
	"github.com/YushangLu/AM-Hub/internal/player"
)

func TestOutputPreferences(t *testing.T) {
	dir := t.TempDir()
	u := newUI(dir, func() {})
	defer u.shutdown()
	u.readOnly = true
	u.db.ReduceMotion = true
	u.pop("sound")
	u.pop("outputs")
	first := player.OutputDevice{ID: "speaker-a", Name: "USB Audio"}
	second := player.OutputDevice{ID: "speaker-b", Name: first.Name}
	u.outputs = outputMenu{devices: []player.OutputDevice{first, second}, defaultID: first.ID}
	rows := u.outputActions()
	if len(rows) != 3 || rows[0].icon != "checked" || rows[0].detail != first.Name {
		t.Fatal("follow-system default")
	}
	rows[2].fn()
	if u.drawer != "sound" || u.db.OutputDevice != second || u.started {
		t.Fatal("selection changed playback")
	}
	if err := writeRecord(dir, u.db); err != nil {
		t.Fatal(err)
	}
	db, err := readRecord(dir)
	if err != nil || db.OutputDevice != second {
		t.Fatal("device preference lost", err)
	}
	u.pop("outputs")
	rows = u.outputActions()
	if rows[1].icon == "checked" || rows[2].icon != "checked" {
		t.Fatal("identified device by its name")
	}
	rows[0].fn()
	if u.db.OutputDevice.ID != "" || u.drawer != "sound" {
		t.Fatal("system option did not clear preference")
	}
}

func TestOutputMenuGesture(t *testing.T) {
	if !player.DeviceSelectionAvailable {
		t.Skip("Windows endpoint picker")
	}
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	defer locale.Set("auto")
	u.readOnly = true
	u.db.ReduceMotion = true
	u.screen = screen{Key: "favs"}
	for _, lang := range []string{"zh", "en"} {
		locale.Set(lang)
		for _, scale := range []float32{1, 1.5} {
			var rt input.Router
			var ops op.Ops
			frame := func() {
				ops.Reset()
				u.draw(layout.Context{Ops: &ops, Source: rt.Source(), Now: time.Now(), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Constraints: layout.Exact(image.Pt(int(820*scale), int(560*scale)))})
				rt.Frame(&ops)
				u.commit()
			}
			tap := func(id string) {
				t.Helper()
				x, y := centerHit(t, u, id)
				pt := f32.Pt(x, y)
				rt.Queue(pointer.Event{Kind: pointer.Move, Position: pt}, pointer.Event{Kind: pointer.Press, Position: pt, Buttons: pointer.ButtonPrimary}, pointer.Event{Kind: pointer.Release, Position: pt})
				frame()
				frame()
			}
			openPicker := func() {
				t.Helper()
				tap("output-device")
				if u.drawer != "outputs" {
					t.Fatal("missing output drawer")
				}
				timeout := time.After(5 * time.Second)
				for u.outputs.loading {
					select {
					case fn := <-u.pending:
						fn()
					case <-timeout:
						t.Fatal("device list blocked")
					}
				}
				frame()
			}
			u.pop("sound")
			frame()
			openPicker()
			centerHit(t, u, "output-refresh")
			if lang == "en" && tr("输出设备") != "Output device" {
				t.Fatal("untranslated output picker")
			}
			d := player.OutputDevice{ID: "usb", Name: "USB Audio • 双声道高解析度音频输出 (External audio device with a long display name)"}
			u.outputs = outputMenu{devices: []player.OutputDevice{d}, defaultID: d.ID}
			frame()
			tap("outputs-item1")
			if u.drawer != "sound" || u.db.OutputDevice != d {
				t.Fatal("device tap failed", lang, scale)
			}
			openPicker()
			tap("outputs-item0")
			if u.drawer != "sound" || u.db.OutputDevice.ID != "" {
				t.Fatal("follow-system tap failed", lang, scale)
			}
			u.closePop()
		}
	}
}
