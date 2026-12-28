package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"gioui.org/io/key"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/YushangLu/AM-Hub/internal/catalog"
	"github.com/YushangLu/AM-Hub/internal/engine"
	"github.com/YushangLu/AM-Hub/internal/model"
	"github.com/YushangLu/AM-Hub/internal/player"
)

type T = model.Track
type Card = model.Card
type Page = model.Page
type Settings = model.Settings

type Record struct {
	AccountEnabled                       bool
	Vinyl                                bool
	TheatreStyle                         string
	Language                             string
	LyricOffsets                         map[string]int
	Preferences                          Settings
	Local, Favorites, Recent, Queue      []T
	Current                              int
	Volume                               float64
	Repeat                               int
	AutoMix                              bool
	StreamMode                           string
	OutputDevice                         player.OutputDevice
	LosslessOnly, Exclusive              bool
	ShuffleOrder                         []int
	Shuffle, ReduceMotion, OfflineLyrics bool
	Jobs                                 []Task
}
type Task struct {
	Job             model.Job
	Status, Message string
	cancel          context.CancelFunc
}

func dataPath() string {
	if p := first(os.Getenv("AMHUB_HOME"), os.Getenv("MUSICDL_HOME")); p != "" {
		return p
	}
	p, e := os.UserConfigDir()
	if e != nil {
		p = os.TempDir()
	}
	// Keep using an established profile, including the saved session.
	existing := filepath.Join(p, "MusicDL")
	if st, err := os.Stat(existing); err == nil && st.IsDir() {
		return existing
	}
	return filepath.Join(p, "AM Hub")
}
func exists(path string) bool { st, e := os.Stat(path); return e == nil && !st.IsDir() }
func newRecord() Record {
	h, _ := os.UserHomeDir()
	r := Record{StreamMode: "auto", Preferences: model.Defaults(), Volume: .68, Current: -1}
	r.Preferences.Folder = filepath.Join(h, "Music", "AM Hub")
	return r
}
func readRecord(dir string) (Record, error) {
	r := newRecord()
	data, e := os.ReadFile(filepath.Join(dir, "music.json"))
	if os.IsNotExist(e) {
		return r, nil
	}
	if e != nil {
		return r, e
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return newRecord(), err
	}
	for i := range r.Jobs {
		t := &r.Jobs[i]
		if t.Status == "进行中" || t.Status == "排队中" {
			t.Status = "已暂停"
			t.Message = "等待手动恢复"
		}
	}
	r.Repeat = min(2, max(0, r.Repeat))
	r.Volume = min(1., max(0., r.Volume))
	r.Preferences.Parallel = min(5, max(1, r.Preferences.Parallel))
	if r.Current >= len(r.Queue) || r.Current < 0 {
		r.Current = -1
	}
	r.normalizeSound()
	r.checkOrder()
	return r, nil
}
func writeRecord(dir string, r Record) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "music.json")
	if err = os.WriteFile(path+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
func ident(t T) string {
	if t.ID != "" {
		return t.ID
	}
	if t.URL != "" {
		return t.URL
	}
	return t.Path
}
func find(ts []T, t T) int {
	k := ident(t)
	for i, v := range ts {
		if ident(v) == k {
			return i
		}
	}
	return -1
}
func front(ts []T, t T) []T {
	if i := find(ts, t); i >= 0 {
		ts = append(ts[:i], ts[i+1:]...)
	}
	return append([]T{t}, ts...)
}
func clock(s float64) string { n := max(0, int(s)); return fmt.Sprintf("%d:%02d", n/60, n%60) }
func (u *UI) change()        { u.dirty = true; u.saveAfter = time.Now().Add(time.Millisecond * 400); u.wake() }

// Record contains slices of values. The UI may keep editing them while
// the snapshot is encoded and atomically replaced by the single writer.
func (r Record) snapshot() Record {
	r.LyricOffsets = maps.Clone(r.LyricOffsets)
	r.Local = slices.Clone(r.Local)
	r.Favorites = slices.Clone(r.Favorites)
	r.Queue = slices.Clone(r.Queue)
	r.ShuffleOrder = slices.Clone(r.ShuffleOrder)
	r.Recent = slices.Clone(r.Recent)
	r.Jobs = slices.Clone(r.Jobs)
	return r
}
func (u *UI) flushChanges() {
	if u.saveDone != nil {
		select {
		case err := <-u.saveDone:
			u.saveDone = nil
			if err != nil {
				u.notify("无法写入本机设置，请检查目录权限")
			}
		default:
			return
		}
	}
	if u.readOnly || !u.dirty {
		return
	}
	if u.g.Now.Before(u.saveAfter) {
		u.later(u.saveAfter)
		return
	}
	done := make(chan error, 1)
	u.saveDone = done
	u.dirty = false
	data, dir := u.db.snapshot(), u.dir
	go func() {
		done <- writeRecord(dir, data)
		u.wake()
	}()
}
func (u *UI) save() {
	if u.saveDone != nil {
		if err := <-u.saveDone; err != nil {
			u.dirty = true
		}
		u.saveDone = nil
	}
	if !u.dirty || u.readOnly {
		return
	}
	if err := writeRecord(u.dir, u.db); err != nil {
		u.notify("无法写入本机设置，请检查目录权限")
	}
	u.dirty = false
}
func (u *UI) now() T {
	if i := u.db.Current; i >= 0 && i < len(u.db.Queue) {
		return u.db.Queue[i]
	}
	return T{}
}
func (u *UI) local(t T) T {
	if t.Path != "" {
		return t
	}
	if v, ok := u.files[ident(t)]; ok {
		return v
	}
	return t
}
func (u *UI) reindex() {
	u.shownSource = nil
	u.shown = nil
	u.files = map[string]T{}
	u.hearts = map[string]bool{}
	for i := len(u.db.Local) - 1; i >= 0; i-- {
		t := u.db.Local[i]
		u.files[ident(t)] = t
	}
	for _, t := range u.db.Favorites {
		u.hearts[ident(t)] = true
	}
}
func (u *UI) like(t T) {
	if i := find(u.db.Favorites, t); i >= 0 {
		u.db.Favorites = append(u.db.Favorites[:i], u.db.Favorites[i+1:]...)
		u.notify("已取消喜欢")
	} else {
		u.db.Favorites = front(u.db.Favorites, t)
		u.notify("已加入喜欢的音乐")
	}
	u.reindex()
	u.change()
}
func (u *UI) mergeLocal(ts []T) {
	seen := map[string]bool{}
	for _, t := range u.db.Local {
		seen[t.Path] = true
	}
	var out []T
	for _, t := range ts {
		if t.Path != "" && !seen[t.Path] {
			out = append(out, t)
			seen[t.Path] = true
		}
	}
	u.db.Local = append(out, u.db.Local...)
	u.reindex()
	u.change()
	u.notify(fmt.Sprintf("已导入 %d 首", len(out)))
}
func (u *UI) scan(path string) {
	if path == "" {
		return
	}
	u.notify("正在读取本地音乐")
	go func() {
		var tracks []T
		var failed int
		var reason error
		e := filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
			if u.ctx.Err() != nil {
				return u.ctx.Err()
			}
			if err != nil {
				if p == path {
					return err
				}
				return nil
			}
			if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			switch strings.ToLower(filepath.Ext(p)) {
			case ".mp3", ".m4a", ".ogg", ".flac", ".wav", ".alac", ".aac", ".opus", ".aiff", ".wma", ".oga", ".aif", ".mka", ".ape", ".wv", ".ac3", ".ec3", ".mp4", ".m4v", ".caf", ".amr", ".webm":
				if t, err := player.Inspect(p); err == nil {
					t.Path = p
					if t.Title == "" {
						t.Title = filepath.Base(p)
					}
					tracks = append(tracks, t)
				} else {
					failed++
					reason = err
				}
			}
			return nil
		})
		u.post(func() {
			if e != nil {
				u.notify("无法读取该位置")
				return
			}
			if failed > 0 && len(tracks) == 0 {
				u.fail(reason)
				return
			}
			u.mergeLocal(tracks)
			u.navigate("local", "")
			if failed > 0 {
				u.notify(fmt.Sprintf("已跳过 %d 个无法读取的文件", failed))
			}
		})
	}()
}

