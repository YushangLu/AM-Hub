package desktop

import (
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"image"
	"testing"
	"time"
)

func TestSignInEvents(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.screen = screen{Key: "local", Tab: "songs"}
	u.db.ReduceMotion = true
	u.serviceInstalled = true
	u.drawer = "account"
	var ops op.Ops
	var router input.Router
	frame := func() {
		ops.Reset()
		u.draw(layout.Context{Constraints: layout.Exact(image.Pt(1320, 840)), Now: time.Now(), Source: router.Source(), Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}})
		router.Frame(&ops)
		u.commit()
	}
	tap := func(id string) {
		t.Helper()
		x, y := centerHit(t, u, id)
		p := f32.Pt(x, y)
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p}, pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		frame()
		frame()
	}
	frame()
	tap("account-item0")
	frame()
	if u.drawer != "signin" || u.login == nil {
		t.Fatalf("login action dismissed: %q", u.drawer)
	}
	f := u.login
	send := func(txt string) {
		router.Queue(key.EditEvent{Text: txt})
		frame()
		frame()
	}
	send("user@example.invalid")
	if f.account.Len() == 0 {
		t.Fatal("email focus")
	}
	router.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	frame()
	frame()
	frame()
	send("local-sample")
	if f.password.Len() == 0 {
		t.Fatal("password focus")
	}
	// Inject a simulated verification challenge. No credentials are submitted.
	f.resetEditors()
	f.busy = true
	f.verifying = true
	f.reply = make(chan []byte, 1)
	reply := f.reply
	u.focus = "login-code"
	frame()
	frame()
	send("0 41-669")
	if f.code.Len() != 6 {
		t.Fatal("code input")
	}
	tap("login-send")
	select {
	case b := <-reply:
		if string(b) != "041669" {
			t.Fatal("code corrupted")
		}
		clear(b)
	default:
		t.Fatal("submit did not answer challenge")
	}
	tap("login-cancel")
	if u.login != nil || u.drawer != "account" {
		t.Fatal("cancel failed")
	}
}
