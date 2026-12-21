package desktop

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/YushangLu/AM-Hub/internal/catalog"
	"github.com/YushangLu/AM-Hub/internal/engine"
)

type accountState struct {
	starting, checking, play bool
	serial, playSeq          uint64
	issue                    string
	cancel                   context.CancelFunc
	verifyCancel             context.CancelFunc
	verifySeq                uint64
}

func (s screen) privatePage() bool {
	return strings.HasPrefix(s.Key, "cloud:") || s.Key == "search" && (strings.Contains(s.Query, "/library/") || s.Data.PlaylistArt != nil)
}
func (u *UI) restoreAccount() {
	if u.canRestore() {
		u.start(false, false)
	} else {
		u.probe()
	}
}
func (u *UI) resumeAccount() {
	if u.minimized || u.serviceBusy || u.connection.checking {
		return
	}
	if u.client.Signed() && !u.svc.Running() {
		u.client.Logout()
		u.portState = ""
		u.sleeping = true
	}
	if u.sleeping && u.canRestore() {
		u.sleeping = false
		u.start(false, false)
	}
}
func (u *UI) canRestore() bool {
	return u.db.AccountEnabled && u.sessionSaved && u.serviceInstalled && !u.serviceBusy && !u.svc.Running() && u.portState == ""
}

func (u *UI) accountCaption() string {
	switch {
	case u.connection.starting && u.client.Signed():
		return "资料库已连接，正在准备播放和下载…"
	case u.connection.starting && u.connection.checking:
		return "正在验证云端资料库…"
	case u.serviceBusy:
		return first(u.svcStatus, "正在连接…")
	case u.connection.checking:
		return "正在验证云端资料库…"
	case u.client.Signed() && u.portState != "":
		return "资料库、播放和下载已连接"
	case u.client.Signed():
		return "云端资料库已连接"
	case u.portState != "":
		return "播放和下载已连接"
	case u.sessionSaved:
		return "已保存登录，可直接连接"
	case !u.serviceInstalled:
		return "未连接本机服务"
	default:
		return "一次登录，连接资料库、播放和下载"
	}
}

func (u *UI) accountActions() (string, []action) {
	var a []action
	add := func(icon, title, detail string, fn func()) { a = append(a, action{icon, title, detail, fn}) }
	c := &u.connection
	busy := u.serviceBusy || c.checking
	owned := u.svc.Running()
	connected := u.portState != ""
	manage := func() { u.pop("account") }
	if u.drawer == "playhelp" {
		if connected {
			add("reload", "重试播放", "", func() { u.playAt(u.db.Current, false) })
		} else if u.serviceInstalled && !busy && !owned {
			title := "登录后播放"
			if u.sessionSaved {
				title = "连接并播放"
			}
			add("play", title, "", func() { u.signIn(true) })
		}
		if !u.officialOnly() {
			add("profile", "Apple Music 账户", "", manage)
		}
		t := u.menuTrack
		if t.URL != "" {
			add("open", "在 Apple Music 中播放", "", func() { u.fail(openExternal(t.URL)) })
			add("music", "试听片段", "", func() { u.playAt(u.db.Current, true) })
		}
		return "整曲播放", a
	}
	if u.drawer == "service" {
		p := u.db.Preferences.Port
		add("online", "本机端口 "+strconv.Itoa(p), first(u.portState, "未连接"), nil)
		if !busy && owned {
			add("stop", "停止服务", "保留登录", func() {
				u.confirm("停止服务", "会中断在线播放和正在执行的下载。", func() { u.disconnect(false, nil) })
			})
		}
		if !busy && !owned {
			add("set", "设置服务端口", strconv.Itoa(p), func() {
				u.ask("端口", "1024 至 65535", strconv.Itoa(p), func(s string) {
					n, e := strconv.Atoi(s)
					if e != nil || n < 1024 || n > 65535 {
						u.notify("端口超出范围")
						return
					}
					u.db.Preferences.Port = n
					u.portState = ""
					u.change()
					u.pop("service")
				})
			})
		}
		add("reload", "刷新状态", "", func() { u.pop("service") })
		add("profile", "Apple Music 账户", "", manage)
		return "连接设置", a
	}
	if c.issue != "" && !busy {
		add("info", c.issue, "", nil)
	}
	if c.starting {
		if u.client.Signed() {
			add("cloud", "我的资料库", "", func() { u.navigate("cloud:added", "") })
		}
		add("stop", "取消连接", "", func() { u.disconnect(false, nil) })
	} else if !busy {
		if u.client.Signed() {
			add("cloud", "我的资料库", "", func() { u.navigate("cloud:added", "") })
		} else if owned {
			add("reload", "重试连接资料库", "", u.checkLibrary)
		} else if u.serviceInstalled && !connected {
			label := "登录 Apple Music"
			if u.sessionSaved {
				label = "连接 Apple Music"
			}
			add("profile", label, "", func() { u.signIn(false) })
		} else {
			add("open", "在浏览器打开 Apple Music", "", func() { u.fail(openExternal("https://music.apple.com/library")) })
			add("info", "连接云端资料库需要本机登录服务。", "", nil)
		}
		if u.serviceInstalled && u.sessionSaved && (owned || !connected) {
			add("profile", "重新登录", "", func() { u.confirmGuest(true, false) })
		}
		if u.sessionSaved || u.client.Signed() {
			add("close", "退出登录", "", func() {
				u.confirm("退出 Apple Music", "断开资料库、播放与下载，移除本机保存的登录。已下载的歌曲会保留。", func() { u.disconnect(true, nil) })
			})
		}
	}
	add("set", "连接设置", u.portState, func() { u.pop("service") })
	return "Apple Music", a
}

