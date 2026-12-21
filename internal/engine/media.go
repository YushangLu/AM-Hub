package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/YushangLu/AM-Hub/internal/model"
)

type stream struct {
	Codec       string `json:"codec_name"`
	Kind        string `json:"codec_type"`
	Rate        string `json:"sample_rate"`
	Bits        string `json:"bits_per_raw_sample"`
	Frames      string `json:"nb_read_frames"`
	Channels    int
	Duration    string
	Disposition struct {
		Cover int `json:"attached_pic"`
	}
}

type metadata struct {
	Streams []stream
	Format  struct {
		Duration string
		Tags     struct{ Title, Artist, Album string }
	}
}

func inspectFile(ctx context.Context, path string, t model.Track, p model.Settings, video bool) (model.Track, error) {
	binary, err := program("ffprobe")
	if err != nil {
		return t, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	options := []string{"-v", "error", "-protocol_whitelist", "file", "-show_entries", "stream=codec_type,codec_name,sample_rate,channels,bits_per_raw_sample,duration,nb_read_frames:stream_disposition=attached_pic:format=duration:format_tags=title,artist,album", "-of", "json", "-count_frames"}
	// Decode the whole song, including its tail. For videos an opening sample
	// suffices to verify both tracks without decoding an entire 4K film.
	if video {
		options = append(options, "-read_intervals", "%+3")
	} else {
		options = append(options, "-select_streams", "a:0")
	}
	cmd := exec.CommandContext(ctx, binary, append(options, path)...)
	quiet(cmd)
	var stderr, stdout output
	cmd.Stderr = &stderr
	cmd.Stdout = &stdout
	err = cmd.Run()
	if ctx.Err() != nil {
		return t, ctx.Err()
	}
	var info metadata
	if err != nil || len(stderr.buf) != 0 || json.Unmarshal(stdout.buf, &info) != nil {
		return t, errors.New("音频解码失败，未保存可能损坏的文件")
	}
	var a stream
	hasVideo := false
	for _, x := range info.Streams {
		n, _ := strconv.Atoi(x.Frames)
		if n < 1 {
			continue
		}
		if x.Kind == "audio" && a.Codec == "" {
			a = x
		}
		if x.Kind == "video" && x.Disposition.Cover == 0 {
			hasVideo = true
		}
	}
	if a.Codec == "" {
		return t, errors.New("未找到可解码的音频")
	}
	if video && !hasVideo {
		return t, errors.New("MV 缺少可播放的视频轨道")
	}
	hz, _ := strconv.Atoi(a.Rate)
	dur, _ := strconv.ParseFloat(a.Duration, 64)
	if dur <= 0 {
		dur, _ = strconv.ParseFloat(info.Format.Duration, 64)
	}
	if hz < 1 || dur <= 0 || math.IsNaN(dur) || math.IsInf(dur, 0) {
		return t, errors.New("采样率或时长无效")
	}
	if t.Seconds > 0 && math.Abs(dur-t.Seconds) > math.Max(3, t.Seconds*.03) {
		return t, errors.New("音频时长不符，未使用片段或不完整文件")
	}
	t.Quality = p.Quality
	label := strings.ToUpper(a.Codec)
	if video {
		t.Quality = "music-video"
		label = "MV · " + label
	} else {
		switch p.Quality {
		case "alac", "hires":
			if a.Codec != "alac" {
				return t, errors.New("返回的音频不是 ALAC，已拒绝有损降级")
			}
			if hz > maxHz(p) {
				return t, errors.New("ALAC 采样率超过所选上限")
			}
			t.Quality = "alac"
			if hz > 48000 {
				t.Quality = "hires"
			}
		case "atmos":
			if a.Codec != "eac3" {
				return t, errors.New("音频编码与全景声选项不符")
			}
			label = "E-AC-3"
		default:
			if a.Codec != "aac" {
				return t, errors.New("实际编码与 AAC 选项不符")
			}
		}
		if p.Quality != "atmos" && a.Channels != 2 {
			return t, errors.New("当前音轨不是双声道立体声")
		}
	}
	t.Seconds = dur
	t.Info = label + " · "
	if bits, e := strconv.Atoi(a.Bits); e == nil && bits > 0 {
		t.Info += fmt.Sprintf("%d 位 / ", bits)
	}
	t.Info += fmt.Sprintf("%g kHz", float64(hz)/1000)
	if a.Codec == "alac" && hz < maxHz(p) {
		t.Info += " · 自动适配"
	}
	tags := info.Format.Tags
	if t.Title == "" {
		t.Title = tags.Title
	}
	if t.Artist == "" {
		t.Artist = tags.Artist
	}
	if t.Album == "" {
		t.Album = tags.Album
	}
	if t.Title == "" {
		t.Title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	t.Path = path
	return t, nil
}

func filesUnder(root string) ([]string, error) {
	var paths []string
	e := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return errors.New("下载输出包含特殊文件，已停止保存")
		}
		paths = append(paths, path)
		return nil
	})
	return paths, e
}

