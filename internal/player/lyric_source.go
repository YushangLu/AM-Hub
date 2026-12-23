package player

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/YushangLu/AM-Hub/internal/model"
)

type LyricOptions struct {
	Dir              string
	Port             int
	Offline, Refresh bool
}

type LyricResult struct {
	Lines        []Line
	Source, Path string
	Synced       bool
}

func Lyrics(ctx context.Context, t model.Track) ([]Line, error) {
	return LyricsWithPolicy(ctx, t, true)
}
func LyricsWithPolicy(ctx context.Context, t model.Track, online bool) ([]Line, error) {
	result, err := LoadLyrics(ctx, t, LyricOptions{Offline: !online})
	return result.Lines, err
}

func cacheFile(dir string, t model.Track) string {
	if dir == "" {
		return ""
	}
	id := t.ID
	if id == "" {
		id = t.Path
	}
	key := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%.1f", id, t.Artist, t.Title, t.Album, t.Seconds)
	hash := sha256.Sum256([]byte(key))
	return filepath.Join(dir, "lyrics", fmt.Sprintf("%x.lrc", hash[:16]))
}

// LoadLyrics uses only explicit user settings. Local sidecars win over cached
// or online results, with synced lyrics preferred over plain lyrics at each step.
func LoadLyrics(ctx context.Context, t model.Track, opt LyricOptions) (LyricResult, error) {
	return loadLyrics(ctx, t, opt, "https://lrclib.net/api")
}

func loadLyrics(ctx context.Context, t model.Track, opt LyricOptions, base string) (LyricResult, error) {
	var best LyricResult
	if err := ctx.Err(); err != nil {
		return best, err
	}
	cache := cacheFile(opt.Dir, t)
	consider := func(rows []Line, source, path string) bool {
		if len(rows) == 0 || ctx.Err() != nil {
			return false
		}
		timed := rows[0].At >= 0
		if timed || len(best.Lines) == 0 {
			best = LyricResult{Lines: rows, Source: source, Path: path, Synced: timed}
		}
		return timed
	}
	save := func() LyricResult {
		if cache != "" && best.Synced && best.Path == "" && ctx.Err() == nil {
			if saveCache(cache, best.Lines) == nil {
				best.Path = cache
			}
		}
		return best
	}
	if t.Path != "" {
		stem := strings.TrimSuffix(t.Path, filepath.Ext(t.Path))
		for _, ext := range []string{".lrc", ".LRC", ".ttml", ".TTML", ".txt", ".TXT"} {
			path := stem + ext
			source := "本地文本"
			switch strings.ToLower(ext) {
			case ".lrc":
				source = "本地 LRC"
			case ".ttml":
				source = "本地 TTML"
				path = ""
			default:
				path = ""
			}
			if consider(sidecar(stem+ext), source, path) {
				return save(), nil
			}
		}
	}
	if cache != "" && consider(sidecar(cache), "歌词缓存", cache) && (!opt.Refresh || opt.Offline) {
		return best, nil
	}
	if !opt.Offline {
		if opt.Port >= 1024 && opt.Port <= 65535 && adamID.MatchString(t.ID) {
			if consider(wrapperLines(ctx, opt.Port, t.ID), "Apple Music", "") {
				return save(), nil
			}
		}
		if t.Title != "" && t.Artist != "" && t.Artist != "未知艺人" {
			if consider(publicLines(ctx, base, t), "LRCLIB", "") {
				return save(), nil
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return LyricResult{}, err
	}
	if len(best.Lines) > 0 {
		return best, nil
	}
	return best, errors.New("暂无歌词")
}

var adamID = regexp.MustCompile("^[0-9]{1,24}$")

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

var publicLRC = &http.Client{CheckRedirect: noRedirect}
var localLRC = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: noRedirect}

func queryLyrics(ctx context.Context, c *http.Client, target string, q url.Values, to any) bool {
	ctx, cancel := context.WithTimeout(ctx, 3300*time.Millisecond)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, target+"?"+q.Encode(), nil)
	if e != nil {
		return false
	}
	req.Header.Set("User-Agent", "AM-Hub/1.0")
	r, e := c.Do(req)
	if e != nil {
		return false
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return false
	}
	return json.NewDecoder(io.LimitReader(r.Body, maxLyrics)).Decode(to) == nil
}

