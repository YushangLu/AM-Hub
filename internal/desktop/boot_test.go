package desktop

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type bootStorefront struct{}

func (bootStorefront) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != "GET" || r.URL.Path != "/v1/me/storefront" {
		return nil, context.Canceled
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"us","type":"storefronts"}]}`)), Header: make(http.Header), Request: r}, nil
}
func TestBootPhases(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.connection.starting = true
	u.serviceBusy = true
	u.sessionSaved = true
	u.connection.checking = true
	if strings.Contains(u.accountCaption(), "已连接") {
		t.Fatal("premature sign-in")
	}
	if err := u.client.ConnectService(u.ctx, bootStorefront{}); err != nil {
		t.Fatal(err)
	}
	u.connection.checking = false
	if !strings.Contains(u.accountCaption(), "资料库已连接") || !strings.Contains(u.accountCaption(), "正在准备播放") {
		t.Fatal("library gated by playback")
	}
	u.probe()
	if u.probeSerial != 0 {
		t.Fatal("repeated startup probe")
	}
	_, actions := u.accountActions()
	if len(actions) == 0 || actions[0].title != "我的资料库" {
		t.Fatal("cannot open early library")
	}
	u.connection.starting = false
	u.serviceBusy = false
	u.portState = "US"
	if u.accountCaption() != "资料库、播放和下载已连接" {
		t.Fatal("missing full state")
	}
	u.resetBridge()
	if u.client.Signed() {
		t.Fatal("discarded bridge remained authenticated")
	}
}

func TestBootCancelChecks(t *testing.T) {
	u := newUI(t.TempDir(), func() {})
	defer u.shutdown()
	u.connection.starting = true
	u.serviceBusy = true
	started, cancel := context.WithCancel(u.ctx)
	defer cancel()
	u.connection.cancel = cancel
	u.checkLibrary()
	if !u.connection.checking || u.connection.verifyCancel == nil {
		t.Fatal("verification waited on playback")
	}
	u.resetBridge()
	if started.Err() != nil {
		t.Fatal("canceling library stopped the service")
	}
	select {
	case cb := <-u.pending:
		cb()
	case <-time.After(3 * time.Second):
		t.Fatal("stale verification hung")
	}
	if u.connection.issue != "" || u.connection.checking {
		t.Fatal("stale result affected retry")
	}
}
