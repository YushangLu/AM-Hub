package desktop

import "testing"

func TestFreshInstallMediaActions(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.serviceInstalled = false
	t1 := T{URL: "https://music.apple.com/us/song/example/123", Available: true, Title: "Example"}
	u.menuTrack = t1
	u.drawer = "playhelp"
	_, list := u.accountActions()
	if len(list) != 2 || list[0].title != "在 Apple Music 中播放" || list[1].title != "试听片段" {
		t.Fatal("unexpected clean-install playback menu", list)
	}
	u.closePop()
	u.requestDownload([]T{t1}, "", "")
	if len(u.db.Jobs) != 0 || u.drawer != "confirm" || u.confirmAction == nil {
		t.Fatal("must offer offline listening without queueing a paused download")
	}
	u.closePop()
	u.serviceInstalled = true
	u.requestDownload([]T{t1}, "", "")
	if len(u.db.Jobs) != 1 {
		t.Fatal("existing setup lost its download queue")
	}
}