func ext(path string) string { return strings.ToLower(filepath.Ext(path)) }
func animated(path string) bool {
	if ext(path) != ".mp4" {
		return false
	}
	name := strings.ToLower(filepath.Base(path))
	return strings.HasPrefix(name, "animated") || strings.HasPrefix(name, "artwork") || strings.HasPrefix(name, "cover")
}
func original(path string) bool {
	return !animated(path) && oneOf(ext(path), ".m4a", ".mp4", ".ec3", ".aac", ".m4v", ".m4p")
}

func single(paths []string, log string) (string, error) {
	var main string
	for _, path := range paths {
		if !original(path) {
			continue
		}
		if main != "" {
			return "", errors.New("单曲请求返回多条音轨，未保存")
		}
		main = path
	}
	if main == "" {
		return "", diagnostic(log)
	}
	return main, nil
}

var reserved = regexp.MustCompile("(?i)^(?:CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])(?:\\.|$)")

func safe(v string, n int) string {
	v = strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || strings.ContainsRune("<>:\"/\\|?*", c) {
			return '_'
		}
		return c
	}, v)
	v = strings.Trim(v, " .")
	for len(v) > n {
		r := []rune(v)
		v = string(r[:len(r)-1])
	}
	v = strings.Trim(v, " .")
	if v == "" {
		return "AM Hub"
	}
	if reserved.MatchString(v) {
		v = "_" + v
	}
	return v
}

func named(job model.Job, t model.Track) (dir, name string) {
	p := job.Settings
	dir = p.Folder
	sub := job.Group
	if sub == "" {
		switch p.Subdir {
		case "album":
			sub = t.Album
		case "artist":
			sub = t.Artist
		case "source":
			sub = "Apple Music"
		}
	}
	if sub != "" {
		dir = filepath.Join(dir, safe(sub, 108))
	}
	name = t.Title
	if t.Artist != "" {
		switch p.Naming {
		case "title":
			name += " - " + t.Artist
		case "name":
		default:
			name = t.Artist + " - " + name
		}
	}
	if job.Index > 0 {
		name = fmt.Sprintf("%02d %s", job.Index, name)
	}
	return dir, safe(name, 165)
}

// Stage on the destination volume. Prefer atomic hard links; on exFAT or
// network filesystems copy with O_EXCL, never replace someone else's file.
func createExclusive(src, dst string) error {
	if err := os.Link(src, dst); err == nil || os.IsExist(err) {
		return err
	}
	in, e := os.Open(src)
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if e != nil {
		return e
	}
	_, e = io.Copy(out, in)
	if closeErr := out.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		_ = os.Remove(dst)
	}
	return e
}
func saveSingle(ctx context.Context, job model.Job, t model.Track, files []string) (model.Track, error) {
	dir, stem := named(job, t)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return t, err
	}
	stat, err := os.Lstat(dir)
	if err != nil || !stat.IsDir() {
		return t, errors.New("请选择有效的本地下载目录")
	}
	// Save companion files under the same unique stem. Never publish the
	// main song unless all selected companion files were created successfully.
	type part struct{ src, suffix string }
	var parts []part
	seen := map[string]bool{ext(t.Path): true}
	for _, f := range files {
		if f == t.Path {
			continue
		}
		x := ext(f)
		if !oneOf(x, ".lrc", ".ttml", ".txt", ".jpg", ".jpeg", ".png", ".webp", ".flac", ".mp3", ".wav", ".mov", ".mp4") {
			continue
		}
		if seen[x] {
			continue
		}
		seen[x] = true
		parts = append(parts, part{f, x})
	}
	parts = append(parts, part{t.Path, ext(t.Path)})
	for i := 1; i <= 10000; i++ {
		name := stem
		if i > 1 {
			name += fmt.Sprintf(" (%d)", i)
		}
		var created []string
		var err error
		for _, p := range parts {
			target := filepath.Join(dir, name+p.suffix)
			if err = ctx.Err(); err != nil {
				break
			}
			if err = createExclusive(p.src, target); err != nil {
				break
			}
			created = append(created, target)
		}
		if err == nil {
			t.Path = created[len(created)-1]
			return t, nil
		}
		for _, f := range created {
			_ = os.Remove(f)
		}
		if !os.IsExist(err) {
			return t, err
		}
	}
	return t, errors.New("同名文件过多，请更改下载目录")
}

