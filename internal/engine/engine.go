// Package engine uses the configured AMDL command for all downloads. It never
// exports authentication material or forwards raw command output to the UI.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/YushangLu/AM-Hub/internal/model"
)

var tools struct {
	sync.RWMutex
	dir string
}

// Configure points at the directory containing the optional media tools.
func Configure(toolsDir string) {
	dir := ""
	if toolsDir != "" {
		dir, _ = filepath.Abs(toolsDir)
	}
	tools.Lock()
	tools.dir = dir
	tools.Unlock()
}

func toolsDir() string {
	tools.RLock()
	defer tools.RUnlock()
	if tools.dir != "" {
		return tools.dir
	}
	exe, _ := os.Executable()
	base := filepath.Dir(exe)
	if runtime.GOOS == "darwin" && filepath.Base(base) == "MacOS" {
		return filepath.Join(base, "..", "Resources", "tools")
	}
	return filepath.Join(base, "tools")
}

func program(name string) (string, error) {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	file := filepath.Join(toolsDir(), name)
	if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() {
		return file, nil
	}
	if path, err := exec.LookPath(name); err == nil && filepath.IsAbs(path) {
		return path, nil
	}
	return "", fmt.Errorf("未找到 %s，请放入 tools 文件夹或加入系统 PATH", name)
}

type source struct{ url, kind, region, id string }

var linkPath = regexp.MustCompile("^/([a-z]{2})/(song|album|playlist|artist|music-video)/(?:[^/]+/)?([a-zA-Z0-9._-]{1,160})/?$")
var digits = regexp.MustCompile("^[0-9]{1,24}$")

func parse(raw string) (source, error) {
	bad := errors.New("请使用 Apple Music 公开歌曲、专辑、歌单、艺人或 MV 链接")
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || len(raw) > 3000 || u.Scheme != "https" || !strings.EqualFold(u.Host, "music.apple.com") || u.User != nil {
		return source{}, bad
	}
	m := linkPath.FindStringSubmatch(u.Path)
	if m == nil {
		return source{}, bad
	}
	region, kind, id := m[1], m[2], m[3]
	if kind != "playlist" {
		id = strings.TrimPrefix(id, "id")
		if !digits.MatchString(id) {
			return source{}, bad
		}
	} else if !strings.HasPrefix(id, "pl.") || strings.Contains(id, "..") {
		return source{}, bad
	}
	// Use the compact catalog URL. Do not pass tracking or arbitrary parameters.
	clean := "https://music.apple.com/" + region + "/" + kind + "/" + id
	if kind == "album" {
		if i := u.Query().Get("i"); i != "" {
			if !digits.MatchString(i) {
				return source{}, bad
			}
			clean += "?i=" + i
			kind, id = "song", i
		}
	}
	return source{clean, kind, region, id}, nil
}

func songSource(t model.Track) (source, error) {
	if digits.MatchString(t.ID) && t.AlbumURL != "" {
		if a, e := parse(t.AlbumURL); e == nil && a.kind == "album" {
			return parse(a.url + "?i=" + t.ID)
		}
	}
	if t.URL != "" {
		if s, e := parse(t.URL); e == nil && s.kind == "song" && (!digits.MatchString(t.ID) || t.ID == s.id) {
			return s, nil
		}
	}
	if digits.MatchString(t.ID) {
		return parse("https://music.apple.com/" + strings.ToLower(t.Region) + "/song/" + t.ID)
	}
	return source{}, errors.New("歌曲缺少可用的公开链接")
}

func maxHz(p model.Settings) int {
	if p.Quality == "alac" {
		return 48000
	}
	if p.MaxHz <= 0 {
		return 192000
	}
	return p.MaxHz
}

type config map[string]any

