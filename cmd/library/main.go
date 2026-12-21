// The library endpoint runs inside AM Hub's own account guest alongside the
// playback service. Only a per-boot local capability crosses the serial line.
// The desktop can request library data, never Apple session material.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

var readRoute = regexp.MustCompile(`^/v1/me/(storefront|recommendations|recent/played/tracks|library/(recently-added|(?:songs|albums|artists|playlists|music-videos)(?:/[a-zA-Z0-9_-][a-zA-Z0-9_.-]{0,159}(?:/tracks|/albums)?)?))$`)
var writeRoute = regexp.MustCompile(`^/v1/me/library(?:/playlists(?:/[a-zA-Z0-9_-][a-zA-Z0-9_.-]{0,159}/tracks)?)?$`)

var removeRoute = regexp.MustCompile(`^/v1/me/library/playlists/p\.[a-zA-Z0-9_-]{1,140}/tracks$`)
var songID = regexp.MustCompile(`^i\.[a-zA-Z0-9_-]{1,140}$`)

func supported(r *http.Request) bool {
	p := r.URL.Path
	if r.URL.IsAbs() || r.URL.RawPath != "" || strings.Contains(p, "..") || r.Header.Get("Origin") != "" || len(r.URL.RawQuery) > 8192 {
		return false
	}
	// Permit only a single identified song in a specific playlist.
	// A missing identifier must never turn into a removal of the playlist.
	if r.Method == http.MethodDelete {
		q, err := url.ParseQuery(r.URL.RawQuery)
		return err == nil && removeRoute.MatchString(p) && r.ContentLength == 0 && len(q) == 2 &&
			len(q["ids[library-songs]"]) == 1 && songID.MatchString(q.Get("ids[library-songs]")) &&
			len(q["mode"]) == 1 && q.Get("mode") == "all"
	}
	if r.Method == "GET" && !readRoute.MatchString(p) || r.Method == "POST" && !writeRoute.MatchString(p) || r.Method != "GET" && r.Method != "POST" {
		return false
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return false
	}
	for k, v := range q {
		if len(v) != 1 {
			return false
		}
		switch k {
		case "limit", "offset", "l", "include", "ids[songs]", "ids[albums]", "ids[playlists]":
		default:
			return false
		}
	}
	return true
}

type handler struct {
	capability string
	upstream   *http.Client
	authorize  func(*http.Request) bool
}

func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !supported(r) || h.capability == "" || subtle.ConstantTimeCompare([]byte(h.capability), []byte(r.Header.Get("X-MusicDL-Session"))) != 1 {
		w.WriteHeader(403)
		return
	}
	var body []byte
	if r.Method == "POST" {
		var err error
		body, err = io.ReadAll(io.LimitReader(r.Body, 65537))
		if err != nil || len(body) > 65536 || len(body) > 0 && !json.Valid(body) {
			w.WriteHeader(400)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 16*time.Second)
	defer cancel()
	addr := &url.URL{Scheme: "https", Host: "api.music.apple.com", Path: r.URL.Path, RawQuery: r.URL.Query().Encode()}
	if r.Method == http.MethodDelete {
		addr.Host = "amp-api.music.apple.com"
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, addr.String(), bytes.NewReader(body))
	if err != nil {
		w.WriteHeader(400)
		return
	}
	req.Header.Set("Accept", "application/json")
	if r.Method == http.MethodDelete {
		req.Header.Set("Origin", "https://music.apple.com")
		req.Header.Set("Referer", "https://music.apple.com/")
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if !h.authorize(req) {
		w.WriteHeader(401)
		return
	}
	res, err := h.upstream.Do(req)
	if err != nil {
		w.WriteHeader(502)
		return
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		// Never forward redirects, headers or raw upstream diagnostics.
		if res.StatusCode < 400 {
			w.WriteHeader(502)
		} else {
			w.WriteHeader(res.StatusCode)
		}
		return
	}
	const max = 24 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil || len(data) > max || len(data) > 0 && !json.Valid(data) {
		w.WriteHeader(502)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(res.StatusCode)
	w.Write(data)
}

// The login service maintains its session in the guest's /data mount.
func authorize(req *http.Request) bool {
	value := func(name string) string {
		f, e := os.Open(name)
		if e != nil {
			return ""
		}
		defer f.Close()
		b, e := io.ReadAll(io.LimitReader(f, 16385))
		if e != nil || len(b) > 16384 {
			return ""
		}
		defer clear(b)
		return strings.TrimSpace(string(b))
	}
	dev, user := value("/data/DEV_TOKEN"), value("/data/MUSIC_TOKEN")
	if dev == "" || user == "" || strings.ContainsAny(dev+user, "\r\n") {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+dev)
	req.Header.Set("Music-User-Token", user)
	return true
}
func main() {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return
	}
	l, err := net.Listen("tcp4", ":12441")
	if err != nil {
		return
	}
	defer l.Close()
	cap := hex.EncodeToString(key)
	f, err := os.OpenFile("/dev/ttyS1", os.O_WRONLY, 0)
	if err != nil {
		return
	}
	_, err = f.WriteString("LIB1 " + cap + "\n")
	f.Close()
	if err != nil {
		return
	}
	c := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 10 * time.Second}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	server := http.Server{Handler: handler{cap, c, authorize}, ErrorLog: log.New(io.Discard, "", 0), ReadTimeout: 6 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 35 * time.Second, MaxHeaderBytes: 16384}
	_ = server.Serve(l)
}
