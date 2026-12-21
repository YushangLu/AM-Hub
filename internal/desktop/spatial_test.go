package desktop

import (
	"github.com/YushangLu/AM-Hub/internal/player"
	"strings"
	"testing"
)

func TestAtmosPreference(t *testing.T) {
	dir := t.TempDir()
	u := newUI(dir, func() {})
	defer u.shutdown()
	u.readOnly = true
	u.db.LosslessOnly = true
	download := u.db.Preferences
	u.soundActions()[5].fn()
	if u.db.soundTitle() != "Dolby Atmos" || !u.db.streamPreference().Atmos || u.db.LosslessOnly || u.db.Preferences != download {
		t.Fatal("streaming selection")
	}
	if err := writeRecord(dir, u.db); err != nil {
		t.Fatal(err)
	}
	r, e := readRecord(dir)
	if e != nil || !r.streamPreference().Atmos || r.LosslessOnly || r.Preferences != download {
		t.Fatal("selection lost")
	}
	track := T{ID: "123", URL: "https://music.apple.com/us/song/123"}
	file := track
	file.Path = "track.m4a"
	file.Quality = "alac"
	u.files[track.ID] = file
	if u.playable(track) != file {
		t.Fatal("offline local copy unavailable")
	}
	u.portState = "us"
	if u.playable(track) != track || u.playable(file) != file {
		t.Fatal("Atmos vs explicit local file")
	}
	u.soundActions()[len(streamOptions)].fn()
	if u.db.StreamMode != "alac" || u.db.streamPreference().Atmos || u.db.streamPreference().Ceiling != -48000 {
		t.Fatal("strict ALAC after Atmos")
	}
}
func TestAtmosSignal(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.started, u.streaming = true, true
	u.db.StreamMode = "atmos"
	u.progress.Signal = player.Signal{Codec: "E-AC-3", Rate: 48000, Kbps: 768, Atmos: true, Channels: 2, Mode: "WASAPI 共享", OutputRate: 48000}
	src, out, note := u.signalText()
	if src != "Dolby Atmos · 768 kbps · 48 kHz" || !strings.Contains(out, "立体声缩混") || !strings.Contains(note, "JOC") || u.shortSignal() != "Atmos" || u.caption(T{}) != "Dolby Atmos · 48 kHz" {
		t.Fatal(src, out, note)
	}
	u.progress.Signal.Channels = 6
	_, out, _ = u.signalText()
	if !strings.Contains(out, "5.1 声道") {
		t.Fatal(out)
	}
	for _, codec := range []string{"ALAC", "AAC-LC"} {
		u.progress.Signal = player.Signal{Codec: codec, Rate: 44100, AtmosFallback: true, Fallback: true, Mode: "WASAPI 共享", OutputRate: 48000}
		src, _, note = u.signalText()
		if !strings.HasPrefix(src, codec) || u.shortSignal() == "Atmos" || !strings.Contains(note, "已改播 "+codec) {
			t.Fatal(src, note)
		}
	}
}