func (u *UI) signIn(play bool) {
	if u.sessionSaved && u.db.AccountEnabled {
		u.start(false, play)
		u.pop("account")
		return
	}
	u.confirmGuest(!u.sessionSaved, play)
}
func (u *UI) confirmGuest(login, play bool) {
	if login {
		open := func() { u.openLogin(play) }
		if u.svc.Running() {
			u.confirm("重新登录", "当前播放和下载会断开，成功登录后替换本机保存的账号。", func() { u.disconnect(false, open) })
		} else {
			open()
		}
		return
	}
	detail := "允许使用已保存的播放登录连接资料库、播放和下载，并在下次打开时自动连接。"
	if play {
		detail += "连接后播放当前歌曲。"
	}
	u.confirm("连接 Apple Music", detail, func() {
		begin := func() { u.start(login, play); u.pop("account") }
		if u.svc.Running() {
			u.disconnect(false, begin)
		} else {
			begin()
		}
	})
}

func (u *UI) start(login, play bool) {
	if u.serviceBusy || u.connection.checking {
		return
	}
	c := &u.connection
	c.serial++
	serial := c.serial
	c.starting = true
	u.sleeping = false
	c.issue = ""
	u.probeSerial++
	u.serviceBusy = true
	u.svcStatus = "正在启动本机服务…"
	if login {
		u.svcStatus = "正在准备登录…"
	}
	if play {
		c.play = true
		c.playSeq = u.playSeq
		u.buffering = true
	}
	port := u.db.Preferences.Port
	ctx, cancel := context.WithCancel(u.ctx)
	c.cancel = cancel
	var prompt engine.LoginPrompt
	form := u.login
	if login && form != nil {
		prompt = u.loginPrompt(form)
	}
	u.workers.Add(1)
	go func() {
		defer u.workers.Done()
		defer cancel()
		start := func() error {
			return u.svc.Start(ctx, port, prompt, func(message string) {
				u.post(func() {
					if serial == c.serial && c.starting {
						u.svcStatus = message
					}
				})
			}, func() {
				u.post(func() {
					if serial == c.serial && c.starting && !login && u.svc.Library() != nil {
						u.svcStatus = "正在准备播放和下载…"
						u.checkLibrary()
					}
				})
			})
		}
		err := start()
		if err != nil && !login && ctx.Err() == nil && !strings.Contains(err.Error(), "登录") && !strings.Contains(err.Error(), "未安装") {
			// A fast relaunch can race the previous service releasing its port.
			u.post(func() {
				if c.serial == serial && c.starting {
					u.resetBridge()
					u.svcStatus = "本机服务未就绪，正在重试…"
				}
			})
			select {
			case <-ctx.Done():
				return
			case <-time.After(950 * time.Millisecond):
			}
			err = start()
		}
		region := ""
		if err == nil {
			region = u.svc.Region()
		}
		u.post(func() {
			if serial != c.serial {
				return
			}
			c.starting = false
			c.cancel = nil
			u.serviceBusy = false
			u.svcStatus = ""
			u.lastUse = time.Now()
			pending := c.play && c.playSeq == u.playSeq
			c.play = false
			if pending {
				u.buffering = false
			}
			if login && form != nil && form == u.login {
				form.clear()
				if err == nil {
					u.login = nil
					u.closePop()
				} else {
					form.issue = err.Error()
					if errors.Is(err, context.DeadlineExceeded) {
						form.issue = "登录超时，请重试"
					}
					u.focus = "login-user"
				}
			}
			if err != nil {
				if !login {
					u.resetBridge()
				}
				if !errors.Is(err, context.Canceled) {
					c.issue = err.Error()
				}
				if !login {
					u.fail(err)
				}
				u.finishCloud(err)
				u.pauseWaitingJobs()
				return
			}
			u.probeSerial++
			u.sessionSaved = true
			u.db.AccountEnabled = true
			u.change()
			u.portState = region
			if region == "" {
				u.probe()
			}
			if !u.client.Signed() && !c.checking && c.issue == "" {
				u.checkLibrary()
			} else if u.client.Signed() && !c.checking {
				u.notify("Apple Music 已连接")
			}
			if pending && u.db.Current >= 0 {
				if u.drawer == "account" || u.drawer == "playhelp" {
					u.closePop()
				}
				pos, paused := u.pendingSeek, u.pendingPaused
				u.playAt(u.db.Current, false)
				u.pendingSeek, u.pendingPaused = pos, paused
			}
			u.schedule()
		})
	}()
}

