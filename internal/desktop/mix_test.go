package desktop

import (
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestShuffleRoundTrip(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	for n := 2; n < 70; n++ {
		rows := make([]T, n)
		for i := range rows {
			rows[i] = T{ID: fmt.Sprint(i)}
		}
		u.db.Queue = slices.Clone(rows)
		u.db.Current = n / 2
		u.db.Repeat = 2
		playing := u.now()
		u.toggleShuffle()
		if u.now() != playing || u.db.Current != 0 || !u.db.Shuffle || u.db.Repeat == 2 {
			t.Fatal("jumped on toggle")
		}
		seen := map[string]bool{}
		for j := range rows {
			if seen[u.now().ID] || u.db.Current != j {
				t.Fatalf("duplicate %d %+v", j, u.now())
			}
			seen[u.now().ID] = true
			if j+1 < n {
				before := u.now()
				u.db.Current = u.advance(1)
				after := u.now()
				u.db.Current = u.advance(-1)
				if u.now() != before {
					t.Fatal("previous")
				}
				u.db.Current = u.advance(1)
				if u.now() != after {
					t.Fatal("unstable next")
				}
			}
		}
		u.started = true
		u.step(1, true)
		if u.started || u.db.Current != n-1 {
			t.Fatal("did not stop")
		}
		last := u.now()
		first := u.db.Queue[u.nextIndex()]
		if first == last {
			t.Fatal("repeated across boundary")
		}
		u.db.Current = u.advance(1)
		if u.now() != first || u.db.Current != 0 {
			t.Fatal("incorrect wrap")
		}
		u.db.Current = u.advance(-1)
		if u.now() != last {
			t.Fatal("cannot undo cycle")
		}
		u.db.Current = u.advance(1)
		if u.now() != first {
			t.Fatal("cannot redo cycle")
		}
		u.toggleShuffle()
		if !slices.Equal(rows, u.db.Queue) || u.now() != first {
			t.Fatal("album order not restored")
		}
	}
}

func TestShuffleFilteredSelection(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.screen = screen{Key: "local", Tab: "songs"}
	u.db.Local = []T{{ID: "a", Artist: "AB"}, {ID: "b", Artist: "CD"}, {ID: "c", Artist: "AB"}}
	u.db.Queue = []T{u.db.Local[2]}
	u.db.Current = 0
	u.filter.SetText("ab")
	u.toggleShuffle()
	if u.now().ID != "c" || len(u.db.Queue) != 2 || u.db.Queue[1].ID != "a" {
		t.Fatal("wrong visible context", u.db.Queue)
	}
	u.toggleShuffle()
	if u.db.Current != 1 || u.now().ID != "c" || u.db.Queue[0].ID != "a" {
		t.Fatal("restore")
	}
}

func TestMixFromSelectedRow(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.screen = screen{Key: "local", Tab: "songs"}
	u.db.Local = []T{{ID: "local-a"}, {ID: "local-b"}, {ID: "local-c"}}
	u.db.Queue = []T{u.db.Local[1]}
	u.db.Current = 0
	u.toggleMix()
	if u.now().ID != "local-b" || u.db.Current != 1 || u.db.Queue[u.nextIndex()].ID != "local-c" {
		t.Fatal("incomplete queue", u.db.Queue)
	}
	u.toggleMix()
	if u.started || u.transition != nil {
		t.Fatal("unexpected playback")
	}
}

func TestShuffleEditsAndPersistence(t *testing.T) {
	dir := t.TempDir()
	u := newUI(dir, func() {})
	defer u.shutdown()
	u.db.Queue = []T{{ID: "A"}, {ID: "A", Title: "repeat"}, {ID: "B"}, {ID: "C"}}
	u.db.Current = 1
	u.toggleShuffle()
	u.toggleMix()
	u.insertQueue(1, T{ID: "next"})
	u.insertQueue(len(u.db.Queue), T{ID: "extra"})
	u.moveQueue(0, 2)
	u.editQueue(find(u.db.Queue, T{ID: "B"}), 2)
	if u.now().Title != "repeat" {
		t.Fatal("lost duplicate")
	}
	snapshot := u.db.snapshot()
	u.moveQueue(0, 1)
	if slices.Equal(snapshot.ShuffleOrder, u.db.ShuffleOrder) {
		t.Fatal("save aliases live queue")
	}
	if err := writeRecord(dir, snapshot); err != nil {
		t.Fatal(err)
	}
	var err error
	u.db, err = readRecord(dir)
	if err != nil || !u.db.AutoMix || !u.db.Shuffle {
		t.Fatal("mode not persisted", err)
	}
	u.toggleShuffle()
	if u.db.Current != 1 || u.now().Title != "repeat" || !slices.Equal(u.db.Queue, []T{{ID: "A"}, {ID: "A", Title: "repeat"}, {ID: "next"}, {ID: "C"}, {ID: "extra"}}) {
		t.Fatal("edited order", u.db.Queue)
	}
	u.db.Shuffle = true
	u.db.ShuffleOrder = []int{3, 9, 3, -2, 6}
	u.db.checkOrder()
	u.toggleShuffle()
	if u.now().Title != "repeat" {
		t.Fatal("malformed saved order")
	}
}

func TestMixThroughUI(t *testing.T) {
	if os.Getenv("MUSICDL_TEST_OUTPUT") != "1" {
		t.Skip("muted device test")
	}
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "generated.m4a")
	cmd := exec.Command(bin, "-nostdin", "-v", "error", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo", "-t", "14", "-c:a", "alac", file)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "generated.lrc"), []byte("[00:00.00]start\n[00:02.00]middle\n[00:07.00]later"), 0600); err != nil {
		t.Fatal(err)
	}
	u := newUI(dir, func() {})
	defer u.shutdown()
	u.db.OfflineLyrics = true
	u.db.ReduceMotion = true
	u.audio.SetVolume(0)
	u.db.Volume = 0
	u.db.AutoMix = true
	u.screen = screen{Key: "local", Tab: "songs"}
	rows := []T{{ID: "local-one", Title: "one", Path: file, Seconds: 14, Cover: "embedded:test"}, {ID: "local-two", Title: "two", Path: file, Seconds: 14, Cover: "embedded:test"}}
	var ops op.Ops
	var router input.Router
	frame := func() {
		ops.Reset()
		u.draw(layout.Context{Constraints: layout.Exact(image.Pt(820, 560)), Ops: &ops, Now: time.Now(), Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}})
		router.Frame(&ops)
		u.commit()
	}
	await := func(goal func() bool) {
		t.Helper()
		end := time.Now().Add(time.Second * 10)
		for time.Now().Before(end) {
			frame()
			if goal() {
				return
			}
			time.Sleep(time.Millisecond * 24)
		}
		t.Fatalf("timeout %d %+v %q", u.db.Current, u.progress, u.toast)
	}
	u.play(rows, 0)
	u.pendingSeek = 7.5
	await(func() bool { return u.transition != nil && u.transition.audio.State().Primed })
	u.jump(7.8)
	if u.transition != nil {
		t.Fatal("seek left stale decoder")
	}
	await(func() bool {
		return u.progress.Mixing && u.transition != nil && u.transition.audio.State().Position > .12
	})
	link := u.transition
	u.toggle()
	frame()
	if !u.audio.State().Paused || !link.audio.State().Paused {
		t.Fatal("pause failed")
	}
	time.Sleep(90 * time.Millisecond)
	u.toggle()
	await(func() bool { return u.db.Current == 1 && u.progress.Playing && len(u.lines) == 3 })
	if u.audio != link.audio || u.transition != nil || u.progress.Position < 3 || u.progress.Position > 6 || len(u.db.Recent) != 2 || u.db.Recent[0].ID != "local-two" || u.lineAt(u.progress.Position) != 1 {
		t.Fatal("handoff", u.progress, u.lines, u.db.Recent)
	}
	t.Logf("system output muted, promoted at %.3fs with synced LRC", u.progress.Position)
	u.jump(13.7)
	await(func() bool { return !u.started })
	if u.db.Current != 1 {
		t.Fatal("wrapped without repeat")
	}
}
