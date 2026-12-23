package desktop

import (
	"fmt"
	"image"
	"runtime/debug"
	"syscall"
	"time"
	"unsafe"

	"gioui.org/app"
	"gioui.org/gpu"
	"gioui.org/op"
	"golang.org/x/sys/windows"
)

// Keep Gio's GPU renderer and own the swap chain so that DXGI can discard
// retired driver allocations after a resize or a large scene change. Resizing
// a window, opening the player and fading the controls all retire render
// targets. Only trim idle caches, never the process working set.
type windowRenderer struct {
	dev, ctx, chain, target, dxgi *comObject
	card                          gpu.GPU
	size                          image.Point
	settle                        time.Time
	reclaim, lastReclaim          time.Time
	track                         string
	lastScene                     int
	useDefault                    bool
}

var (
	createFactory = windows.NewLazySystemDLL("dxgi.dll").NewProc("CreateDXGIFactory1")
	powerStatus   = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemPowerStatus")
	factory6IID   = windows.GUID{Data1: 0xc1b6694f, Data2: 0xff09, Data3: 0x44a9, Data4: [8]byte{0xb0, 0x3c, 0x77, 0x90, 0x0a, 0x0a, 0x1d, 0x17}}
	adapterIID    = windows.GUID{Data1: 0x2411e7e1, Data2: 0x12ac, Data3: 0x4ccf, Data4: [8]byte{0xbd, 0x14, 0x97, 0x98, 0xe8, 0x53, 0x4d, 0xc0}}
	createSwap    = windows.NewLazySystemDLL("d3d11.dll").NewProc("D3D11CreateDeviceAndSwapChain")
	textureIID    = windows.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
	device3IID    = windows.GUID{Data1: 0x6007896c, Data2: 0x3244, Data3: 0x4afd, Data4: [8]byte{0xbf, 0x18, 0xa6, 0xd3, 0xbe, 0xda, 0x50, 0x23}}
)

// DXGI_SWAP_CHAIN_DESC. Keep the same sRGB swap format and vsync as Gio.
type swapDesc struct {
	width, height, num, den, format, scan, scaling uint32
	samples, quality, usage, count                 uint32
	hwnd                                           uintptr
	windowed, effect, flags                        uint32
}
type comObject struct{ vtbl *[112]uintptr }

func releaseCOM(obj **comObject) {
	if o := *obj; o != nil {
		syscall.SyscallN(o.vtbl[2], uintptr(unsafe.Pointer(o)))
		*obj = nil
	}
}

// Prefer dedicated video memory for large artwork and render targets when
// plugged in. Keep the system default on battery and on pre-DXGI 1.6 systems.
// This selection is local to this device, without changing Windows settings.
func preferredAdapter() *comObject {
	var status [12]byte // SYSTEM_POWER_STATUS
	ok, _, _ := powerStatus.Call(uintptr(unsafe.Pointer(&status)))
	if ok == 0 || status[0] != 1 || status[3] == 1 || createFactory.Find() != nil {
		return nil
	}
	var factory, adapter *comObject
	hr, _, _ := createFactory.Call(uintptr(unsafe.Pointer(&factory6IID)), uintptr(unsafe.Pointer(&factory)))
	if int32(hr) < 0 {
		return nil
	}
	defer releaseCOM(&factory)
	// IDXGIFactory6::EnumAdapterByGpuPreference, HIGH_PERFORMANCE.
	hr, _, _ = syscall.SyscallN(factory.vtbl[29], uintptr(unsafe.Pointer(factory)), 0, 2, uintptr(unsafe.Pointer(&adapterIID)), uintptr(unsafe.Pointer(&adapter)))
	if int32(hr) < 0 {
		return nil
	}
	return adapter
}
func (r *windowRenderer) configure(w *app.Window) {
	w.Option(app.CustomRenderer(true))
}
func (r *windowRenderer) close() {
	if r.ctx != nil {
		syscall.SyscallN(r.ctx.vtbl[110], uintptr(unsafe.Pointer(r.ctx))) // ClearState
	}
	if r.card != nil {
		r.card.Release()
		r.card = nil
	}
	releaseCOM(&r.target)
	releaseCOM(&r.chain)
	releaseCOM(&r.dxgi)
	releaseCOM(&r.ctx)
	releaseCOM(&r.dev)
	r.size = image.Point{}
}
func (r *windowRenderer) start(hwnd uintptr, size image.Point) error {
	desc := swapDesc{width: uint32(size.X), height: uint32(size.Y), format: 29, samples: 1, usage: 0x20, count: 1, hwnd: hwnd, windowed: 1}
	driver := uintptr(1) // D3D_DRIVER_TYPE_HARDWARE
	var adapter *comObject
	if !r.useDefault {
		adapter = preferredAdapter()
		if adapter != nil {
			defer releaseCOM(&adapter)
			driver = 0 // D3D_DRIVER_TYPE_UNKNOWN with an explicit adapter
		}
	}
	hr, _, _ := createSwap.Call(uintptr(unsafe.Pointer(adapter)), driver, 0, 0, 0, 0, 7, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(&r.chain)), uintptr(unsafe.Pointer(&r.dev)), 0, uintptr(unsafe.Pointer(&r.ctx)))
	if int32(hr) < 0 {
		return fmt.Errorf("D3D11CreateDeviceAndSwapChain: %#x", uint32(hr))
	}
	card, err := gpu.New(gpu.Direct3D11{Device: unsafe.Pointer(r.dev)})
	if err != nil {
		return err
	}
	r.card = card
	// IDXGIDevice3 is optional. Older drivers render normally without Trim.
	syscall.SyscallN(r.dev.vtbl[0], uintptr(unsafe.Pointer(r.dev)), uintptr(unsafe.Pointer(&device3IID)), uintptr(unsafe.Pointer(&r.dxgi)))
	if r.dxgi != nil {
		// IDXGIDevice1::SetMaximumFrameLatency. Queue only the next frame.
		syscall.SyscallN(r.dxgi.vtbl[12], uintptr(unsafe.Pointer(r.dxgi)), 1)
	}
	return nil
}
func (r *windowRenderer) resize(sz image.Point) error {
	if r.target != nil {
		// ID3D11DeviceContext::OMSetRenderTargets. The old view must be
		// unbound and released before IDXGISwapChain::ResizeBuffers.
		syscall.SyscallN(r.ctx.vtbl[33], uintptr(unsafe.Pointer(r.ctx)), 0, 0, 0)
		releaseCOM(&r.target)
		hr, _, _ := syscall.SyscallN(r.chain.vtbl[13], uintptr(unsafe.Pointer(r.chain)), 0, uintptr(sz.X), uintptr(sz.Y), 0, 0)
		if int32(hr) < 0 {
			return fmt.Errorf("ResizeBuffers: %#x", uint32(hr))
		}
	}
	var back *comObject
	hr, _, _ := syscall.SyscallN(r.chain.vtbl[9], uintptr(unsafe.Pointer(r.chain)), 0, uintptr(unsafe.Pointer(&textureIID)), uintptr(unsafe.Pointer(&back)))
	if int32(hr) < 0 {
		return fmt.Errorf("GetBuffer: %#x", uint32(hr))
	}
	defer releaseCOM(&back)
	hr, _, _ = syscall.SyscallN(r.dev.vtbl[9], uintptr(unsafe.Pointer(r.dev)), uintptr(unsafe.Pointer(back)), 0, uintptr(unsafe.Pointer(&r.target)))
	if int32(hr) < 0 {
		return fmt.Errorf("CreateRenderTargetView: %#x", uint32(hr))
	}
	r.size = sz
	return nil
}

