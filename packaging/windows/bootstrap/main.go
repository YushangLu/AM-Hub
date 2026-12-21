// AM Hub single-file setup bootstrap.
//
// Inno Setup creates its working directory in %TEMP% before installing any
// files. The outer executable has a requireAdministrator manifest, chooses a
// writable temporary directory itself, and passes that directory to the
// embedded, administrator-level AM Hub installation wizard through TEMP/TMP.
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

//go:embed assets/AMHub-Inno-Inner.exe
var embeddedSetup []byte

var (
	user32       = syscall.NewLazyDLL("user32.dll")
	messageBoxW  = user32.NewProc("MessageBoxW")
	errorDetails []string
)

func messageBox(title, text string, flags uintptr) {
	textPtr, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	_, _, _ = messageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(textPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		flags,
	)
}

func main() {
	os.Exit(run())
}

func run() int {
	if len(embeddedSetup) == 0 {
		messageBox("AM Hub 安装程序", "安装器内部载荷缺失，请重新获取完整安装包。", 0x10)
		return 1
	}
	cwd, _ := os.Getwd()
	exePath, err := os.Executable()
	if err != nil {
		messageBox("AM Hub 安装程序", "无法确定安装程序的位置："+err.Error(), 0x10)
		return 1
	}
	exeDir := filepath.Dir(exePath)

	var roots []string
	seen := map[string]bool{}
	addRoot := func(path string) {
		if path == "" {
			return
		}
		path, err := filepath.Abs(path)
		if err != nil {
			return
		}
		key := strings.ToLower(filepath.Clean(path))
		if !seen[key] {
			seen[key] = true
			roots = append(roots, path)
		}
	}
	addRoot(os.Getenv("AMHUB_SETUP_TEMP"))
	addRoot(filepath.Join(exeDir, ".amhub-setup-temp"))
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		addRoot(filepath.Join(local, "AM Hub", "SetupTemp"))
	}
	if programData := os.Getenv("ProgramData"); programData != "" {
		addRoot(filepath.Join(programData, "AM Hub", "SetupTemp"))
	}
	addRoot(filepath.Join(os.Getenv("TEMP"), "AMHub-SetupTemp"))

	for _, root := range roots {
		workDir, inner, err := extractInner(root)
		if err != nil {
			errorDetails = append(errorDetails, root+": "+err.Error())
			continue
		}
		exitCode, launchErr := launchInner(inner, workDir, cwd)
		_ = os.RemoveAll(workDir)
		_ = os.Remove(root)
		if launchErr != nil {
			messageBox("AM Hub 安装程序",
				"无法启动 AM Hub 安装向导。\r\n\r\n"+launchErr.Error()+
					"\r\n\r\n安装程序位置："+inner, 0x10)
			return 1
		}
		// The normal Inno Setup wizard is the user interface. Keep its exit
		// code without displaying a second dialog after cancellation.
		return exitCode
	}

	detail := strings.Join(errorDetails, "\r\n")
	if len(detail) > 1200 {
		detail = detail[:1200] + "…"
	}
	messageBox("AM Hub 安装程序",
		"安装程序无法准备自己的临时目录。\r\n\r\n"+
			"请重新下载安装程序，或把它放到普通可写文件夹后重试。\r\n\r\n"+
			"技术详情：\r\n"+detail, 0x10)
	return 1
}

func extractInner(root string) (string, string, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", "", err
	}
	workDir, err := os.MkdirTemp(root, "run-")
	if err != nil {
		return "", "", err
	}
	inner := filepath.Join(workDir, "AMHub-Setup.exe")
	file, err := os.OpenFile(inner, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		_ = os.RemoveAll(workDir)
		return "", "", err
	}
	n, writeErr := file.Write(embeddedSetup)
	syncErr := file.Sync()
	closeErr := file.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil || n != len(embeddedSetup) {
		_ = os.RemoveAll(workDir)
		if writeErr != nil {
			return "", "", writeErr
		}
		if syncErr != nil {
			return "", "", syncErr
		}
		if closeErr != nil {
			return "", "", closeErr
		}
		return "", "", fmt.Errorf("写入安装载荷不完整（%d/%d 字节）", n, len(embeddedSetup))
	}
	return workDir, inner, nil
}

func launchInner(inner, workDir, cwd string) (int, error) {
	cmd := exec.Command(inner, os.Args[1:]...)
	if cwd != "" {
		cmd.Dir = cwd
	}
	env := make([]string, 0, len(os.Environ())+4)
	for _, item := range os.Environ() {
		name := strings.ToUpper(strings.SplitN(item, "=", 2)[0])
		if name == "TEMP" || name == "TMP" || name == "TMPDIR" {
			continue
		}
		env = append(env, item)
	}
	env = append(env, "TEMP="+workDir, "TMP="+workDir, "TMPDIR="+workDir)
	cmd.Env = env

	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code := exitErr.ExitCode()
		if code < 0 {
			code = 1
		}
		return code, nil
	}
	return 1, err
}
