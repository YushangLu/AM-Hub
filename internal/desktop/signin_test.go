package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCleanAccountMenus(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	if u.client.Signed() || u.sessionSaved || len(u.db.Queue) != 0 || len(u.db.Local) != 0 {
		t.Fatal("unexpected startup data")
	}
	check := func(name string, expected ...string) []action {
		t.Helper()
		u.drawer = name
		_, actions := u.actions()
		titles := []string{}
		for _, a := range actions {
			titles = append(titles, a.title)
		}
		if strings.Join(titles, "|") != strings.Join(expected, "|") {
			t.Fatalf("%s got %v", name, titles)
		}
		return actions
	}
	check("import", "导入音频文件", "扫描音乐文件夹")
	u.serviceInstalled = false
	check("account", "在浏览器打开 Apple Music", "连接云端资料库需要本机登录服务。", "连接设置")
	if u.accountCaption() != "未连接本机服务" {
		t.Fatal("missing service should not suggest another sign-in method")
	}
	u.serviceInstalled = true
	rows := check("account", "登录 Apple Music", "连接设置")
	rows[0].fn()
	if u.drawer != "signin" || u.login == nil || u.client.Signed() || u.svc.Running() {
		t.Fatal("login requires an explicit in-app submit")
	}
	u.backPop()
	check("playhelp", "登录后播放", "Apple Music 账户")
	check("service", "本机端口 12340", "设置服务端口", "刷新状态", "Apple Music 账户")
	u.sessionSaved = true
	if u.canRestore() {
		t.Fatal("must opt in before automatic startup")
	}
	u.db.AccountEnabled = true
	if !u.canRestore() {
		t.Fatal("saved account requires another sign-in")
	}
	check("account", "连接 Apple Music", "重新登录", "退出登录", "连接设置")
	check("playhelp", "连接并播放", "Apple Music 账户")
	u.portState = "US"
	check("playhelp", "重试播放", "Apple Music 账户")
}
func TestAccountRestartAndLogout(t *testing.T) {
	root := t.TempDir()
	r := newRecord()
	r.AccountEnabled = true
	if err := writeRecord(root, r); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "wrapper")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "session.dpapi"), []byte("placeholder"), 0600); err != nil {
		t.Fatal(err)
	}
	u := newUI(root, func() {})
	defer u.shutdown()
	u.serviceInstalled = true
	if !u.canRestore() {
		t.Fatal("saved opt-in not recognized")
	}
	u.connection.starting = true
	u.serviceBusy = true
	u.navigate("cloud:playlists", "")
	if !u.screen.Loading || u.screen.Error != "" {
		t.Fatal("cloud request failed while restoring")
	}
	u.connection.starting = false
	u.serviceBusy = false
	u.screen = screen{Key: "charts"}
	u.disconnect(true, nil)
	deadline := time.After(4 * time.Second)
	for u.serviceBusy {
		select {
		case fn := <-u.pending:
			fn()
		case <-deadline:
			t.Fatal("logout timeout")
		}
	}
	if u.sessionSaved || u.canRestore() || u.db.AccountEnabled || u.client.Signed() || u.svc.HasSession() {
		t.Fatal("account retained after logout")
	}
}
