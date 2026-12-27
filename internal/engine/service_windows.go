//go:build windows

package engine

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func quiet(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} }

type blob struct {
	size uint32
	ptr  *byte
}

// Only the current Windows user can unlock a saved service session. No password or two-factor
// code is saved in preferences. Only the guest mounts the session disk.
func protect(data []byte, decrypt bool) ([]byte, error) {
	if len(data) == 0 || len(data) > 80<<20 {
		return nil, errors.New("无效的本地服务会话")
	}
	entropy := []byte("MusicDL/1/wrapper-lite")
	input := blob{uint32(len(data)), &data[0]}
	salt := blob{uint32(len(entropy)), &entropy[0]}
	var output blob
	name := "CryptProtectData"
	if decrypt {
		name = "CryptUnprotectData"
	}
	dll := syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "crypt32.dll"))
	proc := dll.NewProc(name)
	if err := proc.Find(); err != nil {
		return nil, err
	}
	ok, _, e := proc.Call(uintptr(unsafe.Pointer(&input)), 0, uintptr(unsafe.Pointer(&salt)), 0, 0, 1, uintptr(unsafe.Pointer(&output)))
	runtime.KeepAlive(data)
	runtime.KeepAlive(entropy)
	if ok == 0 {
		return nil, e
	}
	defer syscall.LocalFree(syscall.Handle(unsafe.Pointer(output.ptr)))
	result := unsafe.Slice(output.ptr, output.size)
	defer clear(result)
	return bytes.Clone(result), nil
}

const diskSize = 64 << 20

func copyImage(path, dest string, encrypted bool) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	var src io.Reader = f
	if encrypted {
		data, e := io.ReadAll(io.LimitReader(f, 80<<20))
		if e != nil {
			return e
		}
		packed, e := protect(data, true)
		if e != nil {
			return e
		}
		defer clear(packed)
		decompressed, e := zlib.NewReader(bytes.NewReader(packed))
		if e != nil {
			return e
		}
		defer decompressed.Close()
		src = decompressed
	}
	d, e := os.OpenFile(dest, os.O_WRONLY|os.O_EXCL|os.O_CREATE, 0600)
	if e != nil {
		return e
	}
	n, e := io.Copy(d, io.LimitReader(src, diskSize+1))
	ec := d.Close()
	if e != nil || ec != nil || n != diskSize {
		return errors.New("服务会话磁盘损坏")
	}
	return nil
}
func sealImage(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	var b bytes.Buffer
	w, e := zlib.NewWriterLevel(&b, 2)
	if e != nil {
		return nil, e
	}
	n, e := io.Copy(w, io.LimitReader(f, diskSize+1))
	ec := w.Close()
	defer clear(b.Bytes())
	if e != nil || ec != nil || n != diskSize {
		return nil, errors.New("服务登录未保存")
	}
	return protect(b.Bytes(), false)
}

func guestCmd(ctx context.Context, folder string, port int, login bool, libraryPort int) *exec.Cmd {
	title, boot, display, serial := "AM Hub - wrapper-lite", "", "none", "null"
	// The bundled Linux kernel has virtio-net built in. The emulated e1000
	// negotiates its link for seconds *after* the guest signals readiness,
	// causing the initial storefront request to stall in port forwarding.
	nic := "user,model=virtio-net-pci"
	legacy := os.Getenv("AMHUB_COMPAT_VM") == "1"
	if legacy {
		nic = "user,model=e1000"
	}
	drive := "file=disk.img,format=raw,if=virtio"
	if login {
		title += " sign in"
		boot = " mdl_login=1"
		serial = "stdio"
	} else {
		nic += fmt.Sprintf(",hostfwd=tcp:127.0.0.1:%d-:12340,hostfwd=tcp:127.0.0.1:%d-:12441", port, libraryPort)
		drive += ",snapshot=on"
	}
	g := guest()
	// Try Windows Hypervisor Platform first. QEMU selects the next backend
	// if WHPX cannot initialize. Keep the same CPU model and disks for
	// login and playback, and allow TCG on older or nested Windows hosts.
	accel := []string{"-accel", "tcg"}
	if !legacy && windows.NewLazySystemDLL("WinHvPlatform.dll").NewProc("WHvGetCapability").Find() == nil {
		accel = []string{"-accel", "whpx", "-accel", "tcg"}
	}
	args := []string{
		"-L", filepath.Join(g, "bin"), "-name", title, "-cpu", "max", "-m", "512", "-smp", "2",
		"-kernel", filepath.Join(g, "vmlinuz-lite-qemu"),
		"-initrd", filepath.Join(g, "lite-initramfs.cpio.gz"),
		"-append", "console=ttyS0 quiet net.ifnames=0 biosdevname=0 rdinit=/musicdl-account" + boot,
		"-monitor", "none", "-vga", "none", "-no-reboot", "-display", display,
		"-serial", serial, "-nic", nic, "-drive", drive,
	}
	args = append(accel, args...)
	if login {
		args = append(args, "-serial", "file:stage")
	} else {
		args = append(args, "-serial", "file:library.ready")
	}
	cmd := exec.CommandContext(ctx, filepath.Join(g, "bin", "qemu-system-x86_64.exe"), args...)
	cmd.Dir = folder
	quiet(cmd)
	for _, key := range []string{"SYSTEMROOT", "WINDIR", "PATH", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "PROGRAMDATA", "COMSPEC", "SYSTEMDRIVE"} {
		if val := os.Getenv(key); val != "" {
			cmd.Env = append(cmd.Env, key+"="+val)
		}
	}
	cmd.Env = append(cmd.Env, "TEMP="+folder, "TMP="+folder)
	return cmd
}

