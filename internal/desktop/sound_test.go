package desktop

import (
	"github.com/YushangLu/AM-Hub/internal/player"
	"strings"
	"testing"
)

func TestPlaybackPreferences(t *testing.T) {
	dir := t.TempDir()
	u := newUI(dir, func() {})
	defer u.shutdown()
	u.readOnly = true
	if u.db.streamLimit() != 48000 || u.db.Exclusive {
		t.Fatal("defaults")
	}
	download := u.db.Preferences
	u.db.AutoMix = true
	for index, want := range []int{48000, 0, 48000, 96000, 192000} {
		u.soundActions()[index].fn()
		if got := u.db.streamLimit(); got != want || u.started || u.buffering {
			t.Fatal(index, got)
		}
	}
	u.soundActions()[len(streamOptions)].fn()
	if u.db.streamLimit() != -192000 {
		t.Fatal("strict")
	}
	u.soundActions()[1].fn()
	if u.db.LosslessOnly || u.db.streamLimit() != 0 {
		t.Fatal("explicit AAC")
	}
	u.soundActions()[len(streamOptions)].fn()
	if u.db.streamLimit() != -48000 {
		t.Fatal("strict after AAC")
	}
	if player.ExclusiveAvailable {
		u.soundActions()[len(streamOptions)+1].fn()
		u.soundActions()[0].fn()
		if !u.db.Exclusive || u.db.streamLimit() != -192000 {
			t.Fatal("exclusive auto")
		}
		u.toggleMix()
		if !u.db.AutoMix || u.drawer != "sound" {
			t.Fatal("suspended crossfade preference changed")
		}
	}
	if u.db.Preferences != download {
		t.Fatal("playback changed download settings")
	}
	if e := writeRecord(dir, u.db); e != nil {
		t.Fatal(e)
	}
	r, e := readRecord(dir)
	if e != nil || r.Exclusive != u.db.Exclusive || !r.LosslessOnly || r.streamLimit() != u.db.streamLimit() {
		t.Fatal("preferences lost")
	}
	song := T{ID: "123", URL: "https://music.apple.com/us/song/123"}
	local := song
	local.Path = "music.m4a"
	local.Quality = "aac"
	u.files[song.ID] = local
	if u.playable(song) != song || u.playable(local) != local {
		t.Fatal("strict playback precedence")
	}
	local.Quality = "alac"
	u.files[song.ID] = local
	if u.playable(song) != local {
		t.Fatal("missing matching local ALAC")
	}
}
func TestSoundLayoutAndPausedSwitch(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.readOnly = true
	u.db.AutoMix = true
	u.H = 560
	u.pop("sound")
	if rows := u.rowsHeight(u.soundActions()); rows > 560-181-18 {
		t.Fatalf("quality controls exceed compact panel: %d", rows)
	}
	// Change output with a queued, paused local track. No output is opened.
	u.db.Queue = []T{{ID: "local-sample", Path: "fixture.m4a", Seconds: 180}}
	u.db.Current = 0
	u.started = true
	if e := u.audio.Play("fixture.m4a", 31.5, 180); e != nil {
		t.Fatal(e)
	}
	u.audio.Pause()
	u.changeSound("192", true, true)
	if s := u.audio.State(); !s.Paused || s.Position != 31.5 || s.Playing {
		t.Fatal("lost paused position", s)
	}
	if !u.db.AutoMix {
		t.Fatal("lost mix preference")
	}
}

func TestSignalReport(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.started, u.streaming = true, true
	u.db.StreamMode = "192"
	u.progress.Signal = player.Signal{Codec: "ALAC", Rate: 44100, Bits: 24, OutputRate: 48000, Mode: "WASAPI 共享"}
	src, out, note := u.signalText()
	if !strings.Contains(src, "44.1") || strings.Contains(src, "192") || !strings.Contains(out, "48 kHz") || !strings.Contains(note, "重采样") || u.shortSignal() != "ALAC" {
		t.Fatal(src, out, note)
	}
	u.progress.Signal = player.Signal{Codec: "AAC-LC", Rate: 44100, OutputRate: 48000, Mode: "WASAPI 共享", Fallback: true, Notice: "设备正忙"}
	_, _, note = u.signalText()
	if !strings.Contains(note, "AAC") || !strings.Contains(note, "正忙") || u.shortSignal() != "AAC" {
		t.Fatal("fallback hidden")
	}
	u.progress.Signal = player.Signal{Codec: "ALAC", Rate: 96000, Bits: 24, OutputRate: 96000, OutputBits: 24, Mode: "WASAPI 独占", Exclusive: true}
	_, out, note = u.signalText()
	if !strings.Contains(out, "24 位") || !strings.Contains(note, "音量") || u.shortSignal() != "Hi-Res" {
		t.Fatal(out, note)
	}
}
