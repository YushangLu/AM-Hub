package desktop

import (
	"context"
	"github.com/YushangLu/AM-Hub/internal/engine"
	"testing"
	"time"
)

func TestLoginFlow(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.serviceInstalled = true
	u.pop("account")
	u.openLogin(false)
	f := u.login
	if f == nil || f.password.Mask == 0 || f.code.Mask == 0 || f.verifying {
		t.Fatal("initial state")
	}
	u.submitLogin()
	if f.busy || f.issue == "" || u.svc.Running() {
		t.Fatal("empty form")
	}
	ctx, stop := context.WithCancel(u.ctx)
	defer stop()
	u.connection.cancel = stop
	f.busy = true
	prompt := u.loginPrompt(f)
	result := make(chan []byte, 1)
	go func() { b, _ := prompt(ctx, engine.Verification); result <- b }()
	select {
	case fn := <-u.pending:
		fn()
	case <-time.After(time.Second):
		t.Fatal("code request timeout")
	}
	if !f.verifying || u.focus != "login-code" {
		t.Fatal("missing code field")
	}
	f.code.SetText("123")
	u.submitLogin()
	if f.issue == "" || !f.verifying {
		t.Fatal("accepted incomplete code")
	}
	f.code.SetText("013 579")
	u.submitLogin()
	select {
	case b := <-result:
		if string(b) != "013579" || f.code.Len() != 0 || f.verifying {
			t.Fatal("verification")
		}
		clear(b)
	case <-time.After(time.Second):
		t.Fatal("code reply")
	}
	f.pending[1] = []byte("dummy")
	target := f.pending[1]
	u.backPop()
	if u.login != nil || ctx.Err() == nil || u.drawer != "account" || target[1] != 0 {
		t.Fatal("cancel cleanup")
	}
}
