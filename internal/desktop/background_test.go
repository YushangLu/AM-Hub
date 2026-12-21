package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/io/event"
)

// No frames or window invalidations. Reaching the end via Seek uses exactly
// the same Ended state as natural EOF, without opening an audio device.
func TestQueueWithoutFrames(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.db.OfflineLyrics = true
	file := filepath.Join(u.dir, "silent.wav")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	u.db.Queue = []T{{ID: "a"}, {ID: "b", Path: file, Cover: "embedded:b", Seconds: 1}}
	u.db.Current = 0
	u.started = true
	if err := u.audio.Play(file, 1, 1); err != nil {
		t.Fatal(err)
	}
	// Queue a seek ahead of the next track's asynchronous open callback.
	u.post(func() {
		u.post(func() {
			u.pendingSeek = 1
		})
	})
	u.runEvents(func() event.Event {
		time.Sleep(950 * time.Millisecond)
		return app.DestroyEvent{}
	}, func(event.Event) {})
	if u.frame != 0 || u.started || u.buffering || u.db.Current != 1 || u.toast != "" || u.playSeq != 2 {
		t.Fatalf("queue stalled or repeated: current=%d started=%v buffering=%v seq=%d toast=%q", u.db.Current, u.started, u.buffering, u.playSeq, u.toast)
	}
	u.save()
	record, err := readRecord(u.dir)
	if err != nil || record.Current != 1 {
		t.Fatalf("queue position not saved: %d %v", record.Current, err)
	}
}

func TestMutedQueueWithoutFrames(t *testing.T) {
	if os.Getenv("MUSICDL_TEST_OUTPUT") != "1" {
		t.Skip("optional muted device test")
	}
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.db.OfflineLyrics = true
	u.db.Volume = 0
	u.audio.SetVolume(0)
	path := filepath.Join(u.dir, "silence.wav")
	cmd := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo", "-t", "0.7", path)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	var tracks []T
	for _, id := range []string{"local-a", "local-b", "local-c"} {
		tracks = append(tracks, T{ID: id, Title: id, Path: path, Seconds: .7, Cover: "embedded:" + id})
	}
	u.play(tracks, 0)
	u.runEvents(func() event.Event {
		time.Sleep(5 * time.Second)
		return app.DestroyEvent{}
	}, func(event.Event) {})
	if u.frame != 0 || u.started || u.buffering || u.db.Current != 2 || len(u.db.Recent) != 3 || u.toast != "" {
		t.Fatalf("current=%d recent=%d status=%+v message=%s", u.db.Current, len(u.db.Recent), u.progress, u.toast)
	}
}
