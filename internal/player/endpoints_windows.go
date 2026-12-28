//go:build windows

package player

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const DeviceSelectionAvailable = true

var (
	clearProperty   = windows.NewLazySystemDLL("ole32.dll").NewProc("PropVariantClear")
	friendlyNameKey = struct {
		format windows.GUID
		id     uint32
	}{guid("{A45C254E-DF1C-4EFD-8020-67D146A850E0}"), 14} // PKEY_Device_FriendlyName
)

func deviceEnumerator() (*com, error) {
	var devices *com
	hr, _, _ := coCreate.Call(uintptr(unsafe.Pointer(&enumClass)), 0, 23, uintptr(unsafe.Pointer(&enumIID)), uintptr(unsafe.Pointer(&devices)))
	if uint32(hr) != 0 || devices == nil {
		return nil, errDevice
	}
	return devices, nil
}

func endpointID(d *com) string {
	var name *uint16
	if d.call(5, uintptr(unsafe.Pointer(&name))) != 0 || name == nil { // IMMDevice::GetId
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(name))
	return windows.UTF16PtrToString(name)
}

func endpointName(d *com) string {
	var properties *com
	if d.call(4, 0, uintptr(unsafe.Pointer(&properties))) != 0 || properties == nil {
		return ""
	}
	defer properties.release()
	// PROPVARIANT for VT_LPWSTR, including room for the largest union member.
	var value struct {
		kind     uint16
		reserved [3]uint16
		text     *uint16
		pad      uintptr
	}
	if properties.call(5, uintptr(unsafe.Pointer(&friendlyNameKey)), uintptr(unsafe.Pointer(&value))) != 0 {
		return ""
	}
	defer clearProperty.Call(uintptr(unsafe.Pointer(&value)))
	if value.kind != 31 || value.text == nil {
		return ""
	}
	return windows.UTF16PtrToString(value.text)
}

// Resolve an explicit preference only while that endpoint is active.
// A disconnected headset can reappear under the same opaque endpoint ID.
func (devices *com) resolveEndpoint(wanted string) (*com, string, error) {
	var d *com
	if wanted != "" {
		if id, err := windows.UTF16PtrFromString(wanted); err == nil &&
			devices.call(5, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&d))) == 0 && d != nil {
			var state uint32
			if d.call(6, uintptr(unsafe.Pointer(&state))) == 0 && state == 1 {
				return d, wanted, nil
			}
			d.release()
			d = nil
		}
	}
	// eRender, eConsole. This also respects Windows' per-app routing.
	if devices.call(4, 0, 0, uintptr(unsafe.Pointer(&d))) != 0 || d == nil {
		return nil, "", errDevice
	}
	id := endpointID(d)
	if id == "" {
		d.release()
		return nil, "", errDevice
	}
	return d, id, nil
}

func selectedDevice(device OutputDevice) (*com, error) {
	devices, err := deviceEnumerator()
	if err != nil {
		return nil, err
	}
	defer devices.release()
	d, _, err := devices.resolveEndpoint(device.ID)
	return d, err
}

// OutputDevices returns active render endpoints and the current default ID.
// Called on demand, never on the UI thread or for each audio buffer.
func OutputDevices() ([]OutputDevice, string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if e := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); e != nil && !errors.Is(e, syscall.Errno(windows.S_FALSE)) {
		return nil, "", errDevice
	}
	defer windows.CoUninitialize()
	devices, err := deviceEnumerator()
	if err != nil {
		return nil, "", err
	}
	defer devices.release()
	d, current, _ := devices.resolveEndpoint("")
	d.release()
	var list *com
	if devices.call(3, 0, 1, uintptr(unsafe.Pointer(&list))) != 0 || list == nil {
		return nil, "", errDevice
	}
	defer list.release()
	var count uint32
	if list.call(3, uintptr(unsafe.Pointer(&count))) != 0 {
		return nil, "", errDevice
	}
	var result []OutputDevice
	for i := range count {
		var device *com
		if list.call(4, uintptr(i), uintptr(unsafe.Pointer(&device))) != 0 || device == nil {
			continue
		}
		id, name := endpointID(device), endpointName(device)
		device.release()
		if id != "" {
			if name == "" {
				name = id
			}
			result = append(result, OutputDevice{id, name})
		}
	}
	return result, current, nil
}
