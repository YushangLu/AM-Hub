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
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGestures(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.db.ReduceMotion = true
	u.screen = screen{Key: "charts", Tab: "songs"}
	for n := 1; n <= 35; n++ {
		u.screen.Data.Songs = append(u.screen.Data.Songs, T{ID: clock(float64(n)), Title: "测试", URL: "https://music.apple.com/us/song/123", Available: true})
	}
	tracks := u.screen.Data.Songs
	var ops op.Ops
	var router input.Router
	frame := func() {
		ops.Reset()
		u.draw(layout.Context{Constraints: layout.Exact(image.Pt(1340, 848)), Now: time.Now(), Source: router.Source(), Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}})
		router.Frame(&ops)
		u.commit()
	}
	frame()
	click := func(x, y float32) {
		p := f32.Pt(x, y)
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p}, pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p})
		frame()
		frame()
	}
	tap := func(id string) {
		t.Helper()
		x, y := centerHit(t, u, id)
		click(x, y)
	}
	esc := func() { router.Queue(key.Event{Name: key.NameEscape, State: key.Press}); frame(); frame() }
	tap("signal")
	if u.drawer != "sound" {
		t.Fatal("missing mini player quality control")
	}
	tap("sound-item5")
	if u.db.StreamMode != "atmos" || !u.db.streamPreference().Atmos || u.started {
		t.Fatal("Atmos stream choice")
	}
	tap("sound-item4")
	tap("sound-item6")
	if u.db.streamLimit() != -192000 || u.started {
		t.Fatal("quality settings")
	}
	tap("sound-item6")
	tap("sound-item0")
	esc()
	tap("autoMix")
	if !u.db.AutoMix {
		t.Fatal("AutoMix button")
	}
	tap("autoMix")
	if u.db.AutoMix {
		t.Fatal("AutoMix did not turn off")
	}
	tap("shuffle")
	if !u.db.Shuffle || len(u.db.Queue) != len(tracks) {
		t.Fatal("shuffle on empty queue")
	}
	tap("shuffle")
	if u.db.Shuffle || u.now().Title == "" {
		t.Fatal("shuffle restore")
	}
	u.db.Queue = nil
	u.db.Current = -1
	u.until = time.Time{}
	// Exercise the actual account entry and in-app dialog without logging in.
	u.serviceInstalled = true
	u.db.Preferences.Port = 0
	tap("account")
	u.probeSerial++
	u.serviceInstalled = true
	frame()
	tap("account-item0")
	if u.drawer != "signin" || u.login == nil || u.svc.Running() {
		t.Fatal("unified sign in action", u.drawer)
	}
	tap("login-close")
	if u.drawer != "account" || u.login != nil {
		t.Fatal("cancel should keep account menu")
	}
	esc()
	u.db.Preferences.Port = 12340
	tap("cfg")
	if u.drawer != "settings" {
		t.Fatal("settings", u.drawer)
	}
	tap("settings-item1")
	if u.drawer != "sound" {
		t.Fatal("playback settings")
	}
	esc()
	tap("settings-item0")
	if u.drawer != "quality" {
		t.Fatal("settings to quality", u.drawer)
	}
	esc()
	if u.drawer != "settings" {
		t.Fatal("return to settings", u.drawer)
	}
	click(80, 94)
	if u.drawer != "" || u.screen.Key != "charts" {
		t.Fatal("scrim", u.drawer, u.screen.Key)
	}
	tap("quality")
	if u.drawer != "quality" {
		t.Fatal("quality", u.drawer)
	}
	tap("quality-item1")
	if u.db.Preferences.Quality != "alac" {
		t.Fatal("set ALAC", u.db.Preferences.Quality)
	}
	// Hover reveals the inline heart without shifting text.
	rx, ry := centerHit(t, u, "row:0:0:01")
	router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(rx, ry)})
	frame()
	tap("row:0:0:01heart")
	if !u.hearts[ident(tracks[0])] || u.started {
		t.Fatal("favorite hit", u.db.Favorites, u.started)
	}
	router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(640, 391), Scroll: f32.Pt(0, 200)})
	frame()
	frame()
	if u.screen.Offset < 100 {
		t.Fatal("scroll", u.screen.Offset)
	}
	tap("choose")
	tap("chooseall")
	if len(u.selected) != 35 {
		t.Fatal("selection after scrolling")
	}
	esc()
	if u.selecting {
		t.Fatal("escape selection")
	}
	tap("nav:library")
	if u.screen.Key != "favs" {
		t.Fatal("nav", u.screen.Key)
	}
	u.db.Queue = append([]T{}, tracks[:4]...)
	u.db.Current = 1
	frame()
	tap("queue")
	if !u.deck.queue || u.full || u.screen.Key != "favs" {
		t.Fatal("queue must stay over library")
	}
	send := func(k pointer.Kind, x, y float32, buttons pointer.Buttons) {
		router.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: buttons, Position: f32.Pt(x, y)})
		frame()
		frame()
	}
	sx, sy := centerHit(t, u, "q:1")
	_, ey := centerHit(t, u, "q:3")
	send(pointer.Move, sx, sy, 0)
	send(pointer.Press, sx, sy, pointer.ButtonPrimary)
	send(pointer.Move, sx, ey, pointer.ButtonPrimary)
	send(pointer.Release, sx, ey, 0)
	if u.db.Current != 3 || u.now().ID != tracks[1].ID || u.buffering || u.started {
		t.Fatalf("drag must preserve the playback cursor %d %s", u.db.Current, u.now().ID)
	}
	sx, sy = centerHit(t, u, "q:0")
	send(pointer.Move, sx, sy, 0)
	tap("q:0close")
	if len(u.db.Queue) != 3 || u.db.Current != 2 || u.now().ID != tracks[1].ID {
		t.Fatalf("remove before playhead %d %d", len(u.db.Queue), u.db.Current)
	}
	click(500, 38)
	if u.deck.queue || u.screen.Key != "favs" {
		t.Fatal("outside click went through")
	}
	frame()
	router.Queue(key.Event{Name: "Q", State: key.Press, Modifiers: key.ModCtrl})
	frame()
	frame()
	if !u.deck.queue {
		t.Fatal("queue shortcut")
	}
	esc()
	u.db.OfflineLyrics = true
	tap("now")
	if !u.full || u.playerTab != "lyrics" {
		t.Fatal("open player")
	}
	tap("exit")
	if u.full {
		t.Fatal("collapse")
	}
	u.navigate("back", "")
	if u.screen.Key != "charts" || u.screen.Offset == 0 {
		t.Fatal("back")
	}
	u.navigate("forward", "")
	if u.screen.Key != "favs" {
		t.Fatal("forward")
	}
	frame()
	router.Queue(key.Event{Name: "K", Modifiers: key.ModCtrl, State: key.Press})
	frame()
	frame()
	if !router.Source().Focused(&u.search) {
		t.Fatal("keyboard search")
	}
	u.db.Local = []T{{ID: "1", Artist: "Claude", Title: "Z"}, {ID: "2", Album: "Suite", Title: "A"}}
	u.navigate("local", "")
	u.filter.SetText("clau")
	frame()
	if v := u.visibleSongs(u.filter.Text()); len(v) != 1 || v[0].Title != "Z" {
		t.Fatal("filter")
	}
	tap("sort")
	tap("sort-item2")
	if v := u.visibleSongs(""); len(v) != 2 || v[0].Title != "A" || u.db.Local[0].Title != "Z" {
		t.Fatal("sorted source mutated")
	}
	u.editQueue(u.db.Current, 2)
	if u.started || u.buffering {
		t.Fatal("removing a paused song started playback")
	}
	if idx := u.queueIndex(tracks[6]); idx != 2 || len(u.db.Queue) != 3 {
		t.Fatalf("insert %d", idx)
	}
	if idx := u.queueIndex(tracks[6]); idx != 2 || len(u.db.Queue) != 3 {
		t.Fatal("duplicated on reselect")
	}
	u.enqueue(tracks[:2], "Test", "")
	u.enqueue(tracks[:2], "Test", "")
	if len(u.db.Jobs) != 2 || u.drawer != "account" {
		t.Fatal("dedup, no login", len(u.db.Jobs), u.drawer)
	}
	u.closePop()
	u.navigate("jobs", "")
	frame()
	frame()
	tap("jobsTab1")
	if u.panel.jobFilter != 1 {
		t.Fatal("download filter")
	}
	tap("job:" + u.db.Jobs[0].Job.ID)
	if u.drawer != "job" {
		t.Fatal("job detail")
	}
	esc()
	tap("jobstop")
	tap("cancel")
	if u.db.Jobs[0].Status != "已暂停" {
		t.Fatal("unexpected bulk cancellation")
	}
	u.save()
	r, e := readRecord(u.dir)
	if e != nil || len(r.Jobs) != 2 || r.Jobs[0].Status != "已暂停" || len(r.Favorites) != 1 {
		t.Fatal(e)
	}
}
func TestStoredValues(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "music.json")
	if err := os.WriteFile(p, []byte(`{"Volume":42,"Repeat":99,"Current":6,"Jobs":[{"Status":"进行中"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	r, e := readRecord(dir)
	if e != nil || r.Volume != 1 || r.Repeat > 2 || r.Current != -1 || r.Jobs[0].Status != "已暂停" {
		t.Fatal("settings bounds")
	}
	if e = os.WriteFile(p, []byte("corrupt"), 0600); e != nil {
		t.Fatal(e)
	}
	u := newUI(dir, func() {})
	u.change()
	u.shutdown()
	b, _ := os.ReadFile(p)
	if string(b) != "corrupt" {
		t.Fatal("corrupted original must be retained")
	}
}
