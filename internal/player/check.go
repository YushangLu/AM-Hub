package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// CheckMedia verifies the installed tools through the same file probe and
// seek/decode path as normal playback. Never opens an audio device.
func CheckMedia() error {
	dir, err := os.MkdirTemp("", "amhub-media-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if !filepath.IsAbs(tool(name)) {
			return fmt.Errorf("missing bundled %s", name)
		}
		fmt.Println(name, tool(name))
	}
	run := func(args ...string) ([]byte, error) {
		c := exec.CommandContext(ctx, tool("ffmpeg"), args...)
		hide(c)
		b, e := c.CombinedOutput()
		if e != nil {
			return nil, fmt.Errorf("ffmpeg: %w: %s", e, b)
		}
		return b, nil
	}
	protocols, err := run("-hide_banner", "-protocols")
	if err != nil {
		return err
	}
	if !strings.Contains(string(protocols), "https") {
		return fmt.Errorf("missing HTTPS input")
	}
	const size = 44100 * 2
	wav := make([]byte, 44+size)
	copy(wav, "RIFF")
	copy(wav[8:], "WAVEfmt ")
	copy(wav[36:], "data")
	for k, v := range map[int]uint32{4: size + 36, 16: 16, 20: 1 | 1<<16, 24: 44100, 28: 88200, 32: 2 | 16<<16, 40: size} {
		binary.LittleEndian.PutUint32(wav[k:], v)
	}
	source := filepath.Join(dir, "test.wav")
	if err = os.WriteFile(source, wav, 0600); err != nil {
		return err
	}
	for _, codec := range []string{"aac", "alac"} {
		path := filepath.Join(dir, "音乐 "+codec+".m4a")
		if _, err = run("-v", "error", "-nostdin", "-i", source, "-c:a", codec, path); err != nil {
			return err
		}
		tr, e := Inspect(path)
		if e != nil {
			return e
		}
		if tr.Quality != codec || tr.Seconds < 0.95 || tr.Seconds > 1.1 {
			return fmt.Errorf("unexpected %s metadata: %s, %fs", codec, tr.Quality, tr.Seconds)
		}
		cmd := decoder(ctx, path, 0.5, false)
		var log bytes.Buffer
		cmd.Stderr = &log
		pcm, e := cmd.Output()
		if e != nil {
			return fmt.Errorf("%s decode: %w: %s", codec, e, log.String())
		}
		if len(pcm) < sampleRate*3 || len(pcm) > sampleRate*5 || string(pcm[:4]) != "RIFF" {
			return fmt.Errorf("unexpected %s seek result: %d bytes", codec, len(pcm))
		}
		fmt.Println(codec, "probe and seek OK")
	}
	return nil
}