func build(s source, p model.Settings) (config, []string, error) {
	if p.Port < 1024 || p.Port > 65535 {
		return nil, nil, errors.New("服务端口超出范围")
	}
	flags := []string{"-c", "config.yaml", "--json"}
	if s.kind == "artist" {
		flags = append(flags, "--all-album")
	}
	media := config{"alac-max": maxHz(p), "atmos-max": p.AtmosMax, "mv": config{"max": p.MVHeight, "audio-type": p.MVAudio}}
	if s.kind != "music-video" {
		switch p.Quality {
		case "alac", "hires":
			if !oneOf(maxHz(p), 48000, 96000, 192000) {
				return nil, nil, errors.New("不支持的 ALAC 采样率上限")
			}
			// Include ordinary lossless titles. The patched AMDL ranks sample rate,
			// then bit depth and can select 24/44.1 even when the ceiling is 192.
			media["get-m3u8-mode"] = "all"
		case "atmos":
			flags = append(flags, "--atmos")
		case "aac", "aac-lc", "aac-binaural", "aac-downmix":
			flags = append(flags, "--aac", "--aac-type", p.Quality)
		default:
			return nil, nil, errors.New("无效的下载音质")
		}
	}
	flags = append(flags, s.url)
	if !oneOf(p.Convert, "", "mp3", "flac", "wav") || !oneOf(p.LyricFormat, "lrc", "ttml") || !oneOf(p.LyricType, "lyrics", "syllable-lyrics") || !oneOf(p.Extra, "", "translation", "pronunciation") || !oneOf(p.MVAudio, "aac", "ac3", "atmos") || !oneOf(p.MVHeight, 1080, 2160) || !oneOf(p.AtmosMax, 2448, 2768) || !oneOf(p.CoverSize, 1000, 1500, 3000, 5000) {
		return nil, nil, errors.New("请检查高级媒体设置")
	}
	format := p.Convert
	if format == "" {
		format = "flac"
	}
	size := strconv.Itoa(p.CoverSize)
	paths := config{"alac": "./media", "aac": "./media", "atmos": "./media", "mv": "./media"}
	if s.kind == "song" {
		paths["artist-folder"] = ""
		paths["album-folder"] = "album"
		paths["song-file"] = "{SongId}"
	}
	c := config{
		"general": config{"language": "zh-Hans-CN", "storefront": s.region, "exit-on-error": true, "lite-server": endpoint(p.Port)},
		"media":   media, "paths": paths,
		"metadata": config{
			"lyrics":  config{"save-file": p.Tags, "embed": p.Tags, "format": p.LyricFormat, "type": p.LyricType, "extra": p.Extra},
			"artwork": config{"embed": p.Tags, "size": size + "x" + size, "save-animated": p.Motion},
		},
		"convert": config{"after-download": p.Convert != "", "format": format, "keep-original": true, "skip-lossy-to-lossless": true},
	}
	return c, flags, nil
}
func oneOf[T comparable](v T, items ...T) bool {
	for _, x := range items {
		if v == x {
			return true
		}
	}
	return false
}

// Restrict retained diagnostic data even for large discographies.
type output struct{ buf []byte }

func (o *output) Write(b []byte) (int, error) {
	const limit = 1 << 20
	n := len(b)
	if n > limit {
		b = b[n-limit:]
	}
	if extra := len(o.buf) + len(b) - limit; extra > 0 {
		discard := max(extra, len(o.buf)/2)
		o.buf = o.buf[:copy(o.buf, o.buf[discard:])]
	}
	o.buf = append(o.buf, b...)
	return n, nil
}
func diagnostic(log string) error {
	lower := strings.ToLower(log)
	for _, d := range []struct{ needle, msg string }{
		{"amdl_no_alac_in_range", "没有符合上限的 ALAC，未降为 AAC"},
		{"unavailable, trying to dl aac-lc", "此歌曲没有所选音轨，已跳过有损降级"},
		{"amdl_missing_", "该地区未找到此曲目或专辑"},
		{"load config failed", "AMDL 配置读取失败"},
		{"failed to get token", "曲库连接失败，请检查网络"},
		{"unauthorized", "下载服务授权失败，请检查订阅和地区"},
		{"too many requests", "请求频繁，请稍后重试"},
		{"timeout", "连接超时，请重试"},
		{"connection refused", "无法连接本机服务"},
		{"failed to get song response", "当前地区没有可用曲目"},
		{"failed to get album response", "当前地区没有可用专辑"},
		{"failed to extract", "无法读取音轨清单，请检查网络或曲库地区"},
		{"failed to run v4", "音频传输失败，请检查服务与订阅地区"},
		{"failed to dl aac-lc", "整曲授权或传输失败，请检查服务登录与订阅地区"},
		{"defragment failed", "媒体封装失败"},
		{"no space left", "目标磁盘剩余空间不足"},
		{"disk full", "目标磁盘剩余空间不足"},
	} {
		if strings.Contains(lower, d.needle) {
			return errors.New(d.msg)
		}
	}
	return errors.New("AMDL 未返回可用文件，请检查服务、订阅和地区")
}

func run(ctx context.Context, dir string, s source, p model.Settings) (string, error) {
	c, args, e := build(s, p)
	if e != nil {
		return "", e
	}
	binary, e := program("amdl")
	if e != nil {
		return "", e
	}
	if _, e = program("ffprobe"); e != nil {
		return "", e
	}
	if probe(ctx, p.Port) == "" {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("请先连接已登录的 wrapper-lite 服务")
	}
	raw, e := json.Marshal(c)
	if e != nil {
		return "", e
	}
	if e = os.WriteFile(filepath.Join(dir, "config.yaml"), raw, 0600); e != nil {
		return "", e
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+toolsDir()+string(os.PathListSeparator)+os.Getenv("PATH"))
	quiet(cmd)
	var report output
	cmd.Stdout = &report
	cmd.Stderr = &report
	cmd.WaitDelay = 3 * time.Second
	e = cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	log := string(report.buf)
	if strings.Contains(log, "Unavailable, trying to dl aac-lc") && p.Quality != "aac-lc" {
		return "", diagnostic(log)
	}
	if e != nil {
		var exit *exec.ExitError
		if !errors.As(e, &exit) {
			return "", errors.New("AMDL 启动失败，请检查可执行权限")
		}
		return log, diagnostic(log)
	}
	return log, nil
}