type screen struct {
	orders                map[string]listOrder
	Key, Query, Tab       string
	ShelfTitle, GenreName string
	CardCover             string
	Data                  Page
	Offset, Index         int
	Error                 string
	Loading               bool
}
type Core struct {
	albumRequest                   *albumLookup
	db                             Record
	dir                            string
	playIssue                      string
	serviceInstalled, sessionSaved bool
	minimized, sleeping            bool
	connection                     accountState
	probeSerial                    uint64
	client                         *catalog.Client
	svc                            *engine.Service
	audio                          *player.Player
	nextRound, previousRound       []int
	transition                     *mixSession
	ctx                            context.Context
	quit                           context.CancelFunc
	pending                        chan func()
	wake                           func()
	dirty, readOnly                bool
	saveAfter                      time.Time
	saveDone                       chan error
	hearts                         map[string]bool
	files                          map[string]T
	screen                         screen
	history, future                []screen
	serial                         uint64
	cancelPage                     context.CancelFunc
	portState, svcStatus           string
	serviceBusy                    bool
	selected                       map[string]bool
	playSeq, lyricSeq              uint64
	streaming                      bool
	pendingSeek                    float64
	pendingPaused                  bool
	remember                       bool
	cancelLyrics                   context.CancelFunc
	lyricSource, lyricPath         string
	lyricSynced                    bool
	lyricShift                     float64
	buffering, preview, started    bool
	cancelPlay                     context.CancelFunc
	cleanup                        func()
	lines                          []player.Line
	lyrMsg                         string
	lyrTrack                       string
	progress                       player.State
	workers                        sync.WaitGroup
}

