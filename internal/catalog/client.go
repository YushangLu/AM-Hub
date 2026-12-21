// Package catalog provides a non-UI Apple Music catalog and library client.
package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/YushangLu/AM-Hub/internal/locale"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	apiBase  = "https://amp-api.music.apple.com"
	appleWeb = "https://music.apple.com"
)

var (
	errNotFound     = errors.New("当前地区找不到这项内容")
	countryRE       = regexp.MustCompile(`^[a-z]{2}$`)
	catalogID       = regexp.MustCompile(`^[0-9]+$`)
	safeID          = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,159}$`)
	manifestRE      = regexp.MustCompile(`/assets/index[~-][a-zA-Z0-9._~-]+\.js`)
	publicRE        = regexp.MustCompile(`["'](eyJ[A-Za-z0-9_-]+\.eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+)["']`)
	errBadRequest   = errors.New("Apple Music 请求失败（HTTP 400）")
	ErrRateLimited  = errors.New("请求过于频繁，请稍后再试")
	ErrUnauthorized = errors.New("Apple Music 未授权，请检查账号、地区和授权有效期")
	ErrSignIn       = errors.New("请先授权 Apple Music 资料库")
)

type Client struct {
	http      *http.Client
	appMu     sync.Mutex
	publicKey string
	until     time.Time
	mu        sync.RWMutex
	auth      session
	epoch     uint64
}

type session struct {
	storefront string
	library    http.RoundTripper
}