func (r *windowRenderer) render(hwnd uintptr, e app.FrameEvent, ops *op.Ops) error {
	if r.card == nil {
		if err := r.start(hwnd, e.Size); err != nil {
			return err
		}
	}
	if r.size != e.Size {
		if err := r.resize(e.Size); err != nil {
			return err
		}
	}
	r.card.Clear(bg)
	if err := r.card.Frame(ops, gpu.Direct3D11RenderTarget{RenderTarget: unsafe.Pointer(r.target)}, e.Size); err != nil {
		return err
	}
	hr, _, _ := syscall.SyscallN(r.chain.vtbl[8], uintptr(unsafe.Pointer(r.chain)), 1, 0) // Present
	if int32(hr) < 0 {
		return fmt.Errorf("Present: %#x", uint32(hr))
	}
	return nil
}
func (r *windowRenderer) frame(u *UI, e app.FrameEvent, ops *op.Ops) error {
	defer e.Frame(ops) // Gio still owns input, hit testing and invalidation.
	t := &u.theatre
	if t.native.hwnd == 0 || e.Size.X <= 0 || e.Size.Y <= 0 {
		return nil
	}
	scene := 0
	if t.active {
		scene = 1
		if t.chrome.x == 0 {
			scene = 2
		}
	}
	if r.size != e.Size || r.lastScene != scene || r.track != t.track {
		if r.size != e.Size || r.track != t.track || (r.lastScene == 0) != (scene == 0) || scene == 2 {
			r.reclaim = e.Now.Add(420 * time.Millisecond)
			if t.active {
				r.reclaim = e.Now.Add(95 * time.Millisecond)
			}
		}
		r.track = t.track
		r.lastScene = scene
		r.settle = e.Now.Add(620 * time.Millisecond)
	}
	if !r.settle.IsZero() && e.Now.Before(r.settle) {
		u.later(r.settle)
	}
	if !r.reclaim.IsZero() {
		if e.Now.Before(r.reclaim) {
			u.later(r.reclaim)
		} else {
			// Drop spare heap pages from font parsing and image decoding once
			// the transition is over. Never force a collection on every frame.
			if e.Now.Sub(r.lastReclaim) > time.Second {
				r.lastReclaim = e.Now
				go debug.FreeOSMemory()
			}
			r.reclaim = time.Time{}
		}
	}
	var err error
	t.window.Run(func() {
		for attempt := 0; attempt < 2; attempt++ {
			err = r.render(t.native.hwnd, e, ops)
			if err == nil {
				break
			}
			// A reset or removed device invalidates the entire swap chain.
			r.close()
			r.useDefault = true
		}
		if err == nil && !r.settle.IsZero() && !e.Now.Before(r.settle) {
			r.settle = time.Time{}
			if r.dxgi != nil {
				syscall.SyscallN(r.ctx.vtbl[111], uintptr(unsafe.Pointer(r.ctx)))  // Flush
				syscall.SyscallN(r.dxgi.vtbl[17], uintptr(unsafe.Pointer(r.dxgi))) // Trim
			}
		}
	})
	return err
}
