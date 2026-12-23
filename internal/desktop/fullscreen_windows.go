package desktop

import (
	"unsafe"

	"gioui.org/app"
	"golang.org/x/sys/windows"
)

// Windows work areas exclude the taskbar. Use the actual monitor rectangle
// and let the shell handle z-order when the user switches to another app.
type windowPlacement struct {
	length, flags, show    uint32
	minX, minY, maxX, maxY int32
	normal                 windows.Rect
}
type monitorInfo struct {
	size         uint32
	screen, work windows.Rect
	flags        uint32
}
type nativeWindow struct {
	hwnd           uintptr
	placement      windowPlacement
	style, exStyle uintptr
}

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	getPlacement     = user32.NewProc("GetWindowPlacement")
	setPlacement     = user32.NewProc("SetWindowPlacement")
	getStyle         = user32.NewProc("GetWindowLongW")
	setStyle         = user32.NewProc("SetWindowLongW")
	monitorForWindow = user32.NewProc("MonitorFromWindow")
	monitorDetails   = user32.NewProc("GetMonitorInfoW")
	positionWindow   = user32.NewProc("SetWindowPos")
	showWindow       = user32.NewProc("ShowWindow")
)

const (
	styleIndex    = ^uintptr(15) // GWL_STYLE
	exStyleIndex  = ^uintptr(19) // GWL_EXSTYLE
	windowFrame   = 0x00cf0000   // WS_OVERLAPPEDWINDOW
	extendedFrame = 0x00020301   // static, client, window and dialog edges
	frameChanged  = 0x0020
)

func (n *nativeWindow) view(e app.ViewEvent) {
	if v, ok := e.(app.Win32ViewEvent); ok {
		n.hwnd = v.HWND
	}
}

func (n *nativeWindow) monitor() (windows.Rect, bool) {
	mon, _, _ := monitorForWindow.Call(n.hwnd, 2) // MONITOR_DEFAULTTONEAREST
	var info monitorInfo
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, _ := monitorDetails.Call(mon, uintptr(unsafe.Pointer(&info)))
	return info.screen, ok != 0
}

func (n *nativeWindow) enter(w *app.Window) bool {
	if n.hwnd == 0 {
		return false
	}
	entered := false
	w.Run(func() {
		r, ok := n.monitor()
		if !ok {
			return
		}
		n.placement = windowPlacement{length: uint32(unsafe.Sizeof(n.placement))}
		if v, _, _ := getPlacement.Call(n.hwnd, uintptr(unsafe.Pointer(&n.placement))); v == 0 {
			return
		}
		n.style, _, _ = getStyle.Call(n.hwnd, styleIndex)
		n.exStyle, _, _ = getStyle.Call(n.hwnd, exStyleIndex)
		if n.style == 0 {
			return
		}
		if n.placement.show == 3 {
			showWindow.Call(n.hwnd, 9)
		} // SW_RESTORE before removing the frame.
		style, _, _ := getStyle.Call(n.hwnd, styleIndex)
		setStyle.Call(n.hwnd, styleIndex, style&^windowFrame|0x80000000) // WS_POPUP
		setStyle.Call(n.hwnd, exStyleIndex, n.exStyle&^extendedFrame)
		success, _, _ := positionWindow.Call(n.hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), frameChanged|0x0040|0x0200)
		entered = success != 0
		if !entered {
			n.restore()
		}
	})
	return entered
}

func (n *nativeWindow) restore() {
	setStyle.Call(n.hwnd, styleIndex, n.style)
	setStyle.Call(n.hwnd, exStyleIndex, n.exStyle)
	// WINDOWPLACEMENT uses workspace coordinates and also remembers the
	// unmaximized rectangle. Do not reconstruct it from logical pixels.
	setPlacement.Call(n.hwnd, uintptr(unsafe.Pointer(&n.placement)))
	positionWindow.Call(n.hwnd, 0, 0, 0, 0, 0, frameChanged|0x0017) // preserve position, size, z-order and focus
}

func (n *nativeWindow) leave(w *app.Window) {
	if n.hwnd != 0 {
		w.Run(n.restore)
	}
}
