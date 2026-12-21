//go:build windows

package dialog

import (
	"fmt"
	"github.com/YushangLu/AM-Hub/internal/locale"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	ole32                    = syscall.NewLazyDLL("ole32.dll")
	user32                   = syscall.NewLazyDLL("user32.dll")
	coInitializeEx           = ole32.NewProc("CoInitializeEx")
	coUninitialize           = ole32.NewProc("CoUninitialize")
	coCreateInstance         = ole32.NewProc("CoCreateInstance")
	coTaskMemFree            = ole32.NewProc("CoTaskMemFree")
	getForegroundWindow      = user32.NewProc("GetForegroundWindow")
	getWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	clsidFileOpenDialog      = syscall.GUID{Data1: 0xdc1c5a9c, Data2: 0xe88a, Data3: 0x4dde, Data4: [8]byte{0xa5, 0xa1, 0x60, 0xf8, 0x2a, 0x20, 0xae, 0xf7}}
	iidFileOpenDialog        = syscall.GUID{Data1: 0xd57c7288, Data2: 0xd4ad, Data3: 0x4768, Data4: [8]byte{0xbe, 0x02, 0x9d, 0x96, 0x95, 0x32, 0xd9, 0x60}}
)

// The VTable prefix shared by IFileDialog and IFileOpenDialog.
type dialogVT struct {
	queryInterface, addRef, release, show, setFileTypes, setFileTypeIndex, getFileTypeIndex, advise, unadvise, setOptions, getOptions              uintptr
	setDefaultFolder, setFolder, getFolder, getCurrentSelection, setFileName, getFileName, setTitle, setOkButtonLabel, setFileNameLabel, getResult uintptr
}
type shellItemVT struct{ queryInterface, addRef, release, bindToHandler, getParent, getDisplayName uintptr }
type iDialog struct{ vt *dialogVT }
type shellItem struct{ vt *shellItemVT }
type spec struct{ label, pattern *uint16 }

func text16(s string) *uint16 { v, _ := syscall.UTF16PtrFromString(s); return v }
func fail(hr uintptr) error {
	return fmt.Errorf("系统选择器不可用（0x%08X）", uint32(hr))
}
func pick(directory bool) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const coinitApartmentThreaded = 2
	hr, _, _ := coInitializeEx.Call(0, coinitApartmentThreaded)
	if int32(hr) < 0 {
		return "", fail(hr)
	}
	defer coUninitialize.Call()
	var dlg *iDialog
	hr, _, _ = coCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0, 1, uintptr(unsafe.Pointer(&iidFileOpenDialog)), uintptr(unsafe.Pointer(&dlg)))
	if int32(hr) < 0 || dlg == nil {
		return "", fail(hr)
	}
	d := uintptr(unsafe.Pointer(dlg))
	defer syscall.SyscallN(dlg.vt.release, d)
	const (
		fosPickFolders     = 0x20
		fosForceFileSystem = 0x40
		fosPathMustExist   = 0x800
		fosFileMustExist   = 0x1000
		fosDontAddToRecent = 0x2000000
		sigdnFileSysPath   = 0x80058000
		cancelled          = 0x800704c7
	)
	flags := uintptr(fosPathMustExist | fosForceFileSystem | fosDontAddToRecent)
	if directory {
		flags |= fosPickFolders
	} else {
		flags |= fosFileMustExist
		specs := [2]spec{{text16(locale.Text("音频文件")), text16(strings.ReplaceAll(audioPatterns, " ", ";"))}, {text16(locale.Text("全部文件")), text16("*.*")}}
		hr, _, _ = syscall.SyscallN(dlg.vt.setFileTypes, d, 2, uintptr(unsafe.Pointer(&specs[0])))
		runtime.KeepAlive(specs)
		if int32(hr) < 0 {
			return "", fail(hr)
		}
	}
	hr, _, _ = syscall.SyscallN(dlg.vt.setOptions, d, flags)
	if int32(hr) < 0 {
		return "", fail(hr)
	}
	title := text16(caption(directory))
	syscall.SyscallN(dlg.vt.setTitle, d, uintptr(unsafe.Pointer(title)))
	runtime.KeepAlive(title)
	owner, _, _ := getForegroundWindow.Call()
	var pid uint32
	getWindowThreadProcessID.Call(owner, uintptr(unsafe.Pointer(&pid)))
	if pid != uint32(syscall.Getpid()) {
		owner = 0
	}
	hr, _, _ = syscall.SyscallN(dlg.vt.show, d, owner)
	if uint32(hr) == cancelled {
		return "", nil
	}
	if int32(hr) < 0 {
		return "", fail(hr)
	}
	var result *shellItem
	hr, _, _ = syscall.SyscallN(dlg.vt.getResult, d, uintptr(unsafe.Pointer(&result)))
	if int32(hr) < 0 || result == nil {
		return "", fail(hr)
	}
	r := uintptr(unsafe.Pointer(result))
	defer syscall.SyscallN(result.vt.release, r)
	var name *uint16
	hr, _, _ = syscall.SyscallN(result.vt.getDisplayName, r, sigdnFileSysPath, uintptr(unsafe.Pointer(&name)))
	if int32(hr) < 0 || name == nil {
		return "", fail(hr)
	}
	defer coTaskMemFree.Call(uintptr(unsafe.Pointer(name)))
	n := 0
	for n < 32768 && *(*uint16)(unsafe.Add(unsafe.Pointer(name), 2*n)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(name, n)), nil
}