func (u *UI) finishCloud(err error) {
	if !u.screen.privatePage() {
		return
	}
	if err != nil {
		if u.screen.Loading || u.screen.Error != "" {
			u.screen.Loading = false
			u.screen.Error = err.Error()
		}
		return
	}
	u.load("")
}

func (u *UI) resetBridge() {
	c := &u.connection
	c.verifySeq++
	if c.verifyCancel != nil {
		c.verifyCancel()
		c.verifyCancel = nil
	}
	c.checking = false
	if u.client.Signed() {
		u.client.Logout()
	}
}

func (u *UI) checkLibrary() {
	c := &u.connection
	if c.checking || (u.serviceBusy && !c.starting) {
		return
	}
	serial := c.serial
	c.verifySeq++
	verifySeq := c.verifySeq
	c.checking = true
	c.issue = ""
	ctx, cancel := context.WithTimeout(u.ctx, 48*time.Second)
	c.verifyCancel = cancel
	link := u.svc.Library()
	u.workers.Add(1)
	go func() {
		defer u.workers.Done()
		defer cancel()
		err := connectLibrary(ctx, func() error { return u.client.ConnectService(ctx, link) }, []time.Duration{750 * time.Millisecond, 2 * time.Second, 4 * time.Second})
		u.post(func() {
			if c.serial != serial || c.verifySeq != verifySeq {
				return
			}
			c.checking = false
			c.verifyCancel = nil
			if err != nil {
				c.issue = "资料库连接失败，" + err.Error()
				u.notify("资料库暂不可用，可在账户中重试")
			} else {
				if !c.starting {
					u.notify("Apple Music 已连接")
				}
			}
			u.finishCloud(err)
		})
	}()
}

func connectLibrary(ctx context.Context, connect func() error, delays []time.Duration) error {
	for i := 0; ; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := connect()
		if err == nil || i >= len(delays) || errors.Is(err, catalog.ErrRateLimited) || errors.Is(err, catalog.ErrSignIn) || errors.Is(err, context.Canceled) {
			return err
		}
		// The guest can expose /status slightly before its library is ready.
		if errors.Is(err, catalog.ErrUnauthorized) && i >= 1 {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delays[i]):
		}
	}
}

func (u *UI) pauseWaitingJobs() {
	for i := range u.db.Jobs {
		if u.db.Jobs[i].Status == "排队中" {
			u.db.Jobs[i].Status = "已暂停"
			u.change()
		}
	}
}
func (u *UI) disconnect(forget bool, next func()) {
	u.cancelMix()
	c := &u.connection
	if c.cancel != nil {
		c.cancel()
	}
	if c.verifyCancel != nil {
		c.verifyCancel()
	}
	if c.play && c.playSeq == u.playSeq {
		u.buffering = false
	}
	*c = accountState{serial: c.serial + 1}
	u.probeSerial++
	u.serviceBusy = true
	u.svcStatus = "正在断开连接…"
	u.portState = ""
	if u.streaming {
		u.stop()
	}
	u.pauseWaitingJobs()
	if u.client.Signed() || forget {
		u.client.Logout()
	}
	if forget {
		u.sleeping = false
		u.db.AccountEnabled = false
		u.change()
		u.navigate("discover", "")
		u.history = nil
		u.future = nil
		u.listChoices = nil
		u.playlistImages.reset(0)
	} else {
		u.finishCloud(errors.New("已断开 Apple Music"))
	}
	u.workers.Add(1)
	go func() {
		defer u.workers.Done()
		u.svc.Stop()
		var err error
		if forget {
			err = u.svc.Forget()
		}
		saved := u.svc.HasSession()
		u.post(func() {
			u.probeSerial++
			u.sessionSaved = saved
			u.svcStatus = ""
			u.serviceBusy = false
			if err != nil {
				c.issue = "退出登录失败"
				u.fail(err)
				return
			}
			if forget {
				u.notify("已退出登录")
			}
			if next != nil {
				next()
			} else if u.sleeping {
				u.resumeAccount()
			}
		})
	}()
}