func New() *Client {
	return &Client{http: &http.Client{Timeout: 18 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
func (c *Client) current() (session, uint64) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.auth, c.epoch
}
func (s session) signed() bool { return s.library != nil }
func (c *Client) Signed() bool { s, _ := c.current(); return s.signed() }

// Verify the private storefront through a new session before publishing it.
func (c *Client) ConnectService(ctx context.Context, rt http.RoundTripper) error {
	if rt == nil {
		return ErrSignIn
	}
	_, version := c.current()
	temp := &Client{http: c.http, auth: session{library: rt}}
	region, e := temp.region(ctx, "auto", true)
	if e != nil {
		return e
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if version != c.epoch || ctx.Err() != nil {
		return context.Canceled
	}
	c.auth = session{library: rt, storefront: region}
	c.epoch++
	return nil
}
func (c *Client) Logout() { c.mu.Lock(); defer c.mu.Unlock(); c.auth = session{}; c.epoch++ }

func (c *Client) do(req *http.Request) ([]byte, error) {
	return c.send(req, nil)
}
func (c *Client) send(req *http.Request, transport http.RoundTripper) ([]byte, error) {
	h := c.http
	if transport != nil {
		isolated := *h
		isolated.Transport = transport
		h = &isolated
	}
	if req.URL.Host == "music.apple.com" && req.Header.Get("Authorization") == "" {
		isolated := *h
		isolated.CheckRedirect = func(to *http.Request, via []*http.Request) error {
			if len(via) > 4 || to.URL.Scheme != "https" || to.URL.Host != "music.apple.com" || to.URL.User != nil {
				return http.ErrUseLastResponse
			}
			return nil
		}
		h = &isolated
	}
	resp, err := h.Do(req)
	if err != nil {
		if e := req.Context().Err(); e != nil {
			return nil, e
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, errors.New("连接 Apple Music 超时")
		}
		return nil, errors.New("Apple Music 连接失败，请检查网络")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 400:
		return nil, errBadRequest
	case 401, 403:
		return nil, ErrUnauthorized
	case 404:
		return nil, errNotFound
	case 429:
		return nil, ErrRateLimited
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Apple Music 请求失败（HTTP %d）", resp.StatusCode)
	}
	const max = 24 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil || len(body) > max {
		return nil, errors.New("未收到完整曲库数据")
	}
	return body, nil
}

// Use the existing AM Hub public catalog adapter for anonymous requests.
// This client deliberately has no cookie jar or access to a browser profile.
func (c *Client) public(ctx context.Context) (string, error) {
	c.appMu.Lock()
	defer c.appMu.Unlock()
	if time.Now().Before(c.until) {
		return c.publicKey, nil
	}
	get := func(path string) ([]byte, error) {
		r, e := http.NewRequestWithContext(ctx, "GET", appleWeb+path, nil)
		if e != nil {
			return nil, e
		}
		r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/137.0.0.0 Safari/537.36")
		return c.do(r)
	}
	data, e := get("/us/new?l=en-US")
	if e != nil {
		return "", e
	}
	index := manifestRE.Find(data)
	if len(index) == 0 {
		return "", errors.New("Apple Music 公开曲库暂不可用")
	}
	data, e = get(string(index))
	if e != nil {
		return "", e
	}
	m := publicRE.FindSubmatch(data)
	if m == nil {
		return "", errors.New("Apple Music 公开曲库暂不可用")
	}
	c.publicKey = string(m[1])
	c.until = time.Now().Add(15 * time.Minute)
	return c.publicKey, nil
}

func (c *Client) call(ctx context.Context, method, path string, args url.Values, payload any, to any) error {
	return c.callVersion(ctx, method, path, args, payload, to, nil)
}
func (c *Client) callVersion(ctx context.Context, method, path string, args url.Values, payload any, to any, required *uint64) error {
	userPath := strings.HasPrefix(path, "/v1/me/")
	publicPage := method == http.MethodGet && editorialPath.MatchString(path)
	if (!userPath && !publicPage && !strings.HasPrefix(path, "/v1/catalog/")) || strings.Contains(path, "..") || strings.ContainsAny(path, "?#%\\") {
		return errors.New("曲库路径无效")
	}
	s, version := c.current()
	if userPath && (!s.signed() || required != nil && version != *required) {
		return ErrSignIn
	}
	var body io.Reader
	if payload != nil {
		buf, e := json.Marshal(payload)
		if e != nil {
			return e
		}
		body = bytes.NewReader(buf)
	}
	address := apiBase + path
	if userPath {
		address = "https://api.music.apple.com" + path
	}
	if len(args) > 0 {
		address += "?" + args.Encode()
	}
	r, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return errors.New("曲库请求无效")
	}
	r.Header.Set("Accept", "application/json")
	var transport http.RoundTripper
	if userPath {
		if _, latest := c.current(); latest != version {
			return ErrSignIn
		}
		// Only the connected local service handles private library requests.
		transport = s.library
	} else {
		key, err := c.public(ctx)
		if err != nil {
			return err
		}
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("Origin", appleWeb)
		r.Header.Set("Referer", appleWeb+"/")
	}
	if payload != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	data, err := c.send(r, transport)
	if err != nil {
		return err
	}
	if userPath {
		if _, latest := c.current(); latest != version {
			return ErrSignIn
		}
	}
	if to == nil {
		return nil
	}
	if err := json.Unmarshal(data, to); err != nil {
		return errors.New("Apple Music 返回的数据格式不受支持")
	}
	return nil
}

func (c *Client) read(ctx context.Context, path string, args url.Values) (response, error) {
	if args == nil {
		args = make(url.Values)
	}
	if args.Get("l") == "" {
		args.Set("l", locale.Catalog())
	}
	var out response
	err := c.call(ctx, "GET", path, args, nil, &out)
	if err == nil && len(out.Errors) > 0 {
		err = errors.New("Apple Music 暂未提供该内容")
	}
	return out, err
}

func (c *Client) region(ctx context.Context, wanted string, private bool) (string, error) {
	wanted = strings.ToLower(strings.TrimSpace(wanted))
	if wanted != "" && wanted != "auto" && !countryRE.MatchString(wanted) {
		return "", errors.New("曲库地区无效")
	}
	if !private && countryRE.MatchString(wanted) {
		return wanted, nil
	}
	s, ver := c.current()
	if !s.signed() {
		if private {
			return "", ErrSignIn
		}
		return "us", nil
	}
	if s.storefront != "" {
		return s.storefront, nil
	}
	var result response
	e := c.call(ctx, "GET", "/v1/me/storefront", nil, nil, &result)
	if e != nil || len(result.Data) == 0 || !countryRE.MatchString(result.Data[0].ID) {
		if !private {
			return "us", nil
		}
		if e != nil {
			return "", e
		}
		return "", errors.New("未能获取资料库地区")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if ver != c.epoch {
		return "", ErrSignIn
	}
	c.auth.storefront = result.Data[0].ID
	return c.auth.storefront, nil
}