// Close the VM with its owning process even after a forced desktop exit.
func ownGuest(cmd *exec.Cmd) (func(), error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	release := func() { windows.CloseHandle(job) }
	var cfg windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	cfg.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&cfg)), uint32(unsafe.Sizeof(cfg))); err != nil {
		release()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		release()
		return nil, err
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, proc)
		windows.CloseHandle(proc)
	}
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		release()
		return nil, err
	}
	return release, nil
}

func guestLogin(ctx context.Context, folder string, port int, prompt LoginPrompt, progress func(string)) error {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Minute)
	defer cancel()
	// Fail promptly if an outdated guest never produces the expected prompt.
	bootCtx, bootCancel := context.WithCancel(ctx)
	defer bootCancel()
	timeout := time.AfterFunc(75*time.Second, bootCancel)
	defer timeout.Stop()
	cmd := guestCmd(bootCtx, folder, port, true, 0)
	input, err := cmd.StdinPipe()
	if err != nil {
		return errLoginPipe
	}
	defer input.Close()
	output, err := cmd.StdoutPipe()
	if err != nil {
		return errLoginPipe
	}
	defer output.Close()
	// Neither console output nor stderr may be forwarded to logs.
	release, err := ownGuest(cmd)
	if err != nil {
		return errors.New("无法启动本机登录服务")
	}
	defer release()
	err = loginDialogue(ctx, output, input, func(ctx context.Context, k LoginField) ([]byte, error) {
		if k == Account {
			timeout.Stop()
		}
		return prompt(ctx, k)
	}, progress)
	if err != nil {
		cancel()
	}
	exit := cmd.Wait()
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	status, e := os.ReadFile(filepath.Join(folder, "stage"))
	if exit != nil || e != nil || strings.TrimSpace(string(status)) != "SUCCESS" {
		return errors.New("未能登录，请检查账号、密码或验证码后重试")
	}
	return nil
}

func (s *Service) serve(ctx context.Context, port int, prompt LoginPrompt, ready func(), progress func(string), libraryReady func()) error {
	login := prompt != nil
	if !vacant(port) {
		return errors.New("此端口已被占用，请检查服务状态")
	}
	if err := os.MkdirAll(s.base, 0700); err != nil {
		return errors.New("无法建立服务临时目录")
	}
	temp, err := os.MkdirTemp(s.base, "vm-")
	if err != nil {
		return errors.New("无法建立临时会话")
	}
	defer os.RemoveAll(temp)
	disk := filepath.Join(temp, "disk.img")
	var packed []byte
	if login {
		if err = copyImage(filepath.Join(guest(), "data.img"), disk, false); err != nil {
			return errors.New("无法建立独立登录磁盘")
		}
		if err = guestLogin(ctx, temp, port, prompt, progress); err != nil {
			return err
		}
		progress("已完成登录，正在连接播放服务…")
		packed, err = sealImage(disk)
		if err != nil {
			return errors.New("无法加密保存登录，请检查当前 Windows 账户权限")
		}
	} else {
		if err := copyImage(s.seal(), disk, true); err != nil {
			if os.IsNotExist(err) {
				return errors.New("请先登录播放与下载服务")
			}
			return errors.New("登录已失效，请重新登录播放与下载服务")
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !vacant(port) {
		return errors.New("服务端口被占用")
	}
	child, stop := context.WithCancel(ctx)
	defer stop()
	libraryPort, err := reserveLibraryPort(port)
	if err != nil {
		return errors.New("无法分配资料库连接")
	}
	cmd := guestCmd(child, temp, port, false, libraryPort)
	release, err := ownGuest(cmd)
	if err != nil {
		return errors.New("本机服务启动失败，请检查组件完整性")
	}
	defer release()
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	defer func() { stop(); <-done }()
	// Avoid probing the forwarded port while Linux is still starting.
	// A fresh sign-in has just generated credentials; don't interrupt it
	// for the shorter saved-session recovery deadline.
	limit := time.NewTimer(bootLimit(login, false))
	defer limit.Stop()
	var link *libraryTransport
	tick := time.NewTicker(60 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			return errors.New("播放服务意外退出，请检查端口与运行环境")
		case <-limit.C:
			if link == nil {
				return errors.New("本机资料库启动超时")
			}
			return errors.New("播放服务启动超时，请检查网络后重试")
		case <-tick.C:
			if link == nil {
				link, err = libraryLink(child, temp, libraryPort)
				if err != nil {
					continue
				}
				limit.Reset(bootLimit(login, true))
				tick.Reset(200 * time.Millisecond)
				if !login {
					s.mu.Lock()
					s.library = link
					s.mu.Unlock()
					libraryReady()
				}
			}
			region := probe(ctx, port)
			if region == "" {
				continue
			}
			select {
			case <-done:
				return errors.New("服务启动失败")
			default:
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if login {
				staging := filepath.Join(temp, "new-session")
				if os.WriteFile(staging, packed, 0600) != nil || os.Rename(staging, s.seal()) != nil {
					return errors.New("无法保存本机服务会话，请检查目录权限")
				}
			}
			s.mu.Lock()
			s.library = link
			s.region = region
			s.mu.Unlock()
			tick.Stop()
			limit.Stop()
			ready()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-done:
				return errors.New("播放服务已退出")
			}
		}
	}
}
