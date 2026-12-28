//go:build windows

package player

import (
	"bytes"
	"encoding/binary"
	"golang.org/x/sys/windows"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestAtmosDeviceFormats(t *testing.T) {
	base := stereoFormat(48000, 32, 32, true)
	if mask51(nil) != 0 || mask51(&base) != 0 || withLayout(base, 0) != base {
		t.Fatal("unexpected multichannel output")
	}
	for _, mask := range []uint32{0x60f, 0x3f} {
		f := withLayout(base, mask)
		if mask51(&f) != mask || f.Channels != 6 || f.Align != 24 || f.Avg != 48000*24 {
			t.Fatal("speaker mask or frame size", f)
		}
		var in, out [48]byte
		for i := range 12 {
			put32(in[4*i:], float64(i+1)/16)
		}
		convertPCM(out[:], in[:], f, 0, 1)
		for i := range 12 {
			want := float64(i+1) / 16
			if i < 6 {
				want *= .5
			}
			if sample32(out[4*i:]) != want {
				t.Fatalf("frame ramp or channel order at %d", i)
			}
		}
		convertPCM(out[:], in[:], f, 0, 0)
		if out != [48]byte{} {
			t.Fatal("mute leaked a channel")
		}
	}
	f := base
	f.Channels = 8
	f.Mask = 0x63f
	if mask51(&f) != 0x60f {
		t.Fatal("7.1 should select the side 5.1 layout")
	}
	f.Mask = 0
	if mask51(&f) != 0 {
		t.Fatal("unknown output layout")
	}
}
func TestNativePrecision(t *testing.T) {
	if unsafe.Sizeof(waveFormat{}) != 40 {
		t.Fatal("invalid WAVEFORMATEXTENSIBLE")
	}
	var in [8]byte
	var out [8]byte
	for _, value := range []int32{-8388608, -8388607, -1, 0, 1, 1234567, 8388607} {
		put32(in[:], float64(value)/8388608)
		put32(in[4:], -1)
		convertPCM(out[:], in[:], stereoFormat(44100, 32, 24, false), 1, 1)
		if int32(binary.LittleEndian.Uint32(out[:])) != value<<8 || binary.LittleEndian.Uint32(out[4:]) != 0x80000000 {
			t.Fatal("24 in 32", value)
		}
		convertPCM(out[:6], in[:], stereoFormat(44100, 24, 24, false), 1, 1)
		if int32(binary.LittleEndian.Uint32(out[:])<<8) != value<<8 || out[5] != 128 {
			t.Fatal("24 packed", value)
		}
		convertPCM(out[:], in[:], stereoFormat(44100, 32, 24, false), 0, 0)
		if binary.LittleEndian.Uint64(out[:]) != 0 {
			t.Fatal("not muted")
		}
	}
	for _, f := range formats(96000, 24) {
		if f.Valid < 24 || f.Rate != 96000 {
			t.Fatal("truncation")
		}
	}
}

// Avoid taking over an endpoint with an active shared-mode user in the opt-in probe.
func idleDevice(t *testing.T, device OutputDevice) (int, int) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil {
		t.Skip("COM unavailable")
	}
	defer windows.CoUninitialize()
	d, err := selectedDevice(device)
	if err != nil {
		t.Skip("no endpoint")
	}
	defer d.release()
	iid := guid("{77AA99A0-1BD6-484F-8BC7-2C654C9A9B6F}")
	var sessions, enum *com
	if d.call(3, uintptr(unsafe.Pointer(&iid)), 23, 0, uintptr(unsafe.Pointer(&sessions))) != 0 || sessions == nil {
		t.Skip("no session manager")
	}
	defer sessions.release()
	if sessions.call(5, uintptr(unsafe.Pointer(&enum))) != 0 || enum == nil {
		t.Skip("cannot inspect active sessions")
	}
	defer enum.release()
	var count uint32
	if enum.call(3, uintptr(unsafe.Pointer(&count))) != 0 {
		t.Skip("unknown activity")
	}
	for i := range count {
		var session *com
		if enum.call(4, uintptr(i), uintptr(unsafe.Pointer(&session))) != 0 || session == nil {
			t.Skip("unknown activity")
		}
		var state uint32
		hr := session.call(3, uintptr(unsafe.Pointer(&state)))
		session.release()
		if hr != 0 || state == 1 {
			t.Skip("device busy")
		}
	}
	c := activate(d)
	if c == nil {
		t.Skip("device unavailable")
	}
	defer c.release()
	var rate, bits int
	for _, b := range []int{24, 16} {
		for _, r := range []int{44100, 48000, 88200, 96000, 176400, 192000} {
			for _, f := range formats(r, b) {
				if c.call(7, 1, uintptr(unsafe.Pointer(&f)), 0) == 0 {
					if rate == 0 {
						rate, bits = r, b
					}
					t.Logf("supported input %d/%d, endpoint %d valid bits", b, r, f.Valid)
					break
				}
			}
		}
	}
	if rate == 0 {
		t.Skip("no supported exclusive formats")
	}
	return rate, bits
}
func TestExclusiveSilence(t *testing.T) {
	if os.Getenv("MUSICDL_TEST_EXCLUSIVE") != "1" {
		t.Skip("opt-in only")
	}
	rate, bits := idleDevice(t, OutputDevice{})
	f := Signal{Rate: rate, Bits: bits}
	r := &metered{source: bytes.NewReader(make([]byte, rate*frameBytes))}
	w, e := openOutput(r, rate, true, &f, &deviceRoute{})
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	if !f.Exclusive {
		t.Skip("exclusive unavailable", f.Notice)
	}
	w.SetVolume(0)
	start := time.Now()
	w.Play()
	for w.IsPlaying() && w.Err() == nil && time.Since(start) < 1600*time.Millisecond {
		time.Sleep(time.Millisecond * 6)
	}
	t.Logf("exclusive %d Hz, %d bits, %d frames rendered, elapsed %v", f.OutputRate, f.OutputBits, (int(r.n.Load())-w.BufferedSize())/frameBytes, time.Since(start))
	if w.IsPlaying() || w.Err() != nil || w.BufferedSize() != 0 || int(r.n.Load()) != rate*frameBytes || time.Since(start) < 850*time.Millisecond {
		t.Fatal("exclusive render not drained", w.Err())
	}
}
