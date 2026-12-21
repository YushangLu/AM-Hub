package player

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"time"
)

func Artwork(ctx context.Context, path string) ([]byte, error) {
	return artwork(ctx, path, false)
}

// OriginalArtwork extracts the attached picture bitstream without transcoding.
func OriginalArtwork(ctx context.Context, path string) ([]byte, error) {
	return artwork(ctx, path, true)
}
func artwork(ctx context.Context, path string, original bool) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	args := []string{"-nostdin", "-v", "error", "-protocol_whitelist", "file", "-i", path, "-map", "0:v:0", "-frames:v", "1"}
	limit := int64(2 << 20)
	if original {
		args = append(args, "-c:v", "copy")
		limit = 32 << 20
	} else {
		args = append(args, "-vf", "scale=480:480:force_original_aspect_ratio=decrease", "-c:v", "mjpeg")
	}
	cmd := exec.CommandContext(ctx, tool("ffmpeg"), append(args, "-f", "image2pipe", "pipe:1")...)
	hide(cmd)
	rd, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	data, e := io.ReadAll(io.LimitReader(rd, limit+1))
	rd.Close()
	err = cmd.Wait()
	if err != nil || e != nil || len(data) == 0 || int64(len(data)) > limit {
		return nil, errors.New("未内嵌封面")
	}
	return data, nil
}
