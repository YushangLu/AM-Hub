//go:build !windows

package dialog

import (
	"errors"
	"github.com/YushangLu/AM-Hub/internal/locale"
	"os/exec"
	"runtime"
)

func pick(directory bool) (string, error) {
	var cmd *exec.Cmd
	title := caption(directory)
	if runtime.GOOS == "darwin" {
		action := "file"
		if directory {
			action = "folder"
		}
		script := "try\nreturn POSIX path of (choose " + action + " with prompt \"" + title + "\")\non error number -128\nreturn \"\"\nend try"
		cmd = exec.Command("/usr/bin/osascript", "-e", script)
	} else if program, err := exec.LookPath("zenity"); err == nil {
		args := []string{"--file-selection", "--title=" + title}
		if directory {
			args = append(args, "--directory")
		} else {
			args = append(args, "--file-filter="+locale.Text("音频文件")+" | "+audioPatterns, "--file-filter="+locale.Text("全部文件")+" | *")
		}
		cmd = exec.Command(program, args...)
	} else if program, err := exec.LookPath("kdialog"); err == nil {
		args := []string{"--title", title}
		if directory {
			args = append(args, "--getexistingdirectory", ".")
		} else {
			args = append(args, "--getopenfilename", ".", audioPatterns+"|"+locale.Text("音频文件")+"\n*|"+locale.Text("全部文件"))
		}
		cmd = exec.Command(program, args...)
	} else {
		return "", errors.New("请选择路径，或安装 Zenity / KDialog")
	}
	data, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if runtime.GOOS != "darwin" && errors.As(err, &exit) && exit.ExitCode() == 1 && len(exit.Stderr) == 0 {
			return "", nil
		}
		return "", errors.New("无法打开系统文件选择器")
	}
	return pathFromOutput(string(data)), nil
}
