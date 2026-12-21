// Package dialog opens only native desktop choosers.
package dialog

import (
	"errors"
	"github.com/YushangLu/AM-Hub/internal/locale"
	"os"
	"path/filepath"
	"strings"
)

// Pick waits for a local audio file or directory. Cancellation returns "", nil.
// Call it from a worker so the window can continue rendering while the OS owns focus.
func Pick(directory bool) (string, error) {
	path, err := pick(directory)
	if err != nil || path == "" {
		return "", err
	}
	return validate(path, directory)
}
func validate(path string, directory bool) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("请选择本地绝对路径")
	}
	item, err := os.Stat(path)
	if err != nil {
		return "", errors.New("所选位置不可用")
	}
	if directory {
		if !item.IsDir() {
			return "", errors.New("请选择一个目录")
		}
	} else if !item.Mode().IsRegular() {
		return "", errors.New("请选择音频文件")
	}
	return filepath.Clean(path), nil
}

const audioPatterns = "*.m4a *.mp3 *.flac *.wav *.aac *.opus *.ogg *.oga *.wma *.aif *.aiff *.alac *.mka *.ape *.wv *.ac3 *.ec3 *.mp4 *.m4v *.caf *.amr *.webm"

func caption(directory bool) string {
	if directory {
		return locale.Text("选择文件夹")
	}
	return locale.Text("选择音频文件")
}

func pathFromOutput(raw string) string {
	// Leave meaningful leading and trailing spaces alone.
	return strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r")
}
