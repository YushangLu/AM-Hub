package desktop

import (
	"context"
	"math"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"
	"github.com/YushangLu/AM-Hub/internal/engine"
)

// This object lives only for the current dialog. Never reuse a secret
// editor (including its undo buffer) for a general-purpose text field.
type loginForm struct {
	account, password, code *widget.Editor
	pending                 [2][]byte
	reply                   chan []byte
	play, busy, verifying   bool
	issue                   string
}

func (f *loginForm) resetEditors() {
	f.account = &widget.Editor{SingleLine: true, Submit: true, InputHint: key.HintEmail}
	f.password = &widget.Editor{SingleLine: true, Submit: true, Mask: '•', InputHint: key.HintPassword}
	f.code = &widget.Editor{SingleLine: true, Submit: true, Mask: '•', InputHint: key.HintNumeric, Alignment: text.Middle, Filter: "0123456789", MaxLen: 6}
}
func (f *loginForm) clear() {
	for i, b := range f.pending {
		clear(b)
		f.pending[i] = nil
	}
	f.reply = nil
	f.busy = false
	f.verifying = false
	f.resetEditors()
}
func (u *UI) openLogin(play bool) {
	if u.serviceBusy || u.connection.checking {
		return
	}
	u.login = &loginForm{play: play}
	u.login.resetEditors()
	u.pop("signin")
	u.focus = "login-user"
}
func (u *UI) leaveLogin() {
	if f := u.login; f != nil {
		if f.busy && u.connection.cancel != nil {
			u.connection.cancel()
		}
		f.clear()
		u.login = nil
		u.focus = ""
	}
}

// Only the UI goroutine touches the form. A request has exactly one owner
// of the response buffer at any time, including when the user cancels.
func (u *UI) loginPrompt(f *loginForm) engine.LoginPrompt {
	return func(ctx context.Context, k engine.LoginField) ([]byte, error) {
		response := make(chan []byte, 1)
		u.post(func() {
			if f != u.login || ctx.Err() != nil || !f.busy {
				response <- nil
				return
			}
			if k == engine.Verification {
				f.verifying = true
				f.reply = response
				u.focus = "login-code"
				return
			}
			response <- f.pending[k]
			f.pending[k] = nil
		})
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case b := <-response:
			if b == nil {
				return nil, context.Canceled
			}
			return b, nil
		}
	}
}
func (u *UI) submitLogin() {
	f := u.login
	if f == nil {
		return
	}
	f.issue = ""
	if f.verifying && f.reply != nil {
		b := []byte(f.code.Text())
		if e := engine.CheckEntry(engine.Verification, b); e != nil {
			clear(b)
			f.issue = e.Error()
			u.focus = "login-code"
			return
		}
		f.resetEditors()
		f.verifying = false
		u.svcStatus = "正在验证…"
		f.reply <- b
		f.reply = nil
		u.focus = ""
		return
	}
	if f.busy || u.serviceBusy || u.connection.checking {
		return
	}
	if f.account.Len() == 0 || f.password.Len() == 0 {
		f.issue = "请填写 Apple 账户和密码"
		u.focus = "login-password"
		if f.account.Len() == 0 {
			u.focus = "login-user"
		}
		return
	}
	entries := [2][]byte{[]byte(strings.TrimSpace(f.account.Text())), []byte(f.password.Text())}
	for i, b := range entries {
		if e := engine.CheckEntry(engine.LoginField(i), b); e != nil {
			for _, v := range entries {
				clear(v)
			}
			f.issue = e.Error()
			u.focus = []string{"login-user", "login-password"}[i]
			return
		}
	}
	f.pending = entries
	f.resetEditors()
	f.busy = true
	u.focus = ""
	u.start(true, f.play)
}
func (u *UI) loginKeys(g layout.Context) {
	f := u.login
	for {
		ev, ok := g.Event(key.Filter{Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Name: "C", Required: key.ModShortcut, Focus: f.password}, key.Filter{Name: "X", Required: key.ModShortcut, Focus: f.password},
			key.Filter{Name: "C", Required: key.ModShortcut, Focus: f.code}, key.Filter{Name: "X", Required: key.ModShortcut, Focus: f.code})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || e.Name != key.NameTab {
			continue
		}
		switch {
		case f.verifying:
			u.focus = "login-code"
		case g.Focused(f.account):
			u.focus = "login-password"
		default:
			u.focus = "login-user"
		}
		u.wake()
	}
}

func (u *UI) drawLogin() {
	f := u.login
	w, h := min(418, u.W-32), 388
	if f.verifying {
		h = 312
	} else if f.busy {
		h = 254
	}
	box := R{(u.W - w) / 2, (u.H - h) / 2, w, h}
	enter := u.anim(u.popupTime, 165)
	defer u.zoomAt(box, .98+.02*enter)()
	u.floatingPanel(box, 22)
	x, y, cw := box.x+34, box.y, w-68
	u.mark(box.x+w/2-16, y+28)
	u.button("login-close", R{box.x + w - 50, y + 12, 38, 38}, "close", "取消登录", 18, sub, u.backPop)
	title := "Apple Music"
	if f.verifying {
		title = "双重认证"
	}
	u.text(R{x, y + 68, cw, 40}, title, 23, fg, true, 1)
	if f.verifying {
		u.text(R{x, y + 112, cw, 26}, "输入受信任设备上显示的六位验证码", 14, sub, false, 1)
		u.editor("login-code", R{x, y + 153, cw, 46}, f.code, "六位验证码", u.submitLogin)
	} else if f.busy {
		u.text(R{x, y + 111, cw, 28}, u.svcStatus, 14, sub, false, 1)
		u.box(R{x, y + 154, cw, 3}, 2, raised)
		pos := 0.
		if !u.db.ReduceMotion {
			pos = .5 - .5*math.Cos(float64(u.g.Now.UnixMilli()%1600)*2*math.Pi/1600)
			u.later(u.g.Now.Add(25 * time.Millisecond))
		}
		u.box(R{x + int(pos*float64(cw-cw/3)), y + 154, cw / 3, 3}, 2, accent)
		u.pill("login-cancel", R{x, y + h - 70, cw, 41}, "", "取消登录", false, u.backPop)
		return
	} else {
		u.text(R{x, y + 108, cw, 24}, "登录以同步资料库、播放和下载", 14, sub, false, 1)
		u.editor("login-user", R{x, y + 149, cw, 45}, f.account, "Apple 账户", func() { u.focus = "login-password"; u.wake() })
		u.editor("login-password", R{x, y + 204, cw, 45}, f.password, "密码", u.submitLogin)
	}
	label := "登录"
	if f.play {
		label = "登录并播放"
	}
	if f.verifying {
		label = "验证"
	}
	if f.issue != "" {
		iy := y + 250
		if f.verifying {
			iy = y + 204
		}
		u.text(R{x, iy, cw, 26}, f.issue, 12, red, false, 1)
	}
	if !f.verifying {
		u.label(R{x - 12, y + h - 55, cw + 24, 42}, "使用第三方服务 wrapper-lite，登录会话在本机加密保存。", 12, sub, false, 2, 1)
	}
	by := y + h - 78
	if !f.verifying {
		by = y + h - 106
	}
	u.pill("login-send", R{x, by, cw, 44}, "", label, true, u.submitLogin)
}