func wrapperLines(ctx context.Context, port int, id string) []Line {
	var result struct {
		Code *int
		Data struct {
			Code   int
			AdamID json.RawMessage
			Lyrics string
		}
	}
	q := url.Values{"adamId": {id}, "language": {"zh-Hans-CN"}, "syllable": {"0"}}
	if !queryLyrics(ctx, localLRC, fmt.Sprintf("http://127.0.0.1:%d/lyrics", port), q, &result) || result.Code == nil || *result.Code != 0 || result.Data.Code != 0 {
		return nil
	}
	if v := strings.Trim(string(result.Data.AdamID), "\""); v != "" && v != id {
		return nil
	}
	raw := strings.TrimSpace(strings.TrimPrefix(result.Data.Lyrics, "\ufeff"))
	if strings.HasPrefix(raw, "<") {
		return parseTTML(raw)
	}
	return parseLRC(raw)
}

type lyricCandidate struct {
	TrackName, ArtistName, AlbumName string
	Duration                         float64
	SyncedLyrics, PlainLyrics        string
	Instrumental                     bool
}

func canon(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsNumber(r) || unicode.IsLetter(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// Only remove a trailing feature credit. Removing an entire suffix after
// "feat." can accidentally strip the recording's version, e.g. "(Live)".
var feature = regexp.MustCompile("(?i)(?:[（(\\[]\\s*|\\s+)(?:feat\\.?|ft\\.?|featuring)\\s+[^\\]）)（(\\[–—-]+[\\]）)]?$")

func mainCredit(s string) string { return strings.TrimSpace(feature.ReplaceAllString(s, "")) }

// Filter search matches conservatively. Keep version labels like Live,
// Acoustic and Remix. A similar runtime by itself is insufficient.
func (v lyricCandidate) score(t model.Track, exact bool) float64 {
	title, artist := canon(t.Title), canon(t.Artist)
	a, b := canon(v.TrackName), canon(v.ArtistName)
	if exact && a == "" {
		a = title
	}
	if exact && b == "" {
		b = artist
	}
	if a == "" || b == "" {
		return -1
	}
	album := t.Album != "" && canon(t.Album) == canon(v.AlbumName)
	score := 10.0
	if title != a || artist != b {
		if canon(mainCredit(v.TrackName)) != canon(mainCredit(t.Title)) || canon(mainCredit(v.ArtistName)) != canon(mainCredit(t.Artist)) {
			return -1
		}
		if !album {
			return -1
		}
		score -= 3
	}
	if t.Seconds > 0 && v.Duration > 0 {
		d := math.Abs(v.Duration - t.Seconds)
		if d > 2.5 {
			return -1
		}
		score -= d
	} else if !exact && (!album || score < 10) {
		return -1
	}
	if album {
		score += 2
	}
	return score
}

func (v lyricCandidate) lines() []Line {
	if l := parseLRC(v.SyncedLyrics); len(l) > 0 {
		return l
	}
	if v.Instrumental {
		return []Line{{At: -1, Text: "纯音乐"}}
	}
	return parseLRC(v.PlainLyrics)
}
func publicLines(ctx context.Context, base string, t model.Track) []Line {
	q := url.Values{"track_name": {t.Title}, "artist_name": {t.Artist}}
	if t.Album != "" {
		q.Set("album_name", t.Album)
	}
	if t.Seconds > 0 {
		q.Set("duration", strconv.Itoa(int(t.Seconds+.5)))
	}
	var exact lyricCandidate
	var fallback []Line
	if queryLyrics(ctx, publicLRC, base+"/get", q, &exact) && exact.score(t, true) >= 0 {
		fallback = exact.lines()
		if len(fallback) > 0 && (fallback[0].At >= 0 || exact.Instrumental) {
			return fallback
		}
	}
	if ctx.Err() != nil {
		return fallback
	}
	var options []lyricCandidate
	search := url.Values{"track_name": {mainCredit(t.Title)}, "artist_name": {mainCredit(t.Artist)}}
	if !queryLyrics(ctx, publicLRC, base+"/search", search, &options) {
		return fallback
	}
	best := -1.
	for _, v := range options {
		if ctx.Err() != nil {
			return nil
		}
		score := v.score(t, false)
		if score <= best {
			continue
		}
		rows := v.lines()
		if len(rows) == 0 {
			continue
		}
		if rows[0].At < 0 {
			if len(fallback) == 0 {
				fallback = rows
			}
			continue
		}
		best = score
		fallback = rows
	}
	return fallback
}

func encodeLRC(rows []Line) ([]byte, error) {
	var b strings.Builder
	clean := strings.NewReplacer("\r", " ", "\n", " ")
	for _, l := range rows {
		if !finite(l.At) || l.At < 0 || l.At >= 600000 {
			continue
		}
		line := strings.TrimSpace(clean.Replace(l.Text))
		if line == "" {
			continue
		}
		ms := int64(math.Round(l.At * 1000))
		if len(l.Cues) > 0 {
			rs := []rune(line)
			var marked strings.Builder
			last := 0
			for _, c := range l.Cues {
				if c.Rune < last || c.Rune > len(rs) || !finite(c.At) || c.At < 0 || c.At >= 600000 {
					continue
				}
				marked.WriteString(string(rs[last:c.Rune]))
				m := int64(math.Round(c.At * 1000))
				fmt.Fprintf(&marked, "<%02d:%02d.%03d>", m/60000, m/1000%60, m%1000)
				last = c.Rune
			}
			marked.WriteString(string(rs[last:]))
			line = marked.String()
		}
		fmt.Fprintf(&b, "[%02d:%02d.%03d]%s\n", ms/60000, ms/1000%60, ms%1000, line)
		if b.Len() > maxLyrics {
			return nil, errors.New("歌词文件过大")
		}
	}
	if b.Len() == 0 {
		return nil, errors.New("没有带时间轴的歌词")
	}
	return []byte(b.String()), nil
}

func saveCache(path string, rows []Line) error {
	data, e := encodeLRC(rows)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".lrc-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

var reservedLRC = regexp.MustCompile("(?i)^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])(?:\\.|$)")

// ExportLyrics writes a new UTF-8 file. Never overwrite the user's own LRC.
func ExportLyrics(dir string, t model.Track, lines []Line) (string, error) {
	data, err := encodeLRC(lines)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("请选择导出文件夹")
	}
	stem := t.Title
	if t.Artist != "" && t.Artist != "未知艺人" {
		stem = t.Artist + " - " + stem
	}
	if t.Path != "" {
		name := filepath.Base(t.Path)
		stem = strings.TrimSuffix(name, filepath.Ext(name))
	}
	stem = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune("<>:\"/\\|?*", r) {
			return '_'
		}
		return r
	}, stem)
	for len(stem) > 166 {
		_, width := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-width]
	}
	stem = strings.Trim(stem, " .")
	if stem == "" {
		stem = "歌词"
	}
	if reservedLRC.MatchString(stem) {
		stem = "_" + stem
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	for i := 1; i <= 10000; i++ {
		name := stem
		if i > 1 {
			name += fmt.Sprintf(" (%d)", i)
		}
		path := filepath.Join(dir, name+".lrc")
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if os.IsExist(e) {
			continue
		}
		if e != nil {
			return "", e
		}
		_, e = f.Write(data)
		if closeErr := f.Close(); e == nil {
			e = closeErr
		}
		if e != nil {
			os.Remove(path)
			return "", e
		}
		return path, nil
	}
	return "", errors.New("同名歌词文件过多")
}
