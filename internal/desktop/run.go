// Package desktop implements the AM Hub desktop player and its Gio event loop.
package desktop

import (
	"context"
	"fmt"
	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/YushangLu/AM-Hub/internal/catalog"
	"github.com/YushangLu/AM-Hub/internal/engine"
	"github.com/YushangLu/AM-Hub/internal/locale"
	"github.com/YushangLu/AM-Hub/internal/player"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func openExternal(target string) error {
	if target == "" {
		return fmt.Errorf("没有目标地址")
	}
	if !filepath.IsAbs(target) && !strings.HasPrefix(target, "https://music.apple.com/") {
		return fmt.Errorf("地址无效")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", target)
	case "darwin":
		cmd = exec.Command("open", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	if e := cmd.Start(); e != nil {
		return e
	}
	go cmd.Wait()
	return nil
}
func newUI(dir string, wake func()) *UI {
	ctx, cancel := context.WithCancel(context.Background())
	engine.Configure(first(os.Getenv("AMHUB_TOOLS"), os.Getenv("MUSICDL_TOOLS")))
	data, e := readRecord(dir)
	locale.Set(data.Language)
	u := &UI{Core: Core{dir: dir, ctx: ctx, quit: cancel, pending: make(chan func(), 500), wake: wake, db: data, client: catalog.New(), audio: player.New(), svc: engine.NewService(dir), selected: map[string]bool{}}, th: theme(), icons: map[iconKey]*widget.Icon{}, hits: map[string]*hit{}, playerTab: "lyrics", lyricOffset: -1}
	if e != nil {
		u.readOnly = true
		u.notify("读取配置失败，已进入只读模式")
	}
	u.serviceInstalled, u.sessionSaved = u.svc.Installed(), u.svc.HasSession()
	u.audio.SetVolume(data.Volume)
	u.audio.SetExclusive(data.Exclusive)
	u.audio.SetOutputDevice(data.OutputDevice)
	u.reindex()
	u.search.SingleLine = true
	u.search.Submit = true
	u.input.SingleLine = true
	u.input.Submit = true
	u.filter.SingleLine = true
	u.filter.Submit = true
	u.imgs = pictures(u)
	u.preparePrints()
	u.lastUse = time.Now()
	return u
}
func (u *UI) shutdown() {
	u.leaveLogin()
	u.quit()
	u.dropSleeve()
	u.stop()
	u.svc.Stop()
	u.audio.Close()
	for i := range u.db.Jobs {
		t := &u.db.Jobs[i]
		if t.cancel != nil {
			t.cancel()
		}
	}
	u.workers.Wait()
	u.save()
}

// Run starts the player or runs the requested self-check.
func Run() {
	if len(os.Args) == 2 && os.Args[1] == "--check-media" {
		if err := player.CheckMedia(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	checkWindow := len(os.Args) == 2 && os.Args[1] == "--check-window"
	go func() {
		w := new(app.Window)
		var renderer windowRenderer
		renderer.configure(w)
		w.Option(app.Title("AM Hub"), app.Size(unit.Dp(1320), unit.Dp(848)), app.MinSize(unit.Dp(820), unit.Dp(560)))
		dir := dataPath()
		if checkWindow {
			var err error
			dir, err = os.MkdirTemp("", "am-hub-window-")
			if err != nil {
				panic(err)
			}
		}
		u := newUI(dir, w.Invalidate)
		u.theatre.window = w
		if checkWindow {
			u.readOnly = true
			u.navigate("local", "")
		} else {
			u.restoreAccount()
			u.navigate("discover", "")
		}
		rendered := false
		var ops op.Ops
		u.runEvents(w.Event, func(ev event.Event) {
			switch e := ev.(type) {
			case app.ViewEvent:
				u.theatre.native.view(e)
			case app.DestroyEvent:
				renderer.close()
				u.shutdown()
				if checkWindow {
					os.RemoveAll(dir)
					if !rendered {
						os.Exit(1)
					}
				}
				if e.Err != nil {
					fmt.Fprintln(os.Stderr, e.Err)
					os.Exit(1)
				}
				os.Exit(0)
			case app.ConfigEvent:
				if !u.theatre.active && e.Config.Mode != app.Fullscreen && e.Config.Mode != app.Minimized {
					u.theatre.previous = e.Config.Mode
				}
				minimized := e.Config.Mode == app.Minimized
				if u.minimized && !minimized {
					u.lastUse = time.Now()
					u.minimized = false
					u.resumeAccount()
				}
				u.minimized = minimized
			case app.FrameEvent:
				g := app.NewContext(&ops, e)
				u.draw(g)
				if err := renderer.frame(u, e, g.Ops); err != nil {
					fmt.Fprintln(os.Stderr, err)
					w.Perform(system.ActionClose)
					return
				}
				if checkWindow && !rendered {
					rendered = true
					fmt.Println("AM Hub first frame rendered")
					w.Perform(system.ActionClose)
				}
				u.commit()
			}
		})
	}()
	app.Main()
}

// Window.Event blocks when the native window stops drawing. Only the event
// read runs on another goroutine. Wait for acknowledgement before reading
// again: Gio treats the next Event call as completion of the previous frame.
func (u *UI) runEvents(next func() event.Event, handle func(event.Event)) {
	events := make(chan event.Event)
	handled := make(chan struct{})
	go func() {
		for {
			e := next()
			events <- e
			if _, done := e.(app.DestroyEvent); done {
				return
			}
			<-handled
		}
	}()

	// A frame already services playback. Arm the fallback only while there
	// is work, and never depend on a platform-specific minimized flag.
	const interval = 120 * time.Millisecond
	timer := time.NewTimer(interval)
	defer timer.Stop()
	var tick <-chan time.Time
	arm := func() {
		if u.buffering || u.started && !u.audio.State().Paused || u.dirty && !u.readOnly {
			timer.Reset(interval)
			tick = timer.C
		} else {
			timer.Stop()
			tick = nil
		}
	}
	arm()
	for {
		select {
		case now := <-tick:
			u.g = layout.Context{Now: now}
			u.updatePlayback()
			u.flushChanges()
			arm()
		case e := <-events:
			handle(e)
			if _, done := e.(app.DestroyEvent); done {
				return
			}
			handled <- struct{}{}
			if _, frame := e.(app.FrameEvent); frame {
				arm()
			}
		}
	}
}
func (u *UI) commit() {
	if u.intent != nil {
		f := u.intent
		u.intent = nil
		f()
		u.lastUse = time.Now()
		u.wake()
	}
}
func (u *UI) keys() {
	g := u.g
	if u.login != nil {
		u.loginKeys(g)
	}
	for {
		ev, ok := g.Event(key.Filter{Name: key.NameF11}, key.Filter{Name: key.NameEscape}, key.Filter{Name: "K", Required: key.ModCtrl}, key.Filter{Name: "K", Required: key.ModCommand}, key.Filter{Name: key.NameLeftArrow, Required: key.ModAlt}, key.Filter{Name: key.NameRightArrow, Required: key.ModAlt})
		if !ok {
			break
		}
		e := ev.(key.Event)
		if e.State != key.Press {
			continue
		}
		if u.theatre.active {
			u.theatre.lastInput = g.Now
		}
		switch e.Name {
		case key.NameF11:
			if u.drawer == "" {
				u.toggleTheatre()
			}
		case key.NameEscape:
			if u.drawer != "" {
				u.backPop()
			} else if u.theatre.active {
				u.leaveTheatre()
			} else if u.deck.queue {
				u.showQueue(false)
			} else if u.full {
				u.full = false
			} else if u.selecting {
				u.selectMode()
			} else {
				g.Execute(key.FocusCmd{})
			}
		case "K":
			if u.theatre.active {
				u.leaveTheatre()
			}
			u.closePop()
			u.showQueue(false)
			u.deck.slide = queueSlide{}
			u.deck.openProgress = 0
			u.deck.lift = spring{}
			u.full = false
			u.focus = "search"
			u.search.SetCaret(0, u.search.Len())
		case key.NameLeftArrow:
			if u.drawer == "" {
				u.navigate("back", "")
			}
		case key.NameRightArrow:
			if u.drawer == "" {
				u.navigate("forward", "")
			}
		}
		u.wake()
	}
	if u.drawer != "" || g.Focused(&u.search) || g.Focused(&u.input) || g.Focused(&u.filter) {
		return
	}
	for {
		e, ok := g.Event(key.Filter{Name: key.NameSpace}, key.Filter{Name: key.NameLeftArrow, Optional: key.ModShift}, key.Filter{Name: key.NameRightArrow, Optional: key.ModShift}, key.Filter{Name: "L", Required: key.ModCtrl}, key.Filter{Name: "Q", Required: key.ModCtrl}, key.Filter{Name: "S", Required: key.ModCtrl})
		if !ok {
			break
		}
		k := e.(key.Event)
		if k.State != key.Press {
			continue
		}
		if u.theatre.active {
			u.theatre.lastInput = g.Now
		}
		switch k.Name {
		case key.NameSpace:
			u.toggle()
		case key.NameLeftArrow:
			if k.Modifiers.Contain(key.ModShift) {
				u.jump(u.progress.Position - 5)
			} else {
				u.step(-1, false)
			}
		case key.NameRightArrow:
			if k.Modifiers.Contain(key.ModShift) {
				u.jump(min(u.progress.Duration, u.progress.Position+5))
			} else {
				u.step(1, false)
			}
		case "L":
			if u.theatre.active {
				u.theatreTab("lyrics")
			} else if u.full && u.playerTab == "lyrics" {
				u.full = false
			} else {
				u.expand("lyrics")
			}
		case "S":
			u.toggleShuffle()
		case "Q":
			if u.theatre.active {
				if u.playerTab == "queue" {
					u.theatreTab("lyrics")
				} else {
					u.theatreTab("queue")
				}
			} else if u.full {
				if u.playerTab == "queue" {
					u.expand("lyrics")
				} else {
					u.expand("queue")
				}
			} else {
				u.showQueue(!u.deck.queue)
			}
		}
		u.wake()
	}
	if u.theatre.active {
		// The unnamed filter only receives otherwise unbound keys.
		for {
			ev, ok := g.Event(key.Filter{Optional: ^key.Modifiers(0)})
			if !ok {
				break
			}
			if ev.(key.Event).State == key.Press {
				u.theatre.lastInput = g.Now
			}
		}
	}
}
func (u *UI) draw(g layout.Context) {
	u.g = g
	u.scale = g.Metric.PxPerDp
	if u.scale <= 0 {
		u.scale = 1
	}
	u.W = int(float32(g.Constraints.Max.X)/u.scale + .5)
	u.H = int(float32(g.Constraints.Max.Y)/u.scale + .5)
	u.tip = ""
	u.frame++
	u.overlay = false
	if u.frame%60 == 0 {
		for k, h := range u.hits {
			if u.frame-h.frame > 3 {
				delete(u.hits, k)
			}
		}
	}
	u.updatePlayback()
	active := u.progress.Playing || u.progress.Loading || u.buffering
	if active {
		delay := 120 * time.Millisecond
		if u.full && u.progress.Playing && !u.db.ReduceMotion {
			if u.theatre.active {
				delay = 33 * time.Millisecond
			} else if u.db.Vinyl {
				u.nextFrame()
			} else {
				delay = 45 * time.Millisecond
			}
		}
		if u.progress.Loading {
			delay = 40 * time.Millisecond
		}
		u.later(g.Now.Add(delay))
	}
	u.resumeAccount()
	if u.svc.Running() && !u.serviceBusy {
		for _, t := range u.db.Jobs {
			if t.Status == "进行中" {
				u.lastUse = g.Now
				break
			}
		}
		if u.minimized && !u.started && !u.buffering && g.Now.Sub(u.lastUse) > 5*time.Minute && !u.connection.checking && !u.screen.Loading && !u.streaming && !u.removing {
			u.sleeping = true
			u.disconnect(false, nil)
		} else {
			u.later(g.Now.Add(15 * time.Second))
		}
	}
	u.flushChanges()
	u.keys()
	u.syncSleeve()
	u.present(g)
}

// Decoder completions and queued callbacks must be consumed together, even
// when there is no frame to render. All queue mutations stay on this loop.
func (u *UI) updatePlayback() {
	for n := len(u.pending); n > 0; n-- {
		(<-u.pending)()
	}
	u.progress = u.audio.State()
	if u.started && u.progress.Mixing && (u.progress.Handoff || u.progress.Ended || u.progress.Error != "") {
		u.promoteMix()
	}
	u.planMix()
	// The background event pump has no drawing context. Don't keep sampling
	// a hidden window, or analyse a preloaded track until it joins the mix.
	if u.theatre.active || u.theatre.listening {
		on := u.theatre.active && !u.minimized && u.g.Ops != nil && !u.db.ReduceMotion
		u.audio.Visualize(on)
		u.theatre.listening = on
		if m := u.transition; m != nil {
			m.audio.Visualize(on && u.progress.Mixing)
			if on && u.progress.Mixing {
				u.progress.Levels = u.progress.Levels.Mix(m.audio.State().Levels, 1)
			}
		}
	}
	if u.started && u.remember && u.progress.Playing {
		u.remember = false
		u.db.Recent = front(u.db.Recent, u.now())
		u.db.Recent = u.db.Recent[:min(150, len(u.db.Recent))]
		u.change()
	}
	if u.started && u.progress.Error != "" {
		if u.streaming && u.remember && u.drawer == "" {
			u.playIssue = u.progress.Error
			u.menuTrack = u.now()
			u.pop("playhelp")
		}
		u.notify(u.progress.Error)
		u.stop()
	}
	if u.started && u.progress.Ended {
		u.step(1, true)
		u.progress = u.audio.State()
	}
	if u.progress.Playing || u.progress.Loading || u.buffering {
		u.lastUse = u.g.Now
	}
}
func (u *UI) present(g layout.Context) {
	defer u.trimPlaylistCovers()
	// Don't evict a visible card to load another card in the same frame.
	u.imgs.visibleFrom = u.imgs.index + 1
	u.box(R{0, 0, u.W + 1, u.H + 1}, 0, bg)
	if u.theatre.active {
		u.blocked = false
		u.fullscreenPlayer()
	} else {
		d := &u.deck
		dragging := u.dragPlayer()
		target := 0.
		if u.full {
			target = 1
		}
		// Keep the cover as the shared element. Text is always drawn at its
		// final pixel size. Reversing the lift preserves position and velocity.
		if !dragging {
			d.openProgress = min(1., max(0., u.follow(&d.lift, target, 28, .0025)))
		}
		p := d.openProgress
		opening := p > 0 && p < 1
		if !opening && p == 0 {
			u.blocked = d.queue || d.slide.progress > 0
			u.shell()
			u.blocked = false
			u.mini()
			u.queueSheet()
		}
		if opening {
			u.blocked = true
			targetY := float64(u.H-transportH) * (1 - p)
			top := int(math.Round(targetY))
			if top > 0 {
				cut := clip.Rect(u.px(R{0, 0, u.W, top})).Push(g.Ops)
				if top <= u.top && u.top > 0 {
					u.header(u.margin, u.W-2*u.margin)
				} else {
					u.shell()
				}
				u.box(R{0, 0, u.W, top}, 0, alpha(fg, byte(66*p)))
				u.gradient(R{0, top - 24, u.W, 24}, 0, alpha(fg, 0), alpha(fg, 24), true)
				cut.Pop()
			}
			u.box(R{0, top, u.W, u.H - top}, 0, bg)
			stop := u.floatBy(0, targetY)
			u.fullPlayer()
			if p < .72 {
				u.box(R{0, 0, u.W, u.H}, 0, alpha(bg, byte(230*(1-p/.72))))
			}
			dest := newStageLayout(u.W, u.H).art
			size := 58 + int(math.Round(float64(dest.w-58)*p))
			x := float64(min(47, u.margin))*(1-p) + float64(dest.x)*p
			y := 15*(1-p) + float64(dest.y)*p
			flight := u.floatBy(x-math.Floor(x), y-math.Floor(y))
			u.platter(R{int(x), int(y), size, size}, first(u.now().Cover, u.playArt), accent)
			flight()
			stop()
		} else if p == 1 {
			u.blocked = false
			u.fullPlayer()
		}
		u.blocked = false
		u.liftRegion()
	}
	if u.drawer != "" {
		u.overlay = true
		u.tip = ""
		u.modal()
	}
	if u.tip != "" {
		w := min(u.W-30, len([]rune(tr(u.tip)))*13+22)
		r := R{min(max(5, u.tipAt.x+u.tipAt.w/2-w/2), u.W-w-6), u.tipAt.y - 34, w, 27}
		if r.y < 1 {
			r.y = u.tipAt.y + u.tipAt.h + 5
		}
		u.box(r, 6, fg)
		u.text(r, u.tip, 12, ink, false, 1)
	}
	if g.Now.Before(u.until) {
		w := min(u.W-40, len([]rune(tr(u.toast)))*14+38)
		r := R{(u.W - w) / 2, u.H - 144, w, 40}
		u.box(r, 13, fg)
		u.text(r.shrink(6), u.toast, 13, ink, false, 1)
		u.later(u.until)
	}
}
