//go:build !windows

package player

import "io"

const ExclusiveAvailable = false

func surroundLayout() uint32 { return 0 }

func openOutput(r io.Reader, rate int, exclusive bool, f *Signal) (output, error) {
	f.Mode = "系统共享"
	f.OutputRate = rate
	return speaker(r)
}
