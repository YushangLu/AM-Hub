//go:build !windows

package engine

import (
	"context"
	"errors"
	"os/exec"
)

func quiet(*exec.Cmd) {}
func (*Service) serve(context.Context, int, LoginPrompt, func(), func(string), func()) error {
	return errors.New("请连接本机已登录的 wrapper-lite")
}
