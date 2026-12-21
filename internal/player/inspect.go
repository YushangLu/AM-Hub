package player

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/YushangLu/AM-Hub/internal/model"
)

type mediaTags struct {
	Title, Artist, Album, Track, Disc string
	AlbumArtist                       string `json:"album_artist"`
}
type mediaInfo struct {
	Streams []struct {
		Codec      string `json:"codec_name"`
		Rate       string `json:"sample_rate"`
		Bits       string `json:"bits_per_raw_sample"`
		SampleBits int    `json:"bits_per_sample"`
		BitRate    string `json:"bit_rate"`
		Duration   string
		Channels   int
		Tags       mediaTags
	}
	Format struct {
		Duration string
		Tags     mediaTags
	}
}

func first(fields ...string) string {
	for _, x := range fields {
		if s := strings.TrimSpace(x); s != "" && s != "N/A" {
			return s
		}
	}
	return ""
}
func number(raw string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(strings.SplitN(raw, "/", 2)[0]))
	return n
}

// Inspect reads only selected tags and the first audio stream. It never loads
// large picture packets or scans an entire library into memory.
func Inspect(path string) (model.Track, error) {
	var t model.Track
	abs, err := filepath.Abs(path)
	if err != nil {
		return t, errors.New("音频路径无效")
	}
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() {
		return t, errors.New("无法打开本地音频")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, tool("ffprobe"), "-v", "error", "-protocol_whitelist", "file", "-select_streams", "a:0",
		"-show_entries", "stream=codec_name,sample_rate,bits_per_raw_sample,bits_per_sample,bit_rate,channels,duration:format=duration:format_tags=title,artist,album_artist,album,track,disc:stream_tags=title,artist,album_artist,album,track,disc", "-of", "json", "-i", abs)
	hide(cmd)
	data, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return t, errors.New("找不到 ffprobe，请安装 FFmpeg")
	}
	if ctx.Err() != nil {
		return t, errors.New("读取音频超时")
	}
	var meta mediaInfo
	if err != nil || json.Unmarshal(data, &meta) != nil || len(meta.Streams) == 0 {
		return t, errors.New("未找到可用音轨")
	}
	a := meta.Streams[0]
	f, s := meta.Format.Tags, a.Tags
	rate, bits := number(a.Rate), number(a.Bits)
	if bits == 0 {
		bits = a.SampleBits
	}
	t.Path = abs
	key := abs
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	digest := sha256.Sum256([]byte(key))
	t.ID = fmt.Sprintf("local-%x", digest[:12])
	t.Title = first(f.Title, s.Title, strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs)))
	t.Artist = first(f.Artist, s.Artist, f.AlbumArtist, s.AlbumArtist, "未知艺人")
	t.Album = first(f.Album, s.Album)
	t.Number = number(first(f.Track, s.Track))
	t.Disc = number(first(f.Disc, s.Disc))
	t.Seconds, _ = strconv.ParseFloat(first(a.Duration, meta.Format.Duration), 64)
	if !finite(t.Seconds) || t.Seconds < 0 {
		t.Seconds = 0
	}
	t.Available = true
	t.Quality = a.Codec
	if a.Codec == "alac" && rate > 48000 {
		t.Quality = "hires"
	}
	if a.Codec == "eac3" {
		t.Quality = "atmos"
	}
	label := strings.ToUpper(a.Codec)
	if strings.HasPrefix(a.Codec, "pcm_") {
		label = "PCM"
	}
	details := []string{label}
	if bits > 0 {
		details = append(details, fmt.Sprintf("%d 位", bits))
	}
	if rate > 0 {
		details = append(details, fmt.Sprintf("%g kHz", float64(rate)/1000))
	}
	if a.Channels == 2 {
		details = append(details, "立体声")
	} else if a.Channels > 0 {
		details = append(details, fmt.Sprintf("%d 声道", a.Channels))
	}
	if bits == 0 && number(a.BitRate) > 0 {
		details = append(details, fmt.Sprintf("%d kbps", (number(a.BitRate)+500)/1000))
	}
	t.Info = strings.Join(details, " · ")
	return t, nil
}