func (u *UI) post(fn func()) {
	select {
	case u.pending <- fn:
		u.wake()
	case <-u.ctx.Done():
	}
}
func (u *UI) notify(s string) {
	u.toast = s
	u.until = time.Now().Add(3400 * time.Millisecond)
	u.wake()
}
func (u *UI) fail(e error) {
	if e != nil && !errors.Is(e, context.Canceled) {
		u.notify(e.Error())
	}
}
func (u *UI) navigate(k, q string) {
	if u.theatre.active {
		u.leaveTheatre()
	}
	if u.drawer == "inspect" {
		u.stopInspect()
	}
	u.deck.queue = false
	u.deck.drag = queueDrag{}
	u.deck.slide = queueSlide{}
	u.selecting = false
	if h := u.hits["scrollmain"]; h != nil {
		h.wheel = time.Time{}
	}
	if u.frame > 0 {
		u.g.Execute(key.FocusCmd{})
	}
	if k == "forward" {
		if len(u.future) == 0 {
			return
		}
		u.serial++
		if u.cancelPage != nil {
			u.cancelPage()
		}
		if !u.screen.Loading {
			u.history = append(u.history, u.screen)
		}
		i := len(u.future) - 1
		u.screen = u.future[i]
		u.future = u.future[:i]
	} else if k == "back" {
		if len(u.history) == 0 {
			return
		}
		if !u.screen.Loading {
			u.future = append(u.future, u.screen)
		}
		u.serial++
		if u.cancelPage != nil {
			u.cancelPage()
		}
		i := len(u.history) - 1
		u.screen = u.history[i]
		u.history = u.history[:i]
		if u.screen.Loading {
			u.load("")
		}
	} else {
		prev := u.screen
		if k == "refresh" && prev.Key == "cloud:playlists" {
			for _, list := range prev.Data.Playlists {
				u.playlistImages.drop(list.ID)
			}
		}
		if k != "refresh" {
			u.future = nil
			if u.screen.Key != "" && !u.screen.Loading {
				u.history = append(u.history, u.screen)
				if len(u.history) > 18 {
					u.history = u.history[1:]
				}
			}
			u.screen = screen{Key: k, Query: q, Tab: "songs"}
		}
		if k == "charts" {
			u.screen.Tab = "overview"
		}
		u.load("")
	}
	u.search.SetText("")
	if u.screen.Key == "search" {
		u.search.SetText(u.screen.Query)
	}
	if strings.HasPrefix(u.screen.Query, "https://") {
		u.search.SetText("")
	}
	u.selected = map[string]bool{}
	u.focus = ""
	u.drawer = ""
	u.full = false
	u.filter.SetText("")
	u.shownSource = nil
	u.shown = nil
	u.sortedCards = cardView{}
	u.wake()
}
func (s screen) canReload() bool {
	switch s.Key {
	case "", "local", "favs", "jobs", "queue", "history", "settings":
		return false
	case "shelf":
		return s.Query != ""
	}
	return true
}
func (u *UI) load(more string) {
	u.serial++
	seq := u.serial
	if u.cancelPage != nil {
		u.cancelPage()
	}
	s := u.screen
	k := s.Key
	if !s.canReload() {
		return
	}
	if s.privatePage() && !u.client.Signed() {
		if u.svc.Running() && !u.serviceBusy && !u.connection.checking && u.db.AccountEnabled {
			u.checkLibrary()
		}
		if u.connection.starting && !u.connection.checking && u.connection.issue != "" {
			u.screen.Loading = false
			u.screen.Error = u.connection.issue
			return
		}
		if u.connection.starting || u.connection.checking || u.canRestore() {
			u.screen.Loading = true
			u.screen.Error = ""
			if !u.serviceBusy && !u.connection.checking {
				u.start(false, false)
			}
			return
		}
		u.screen.Loading = false
		u.screen.Error = first(u.connection.issue, "登录 Apple Music 后可查看资料库")
		return
	}
	ctx, cancel := context.WithCancel(u.ctx)
	u.cancelPage = cancel
	u.screen.Loading = true
	u.screen.Error = ""
	region := u.db.Preferences.Region
	if (more != "" || k == "shelf") && s.Data.Region != "" {
		region = s.Data.Region
	}
	go func() {
		var p Page
		var e error
		switch k {
		case "discover", "category":
			p, e = u.client.Discover(ctx, region, s.Query)
		case "charts":
			p, e = u.client.ChartPage(ctx, region, more, s.Data.Next[more], s.Query)
		case "categories":
			p, e = u.client.Categories(ctx, region)
		case "shelf":
			p, e = u.client.Room(ctx, region, s.Query, s.Data.Next[more])

		case "search":
			p, e = u.client.Browse(ctx, s.Query, region, more, s.Data.Next[more])
		default:
			p, e = u.client.Cloud(ctx, strings.TrimPrefix(k, "cloud:"), s.Data.Next[more])
		}
		u.post(func() {
			if seq != u.serial {
				return
			}
			u.screen.Loading = false
			if e != nil {
				if k == "shelf" && more == "" && u.screen.Data.Kind == "shelf" {
					u.notify("暂时只显示已载入的内容")
				} else if more == "" {
					u.screen.Error = e.Error()
				} else {
					u.fail(e)
				}
				return
			}
			if more != "" {
				d := &u.screen.Data
				d.Songs = append(d.Songs, p.Songs...)
				d.Albums = append(d.Albums, p.Albums...)
				d.Artists = append(d.Artists, p.Artists...)
				d.Playlists = append(d.Playlists, p.Playlists...)
				d.Videos = append(d.Videos, p.Videos...)
				d.Cities = append(d.Cities, p.Cities...)
				d.Daily = append(d.Daily, p.Daily...)
				d.Collection = append(d.Collection, p.Collection...)
				if d.Next != nil {
					d.Next[more] = p.Next[more]
					// A room cursor advances all content types together.
					if k == "shelf" {
						next := max(p.Next["songs"], p.Next["collection"])
						d.Next["songs"], d.Next["collection"] = next, next
					}
				}
			} else {
				u.screen.Data = p
				if k == "charts" {
					if u.screen.Tab != "overview" {
						selected := false
						for _, gr := range resultGroups(p, len(p.Songs)) {
							if u.screen.Tab == gr.key {
								selected = true
							}
						}
						if !selected {
							u.screen.Tab = "overview"
						}
					}
					return
				}
				if k == "shelf" {
					u.screen.Data.Title = u.screen.ShelfTitle
					u.screen.Offset = 0
					if u.screen.Tab == "collection" && len(p.Collection) > 0 {
						return
					}
				}
				u.screen.Tab = "songs"
				if len(p.Collection) > 0 && len(p.Songs) == 0 {
					u.screen.Tab = "collection"
					return
				}
				if p.Kind == "artist" && len(p.Albums) > 0 || len(p.Songs) == 0 && len(p.Albums) > 0 {
					u.screen.Tab = "albums"
				} else if len(p.Songs) == 0 && len(p.Playlists) > 0 {
					u.screen.Tab = "playlists"
				} else if len(p.Songs) == 0 && len(p.Artists) > 0 {
					u.screen.Tab = "artists"
				} else if len(p.Songs) == 0 && len(p.Videos) > 0 {
					u.screen.Tab = "music-videos"
				}
			}
		})
	}()
}
func (u *UI) stop() {
	u.cancelMix()
	u.cancelLookup()
	u.playSeq++
	u.audio.Stop()
	if u.cancelPlay != nil {
		u.cancelPlay()
		u.cancelPlay = nil
	}
	if u.cleanup != nil {
		clear := u.cleanup
		u.cleanup = nil
		u.workers.Add(1)
		go func() { defer u.workers.Done(); clear() }()
	}
	u.started = false
	u.buffering = false
	u.streaming = false
	u.pendingSeek = 0
	u.pendingPaused = false
	u.remember = false
}
func (u *UI) playAt(i int, preview bool) {
	if len(u.db.Queue) == 0 {
		return
	}
	u.stop()
	i = (i + len(u.db.Queue)) % len(u.db.Queue)
	u.db.Current = i
	u.setTrack(preview)
	seq := u.playSeq
	origin := u.now()
	t := u.playable(origin)
	preference := u.db.streamPreference()
	u.buffering = true
	p := u.db.Preferences
	if !preview && (t.Path == "" || !exists(t.Path)) && t.URL != "" && (u.connection.starting || u.canRestore()) {
		u.connection.play = true
		u.connection.playSeq = seq
		if !u.serviceBusy {
			u.start(false, true)
		}
		return
	}
	connected := u.portState != ""
	ctx, cancel := context.WithCancel(u.ctx)
	u.cancelPlay = cancel
	u.workers.Add(1)
	u.readEmbedded(ctx, t, seq)
	go func() {
		defer u.workers.Done()
		var src string
		var clear func()
		var live *engine.Live
		var err error
		dur := t.Seconds
		if preview {
			if origin.Preview == "" && origin.URL != "" {
				if pg, e := u.client.Browse(ctx, origin.URL, p.Region, "", 0); e == nil && len(pg.Songs) > 0 {
					origin = pg.Songs[0]
				}
			}
			src = origin.Preview
			dur = 0
			if !strings.HasPrefix(src, "https://") {
				err = errors.New("没有可用的试听片段")
			}
		} else if t.Path != "" && exists(t.Path) {
			src = t.Path
		} else if t.URL != "" || t.ID != "" && !strings.HasPrefix(t.ID, "local-") {
			if !connected && engine.ProbeContext(ctx, p.Port) == "" {
				err = errors.New("请连接播放服务")
			} else {
				live, err = engine.OpenSelected(ctx, t, p.Port, preference)
				if err == nil {
					clear = live.Close
				}
			}
		} else {
			err = errors.New("未找到音乐文件")
		}
		if ctx.Err() != nil {
			if clear != nil {
				clear()
			}
			return
		}
		accepted := make(chan struct{})
		u.post(func() {
			close(accepted)
			if seq != u.playSeq {
				if clear != nil {
					clear()
				}
				return
			}
			u.buffering = false
			if err != nil {
				if clear != nil {
					clear()
				}
				if !preview && origin.URL != "" {
					u.playIssue = err.Error()
					if u.officialOnly() && u.playIssue == "请连接播放服务" {
						u.playIssue = "可在此试听，或前往 Apple Music 听整曲"
					}
					u.menuTrack = origin
					u.pop("playhelp")
				} else {
					u.fail(err)
				}
				return
			}
			u.cleanup = clear
			u.streaming = live != nil
			u.started = true
			if live != nil {
				err = u.audio.Stream(live, u.pendingSeek, dur)
			} else {
				err = u.audio.Play(src, u.pendingSeek, dur)
			}
			if err != nil {
				u.stop()
				u.fail(err)
				return
			}
			if u.pendingPaused {
				u.audio.Pause()
				u.pendingPaused = false
			}
			u.remember = true
			if !preview {
				u.fetchLyrics()
			}
		})
		if clear != nil {
			select {
			case <-accepted:
			case <-ctx.Done():
				select {
				case <-accepted:
				default:
					clear()
				}
			}
		}
	}()
}
func (u *UI) play(ts []T, i int) { u.startList(ts, i, false) }
func (u *UI) toggle() {
	if u.buffering {
		u.stop()
		return
	}
	if !u.started {
		if len(u.db.Queue) > 0 {
			u.playAt(max(0, u.db.Current), u.preview)
		} else {
			u.startList(u.playbackList(), 0, u.db.Shuffle)
		}
		return
	}
	if u.progress.Playing || u.progress.Loading {
		u.audio.Pause()
		if u.transition != nil && u.audio.State().Mixing {
			u.transition.audio.Pause()
		}
	} else {
		u.audio.Resume()
		if u.transition != nil && u.audio.State().Mixing {
			u.transition.audio.Resume()
		}
	}
	u.wake()
}
func (u *UI) clearLyrics() {
	if u.cancelLyrics != nil {
		u.cancelLyrics()
		u.cancelLyrics = nil
	}
	u.lyricSeq++
	u.lyrTrack = ""
	u.lines = nil
	u.lyrMsg = ""
	u.lyricOffset = -1
	u.lyricManual = time.Time{}
	u.lyricSource = ""
	u.lyricPath = ""
	u.lyricSynced = false
	u.lyricShift = 0
}
func (u *UI) fetchLyrics() { u.loadLyrics(false) }
func (u *UI) loadLyrics(refresh bool) {
	t := u.local(u.now())
	if t.Title == "" || u.lyrTrack == ident(t) && !refresh {
		return
	}
	if u.preview {
		u.lyrMsg = "试听片段没有整曲时间轴"
		return
	}
	u.clearLyrics()
	u.lyrTrack = ident(t)
	u.lyricShift = float64(u.db.LyricOffsets[ident(t)]) / 1000
	seq := u.lyricSeq
	u.lyrMsg = "正在查找同步歌词…"
	opt := player.LyricOptions{Dir: u.dir, Offline: u.db.OfflineLyrics, Refresh: refresh}
	if u.portState != "" || u.streaming {
		opt.Port = u.db.Preferences.Port
	}
	ctx, cancel := context.WithTimeout(u.ctx, 14*time.Second)
	u.cancelLyrics = cancel
	go func() {
		defer cancel()
		r, e := player.LoadLyrics(ctx, t, opt)
		u.post(func() {
			if seq != u.lyricSeq {
				return
			}
			u.lines = r.Lines
			u.lyricSource = r.Source
			u.lyricPath = r.Path
			u.lyricSynced = r.Synced
			u.lyricOffset = -1
			u.lyrMsg = "暂无歌词"
			if e != nil {
				u.lyrMsg = "没有找到匹配的歌词"
			}
		})
	}()
}
func (u *UI) probe() {
	if u.connection.starting {
		return
	}
	port := u.db.Preferences.Port
	u.probeSerial++
	serial := u.probeSerial
	go func() {
		installed, saved := u.svc.Installed(), u.svc.HasSession()
		v := engine.ProbeContext(u.ctx, port)
		u.post(func() {
			if serial == u.probeSerial && port == u.db.Preferences.Port {
				u.portState = v
				u.serviceInstalled, u.sessionSaved = installed, saved
				if v != "" && !u.serviceBusy {
					u.schedule()
				}
				if v == "" && !u.svc.Running() && u.client.Signed() {
					u.client.Logout()
				}
			}
		})
	}()
}
func (u *UI) enqueue(ts []T, group, url string) {
	n := 0
	seen := map[string]bool{}
	key := func(j model.Job) string {
		return ident(j.Track) + j.URL + j.Settings.Quality + fmt.Sprint(j.Settings.MaxHz)
	}
	for _, t := range u.db.Jobs {
		if t.Status == "进行中" || t.Status == "排队中" || t.Status == "已暂停" {
			seen[key(t.Job)] = true
		}
	}
	if url != "" {
		ts = []T{{Title: "链接下载", URL: url}}
	}
	for i, t := range ts {
		if url == "" && (!t.Available || t.URL == "") {
			continue
		}
		j := model.Job{ID: fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprint(time.Now().UnixNano(), n, ident(t)))))[:18], Track: t, URL: url, Group: group, Settings: u.db.Preferences}
		if group != "" {
			j.Index = i + 1
		}
		if seen[key(j)] {
			continue
		}
		seen[key(j)] = true
		st := "排队中"
		if u.portState == "" && !u.canRestore() && !u.connection.starting {
			st = "已暂停"
		}
		u.db.Jobs = append(u.db.Jobs, Task{Job: j, Status: st})
		n++
	}
	u.change()
	if n == 0 {
		u.notify("没有新增任务，曲目已排队或当前地区不可用")
		return
	}
	if u.panel.jobFilter > 1 {
		u.panel.jobFilter = 0
	}
	u.notify(fmt.Sprintf("已加入 %d 项下载", n))
	if u.portState == "" {
		if u.connection.starting || u.canRestore() {
			if !u.serviceBusy {
				u.start(false, false)
			}
		} else {
			u.pop("account")
		}
	} else {
		u.schedule()
	}
}
func (u *UI) schedule() {
	if u.portState == "" {
		return
	}
	running := 0
	for _, j := range u.db.Jobs {
		if j.Status == "进行中" {
			running++
		}
	}
	for i := range u.db.Jobs {
		if running >= u.db.Preferences.Parallel || u.ctx.Err() != nil {
			break
		}
		t := &u.db.Jobs[i]
		if t.Status != "排队中" {
			continue
		}
		ctx, cancel := context.WithCancel(u.ctx)
		t.cancel = cancel
		t.Status = "进行中"
		t.Message = "正在连接"
		running++
		job := t.Job
		u.workers.Add(1)
		go func() {
			defer u.workers.Done()
			result, err := engine.Download(ctx, job, func(msg string) {
				u.post(func() {
					if t := u.task(job.ID); t != nil && t.Status == "进行中" {
						t.Message = msg
					}
				})
			})
			u.post(func() {
				if t := u.task(job.ID); t != nil {
					t.cancel = nil
					if ctx.Err() != nil {
						t.Status = "已取消"
						t.Message = ""
					} else if err != nil {
						t.Status = "失败"
						t.Message = err.Error()
					} else {
						t.Status = "已完成"
						t.Message = result.Info
						if result.Path != "" {
							t.Job.Track = result
							if exists(result.Path) {
								u.db.Local = append([]T{result}, u.db.Local...)
								u.reindex()
							}
						}
					}
				}
				cancel()
				u.change()
				u.schedule()
			})
		}()
	}
}
func (u *UI) task(id string) *Task {
	for i := range u.db.Jobs {
		if u.db.Jobs[i].Job.ID == id {
			return &u.db.Jobs[i]
		}
	}
	return nil
}
func (u *UI) songs() []T {
	switch u.screen.Key {
	case "local":
		return u.db.Local
	case "favs":
		return u.db.Favorites
	case "history":
		return u.db.Recent
	case "queue":
		return u.db.Queue
	}
	return u.screen.Data.Songs
}
