package desktop

import (
	"context"
	"strings"
	"time"

	"github.com/YushangLu/AM-Hub/internal/engine"
	"github.com/YushangLu/AM-Hub/internal/player"
)

type mixSession struct {
	audio  *player.Player
	ctx    context.Context
	cancel context.CancelFunc
	index  int
	track  T
	done   chan struct{}
	live   *engine.Live // written once, before closing done
}

func (u *UI) planMix() {
	r := &u.db
	if u.transition != nil || r.Exclusive || !r.AutoMix || u.preview || !u.started || !u.progress.Playing ||
		r.Repeat == 2 || len(r.Queue) < 2 || r.Current < 0 || r.Current+1 >= len(r.Queue) && r.Repeat == 0 ||
		u.progress.Duration < 12 || u.progress.Duration-u.progress.Position < 1 {
		return
	}
	j := u.nextIndex()
	t := u.playable(r.Queue[j])
	if t.Seconds < 12 || ident(u.now()) == ident(r.Queue[j]) {
		return
	}
	remote := (u.portState != "" || u.streaming) && (t.URL != "" || t.ID != "" && !strings.HasPrefix(t.ID, "local-"))
	if t.Path == "" && !remote {
		return
	}
	next := player.New()
	next.SetVolume(r.Volume)
	next.SetOutputDevice(r.OutputDevice)
	link := u.audio.Arm(next)
	if link == nil {
		return
	}
	ctx, cancel := context.WithCancel(u.ctx)
	m := &mixSession{audio: next, ctx: ctx, cancel: cancel, track: r.Queue[j], index: j, done: make(chan struct{})}
	u.transition = m
	port := r.Preferences.Port
	preference := r.streamPreference()
	u.workers.Add(1)
	go func() {
		defer u.workers.Done()
		defer close(m.done)
		select {
		case <-link.Warm():
		case <-ctx.Done():
			return
		}
		if ctx.Err() != nil {
			return
		}
		if t.Path != "" && exists(t.Path) {
			_ = link.Prepare(t.Path, nil, t.Seconds)
		} else if remote {
			live, err := engine.OpenSelected(ctx, t, port, preference)
			if err != nil {
				return
			}
			m.live = live
			if ctx.Err() == nil {
				_ = link.Prepare("", live, t.Seconds)
			}
		}
	}()
}

func (u *UI) cancelMix() {
	m := u.transition
	if m == nil {
		return
	}
	u.transition = nil
	u.audio.Detach()
	m.cancel()
	m.audio.Stop()
	u.workers.Add(1)
	go func() {
		defer u.workers.Done()
		<-m.done
		m.audio.Close()
		if m.live != nil {
			m.live.Close()
		}
	}()
}

// The successor is already playing. Transfer ownership without reopening
// the source, rewinding the intro, or counting a prefetch as a recent play.
func (u *UI) promoteMix() bool {
	m := u.transition
	if m == nil || !u.audio.State().Mixing || m.index >= len(u.db.Queue) || m.track != u.db.Queue[m.index] {
		return false
	}
	select {
	case <-m.done:
	default:
		return false
	}
	state := m.audio.State()
	if state.Error != "" || state.Ended || state.Primed || !state.Playing && !state.Loading && !state.Paused {
		return false
	}
	u.transition = nil
	old := u.audio
	u.stop()
	u.workers.Add(1)
	go func() { defer u.workers.Done(); old.Close() }()
	u.db.Current = u.advance(1)
	u.audio = m.audio
	u.audio.FullGain()
	if state.Paused {
		u.audio.Resume()
	}
	u.cancelPlay = m.cancel
	u.streaming = m.live != nil
	if m.live != nil {
		u.cleanup = m.live.Close
	}
	u.started, u.preview, u.remember = true, false, true
	u.progress = u.audio.State()
	u.setTrack(false)
	u.readEmbedded(m.ctx, u.local(u.now()), u.playSeq)
	u.fetchLyrics()
	return true
}

func (u *UI) setTrack(preview bool) {
	u.stage.clock = rotationClock{}
	u.playIssue = ""
	u.preview = preview
	u.change()
	u.clearLyrics()
	u.trackTime = time.Now()
	u.playArt = ""
	if preview {
		u.lyrMsg = "试听片段没有整曲时间轴"
	}
	if u.deck.queue || u.full && u.playerTab == "queue" {
		u.queueScroll = max(0, u.db.Current*62-78)
	}
}

func (u *UI) readEmbedded(ctx context.Context, t T, seq uint64) {
	if t.Path == "" || t.Cover != "" || u.preview {
		return
	}
	u.workers.Add(1)
	go func() {
		defer u.workers.Done()
		im, c := localArt(ctx, t.Path)
		if im != nil {
			u.post(func() {
				if seq == u.playSeq {
					u.playArt = "embedded:" + t.ID
					u.imgs.store(u.playArt, im, c)
				}
			})
		}
	}()
}

func (u *UI) toggleMix() {
	if u.db.Exclusive {
		u.pop("sound")
		return
	}
	u.db.AutoMix = !u.db.AutoMix
	if !u.db.AutoMix {
		u.cancelMix()
		u.notify("智能混音已关闭")
	} else {
		if len(u.db.Queue) == 1 && !u.preview && u.db.Repeat != 2 && u.fillSingle() {
			u.queueChanged()
			if u.db.Shuffle {
				u.db.shuffleFrom(u.db.Current)
			}
			u.queueScroll = max(0, u.db.Current*62-78)
		}
		if u.db.Repeat == 2 {
			u.notify("智能混音已开启，单曲循环时暂停混音")
		} else {
			u.notify("智能混音已开启")
		}
		u.planMix()
	}
	u.change()
}

func (u *UI) mixButton(r R) {
	if u.db.Exclusive {
		u.signalButton("autoMix", r, true)
		return
	}
	tip := "开启智能混音 · AutoMix"
	if u.db.AutoMix {
		tip = "关闭智能混音 · AutoMix"
	}
	h := u.hot("autoMix", r, tip)
	defer u.zoomAt(r, 1-.065*u.press(h))()
	bgc, txt := raised, sub
	if u.db.AutoMix {
		bgc, txt = mix(side, accent, .12), accent
	}
	if u.progress.Mixing && u.transition != nil {
		bgc, txt = accent, ink
	}
	u.box(r, r.h/2, mix(bgc, fg, .065*u.hover(h)))
	if r.w >= 90 {
		u.icon(R{r.x + 8, r.y, 22, r.h}, "automix", 19, txt)
		u.text(R{r.x + 29, r.y - 1, r.w - 36, r.h}, "AutoMix", 13, txt, true, 1)
	} else {
		u.icon(r, "automix", 21, txt)
	}
	if h.clicked {
		u.intent = u.toggleMix
	}
}

func (u *UI) shuffleList(r R, ts []T) {
	play := func() { u.startList(ts, 0, true) }
	if r.w >= 104 {
		u.pill("shuffleAll", r, "shuffle", "随机播放", false, play)
	} else {
		u.box(r, 10, raised)
		u.button("shuffleAll", r, "shuffle", "随机播放", 20, fg, play)
	}
}
