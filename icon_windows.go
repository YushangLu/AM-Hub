//go:build ignore

// go run icon_windows.go "AM Hub.exe"
// Write the slanted enamel mark as a multi-resolution Windows resource.
package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/YushangLu/AM-Hub/internal/appicon"
)

func main() {
	p, err := syscall.UTF16PtrFromString(os.Args[1])
	if err != nil {
		panic(err)
	}
	kernel := syscall.NewLazyDLL("kernel32.dll")
	handle, _, err := kernel.NewProc("BeginUpdateResourceW").Call(uintptr(unsafe.Pointer(p)), 0)
	runtime.KeepAlive(p)
	if handle == 0 {
		panic(err)
	}
	update := kernel.NewProc("UpdateResourceW")
	end := kernel.NewProc("EndUpdateResourceW")
	write := func(kind, id uintptr, buf []byte) {
		ok, _, err := update.Call(handle, kind, id, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		runtime.KeepAlive(buf)
		if ok == 0 {
			end.Call(handle, 1)
			panic(err)
		}
	}
	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	var group bytes.Buffer
	group.Write([]byte{0, 0, 1, 0, byte(len(sizes)), 0})
	for i, n := range sizes {
		b := appicon.PNG(n)
		write(3, uintptr(i+1), b)
		group.Write([]byte{byte(n), byte(n), 0, 0, 1, 0, 32, 0})
		binary.Write(&group, binary.LittleEndian, uint32(len(b)))
		binary.Write(&group, binary.LittleEndian, uint16(i+1))
	}
	write(14, 1, group.Bytes())
	if ok, _, err := end.Call(handle, 0); ok == 0 {
		panic(err)
	}
}
