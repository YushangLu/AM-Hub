//go:build !windows

package locale

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
)

var systemChinese = sync.OnceValue(func() bool {
	if runtime.GOOS == "darwin" {
		if value, err := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
			return strings.HasPrefix(strings.TrimLeft(strings.ToLower(string(value)), "( \n\t\r\""), "zh")
		}
	}
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return strings.HasPrefix(strings.ToLower(v), "zh")
		}
	}
	return false
})