func saveCollection(ctx context.Context, job model.Job, s source, root string, paths []string, log string, progress func(string)) (model.Track, error) {
	var first model.Track
	count := 0
	for _, f := range paths {
		if !original(f) {
			continue
		}
		count++
		progress(fmt.Sprintf("校验第 %d 项", count))
		video := s.kind == "music-video" || ext(f) == ".mp4" || ext(f) == ".m4v"
		t, e := inspectFile(ctx, f, model.Track{}, job.Settings, video)
		if e != nil {
			return model.Track{}, e
		}
		if count == 1 {
			first = t
		}
	}
	if count == 0 {
		return first, diagnostic(log)
	}
	rel, e := filepath.Rel(root, first.Path)
	if e != nil || !filepath.IsLocal(rel) {
		return model.Track{}, errors.New("输出路径无效")
	}
	if e := ctx.Err(); e != nil {
		return model.Track{}, e
	}
	// Rename the whole validated collection into a newly reserved directory.
	folder, e := os.MkdirTemp(job.Settings.Folder, s.kind+"-"+safe(s.id, 48)+"-")
	if e != nil {
		return model.Track{}, e
	}
	target := filepath.Join(folder, "AMDL")
	if e = os.Rename(root, target); e != nil {
		_ = os.Remove(folder)
		return model.Track{}, e
	}
	first.Path = filepath.Join(target, rel)
	if count > 1 {
		first.Info = fmt.Sprintf("已保存 %d 项 · %s", count, first.Info)
	}
	if count == 1 {
		first.URL = s.url
		first.ID = s.id
	}
	return first, nil
}

func Download(ctx context.Context, job model.Job, progress func(string)) (model.Track, error) {
	var zero model.Track
	if progress == nil {
		progress = func(string) {}
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	p := job.Settings
	var s source
	var err error
	if job.Track.ID != "" {
		s, err = songSource(job.Track)
	} else {
		s, err = parse(job.URL)
	}
	if err != nil {
		return zero, err
	}
	if !filepath.IsAbs(p.Folder) {
		return zero, errors.New("请先选择下载文件夹")
	}
	if err = os.MkdirAll(p.Folder, 0755); err != nil {
		return zero, err
	}
	tmp, err := os.MkdirTemp(p.Folder, ".musicdl-")
	if err != nil {
		return zero, err
	}
	defer os.RemoveAll(tmp)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()
	progress("正在获取音轨")
	log, err := run(ctx, tmp, s, p)
	if err != nil {
		return zero, err
	}
	media := filepath.Join(tmp, "media")
	files, err := filesUnder(media)
	if os.IsNotExist(err) {
		return zero, diagnostic(log)
	}
	if err != nil {
		return zero, err
	}
	if s.kind != "song" {
		return saveCollection(ctx, job, s, media, files, log, progress)
	}
	path, err := single(files, log)
	if err != nil {
		return zero, err
	}
	progress("校验编码与时长")
	t := job.Track
	if t.ID == "" {
		t.ID = s.id
		t.URL = s.url
		t.Region = s.region
	}
	t, err = inspectFile(ctx, path, t, p, false)
	if err != nil {
		return zero, err
	}
	progress(t.Info)
	out, err := saveSingle(ctx, job, t, files)
	if err != nil {
		return zero, err
	}
	return out, nil
}
