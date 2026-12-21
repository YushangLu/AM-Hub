//go:build !windows

package player

import "os/exec"

func hide(cmd *exec.Cmd) {}
