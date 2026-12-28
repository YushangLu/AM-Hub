package player

import (
	"bytes"
	"errors"
	"math"
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestEndpointQueue(t *testing.T) {
	// Samples 0..3 were played, 4..9 are still in the old driver's buffer.
	// The smaller destination only accepts four at a time. Unacknowledged
	// frames survive even if the device disappears during the next write.
	q := renderQueue{pcm: []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, submitted: 10}
	if n, err := q.acknowledge(6); err != nil || n != 4 {
		t.Fatal(n, err)
	}
	q.rebind(4)
	if q.submitted != 0 || !bytes.Equal(q.pcm, []byte{4, 5, 6, 7, 8, 9}) {
		t.Fatal(q)
	}
	q.submitted = 4
	if n, err := q.acknowledge(1); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	q.rebind(64)
	if cap(q.pcm) < 64 || !bytes.Equal(q.pcm, []byte{7, 8, 9}) {
		t.Fatal(q)
	}
	if _, err := q.acknowledge(1); err == nil {
		t.Fatal("invalid device padding")
	}
}

// Change only the result of the system-default lookup. Both render clients
// and their clocks are real, but the user's Windows settings are untouched.
func TestFollowDefault(t *testing.T) {
	first, second := renderEndpoints(t)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil && !errors.Is(err, syscall.Errno(windows.S_FALSE)) {
		t.Fatal(err)
	}
	defer windows.CoUninitialize()
	devices, err := deviceEnumerator()
	if err != nil {
		t.Fatal(err)
	}
	defer devices.release()
	r := &metered{source: bytes.NewReader(make([]byte, 2*bytesPerSecond))}
	w := &winOutput{route: &deviceRoute{}, source: r, rate: sampleRate, quit: make(chan struct{}), notify: make(chan struct{}, 1)}
	defer close(w.quit)
	session, info, err := w.connect(devices.resolveEndpoint, "")
	if err != nil {
		t.Fatal(err)
	}
	w.active.Store(true)
	var polls int
	var switched bool
	lookup := func(wanted string) (*com, string, error) {
		if wanted != "" {
			t.Fatal("system preference was overwritten")
		}
		polls++
		if polls == 2 {
			return devices.resolveEndpoint(second.ID)
		}
		if f := w.route.current.Load(); f != nil && f.Device.ID == second.ID {
			switched = true
		}
		return devices.resolveEndpoint(first.ID)
	}
	timeout := time.AfterFunc(6*time.Second, func() { w.ended.Store(true) })
	defer timeout.Stop()
	if err := w.run(lookup, session, info); err != nil {
		t.Fatal(err)
	}
	last := w.route.current.Load()
	if !switched || last == nil || last.Device.ID != first.ID || w.rendered.Load() != 2*bytesPerSecond || w.BufferedSize() != 0 {
		t.Fatal("default device handoff", polls, switched, last, w.rendered.Load())
	}
	t.Logf("%d automatic checks, switched both ways, %d frames rendered", polls, w.rendered.Load()/frameBytes)
}

func renderEndpoints(t *testing.T) (OutputDevice, OutputDevice) {
	t.Helper()
	if os.Getenv("MUSICDL_TEST_OUTPUT") != "1" {
		t.Skip("requires two active Windows output devices")
	}
	list, id, err := OutputDevices()
	if err != nil {
		t.Fatal(err)
	}
	var primary, second OutputDevice
	for _, d := range list {
		if d.ID == "" || d.Name == "" {
			t.Fatal("missing endpoint identity")
		}
		if d.ID == id {
			primary = d
		} else if second.ID == "" {
			second = d
		}
	}
	if primary.ID == "" || second.ID == "" {
		t.Skip("two active endpoints required")
	}
	t.Logf("%d active render endpoints, using %s and %s", len(list), primary.Name, second.Name)
	return primary, second
}

// Use generated silence. Never change the machine's output preference, volume,
// or any other application's audio session.
func TestSwitchOutput(t *testing.T) {
	primary, second := renderEndpoints(t)
	p := New()
	defer p.Close()
	p.SetVolume(0)
	if err := p.Play(sample(t), 0, 2); err != nil {
		t.Fatal(err)
	}
	state := wait(t, p, func(s State) bool { return s.Position > .13 && s.Playing })
	if state.Signal.Device.ID != primary.ID {
		t.Fatal("not using system endpoint")
	}
	p.mu.Lock()
	voice := p.active
	p.mu.Unlock()
	p.SetOutputDevice(second)
	next := wait(t, p, func(s State) bool { return s.Signal.Device.ID == second.ID && s.Position > state.Position+.12 })
	if next.Signal.OutputRate == 0 || next.Signal.Exclusive || next.Signal.Device.Name != second.Name {
		t.Fatal(next.Signal)
	}
	t.Logf("live change at %.3fs, %d Hz to %d Hz", next.Position, state.Signal.OutputRate, next.Signal.OutputRate)
	p.Pause()
	paused := p.State().Position
	p.SetOutputDevice(OutputDevice{})
	frozen := wait(t, p, func(s State) bool { return s.Signal.Device.ID == primary.ID })
	if !frozen.Paused || frozen.Playing || frozen.Position != paused {
		t.Fatal("lost pause", frozen)
	}
	p.SetOutputDevice(second)
	wait(t, p, func(s State) bool { return s.Signal.Device.ID == second.ID })
	p.Resume()
	wait(t, p, func(s State) bool { return s.Playing && s.Position > paused+.12 })
	p.SetOutputDevice(OutputDevice{ID: "{not-connected}"})
	auto := wait(t, p, func(s State) bool { return s.Signal.Device.ID == primary.ID })
	if auto.Position < paused {
		t.Fatal("rewound after endpoint change")
	}
	for i := 0; i < 25; i++ {
		p.SetOutputDevice(second)
		p.SetOutputDevice(OutputDevice{})
	}
	p.SetOutputDevice(second)
	wait(t, p, func(s State) bool { return s.Signal.Device.ID == second.ID })
	p.mu.Lock()
	unchanged := p.active == voice
	p.mu.Unlock()
	if !unchanged {
		t.Fatal("decoder was replaced")
	}
	done := wait(t, p, func(s State) bool { return s.Ended })
	if math.Abs(done.Position-2) > .001 || done.Signal.Device.ID != second.ID {
		t.Fatal(done)
	}
	_, after, err := OutputDevices()
	if err != nil || after != primary.ID {
		t.Fatal("system default changed")
	}
	t.Logf("drained %.3f seconds, same decoder and system default", done.Position)
}

func TestSwitchExclusive(t *testing.T) {
	if os.Getenv("MUSICDL_TEST_EXCLUSIVE") != "1" {
		t.Skip("opt-in only")
	}
	list, _, err := OutputDevices()
	if err != nil {
		t.Fatal(err)
	}
	var pair []OutputDevice
	var rate, bits int
	for _, d := range list {
		t.Run(d.Name, func(t *testing.T) {
			r, b := idleDevice(t, d)
			if len(pair) == 0 {
				rate, bits = r, b
			}
			pair = append(pair, d)
		})
		if len(pair) == 2 {
			break
		}
	}
	if len(pair) < 2 {
		t.Skip("requires two idle endpoints supporting exclusive output")
	}
	r := &metered{source: bytes.NewReader(make([]byte, rate*frameBytes))}
	f := Signal{Rate: rate, Bits: bits, Channels: 2}
	route := &deviceRoute{changed: make(chan struct{}, 1)}
	route.request.Store(&pair[0])
	out, err := openOutput(r, rate, true, &f, route)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if !f.Exclusive || f.Device.ID != pair[0].ID {
		t.Skip("first device does not allow exclusive output")
	}
	out.SetVolume(0)
	out.Play()
	time.Sleep(240 * time.Millisecond)
	route.request.Store(&pair[1])
	route.changed <- struct{}{}
	until := time.Now().Add(4 * time.Second)
	for out.IsPlaying() && out.Err() == nil && time.Now().Before(until) {
		time.Sleep(10 * time.Millisecond)
	}
	last := route.current.Load()
	if last == nil || last.Device.ID != pair[1].ID || out.Err() != nil || out.IsPlaying() || out.BufferedSize() != 0 || r.n.Load() != int64(rate*frameBytes) {
		t.Fatal("exclusive handoff failed", last, out.Err(), out.BufferedSize())
	}
	t.Logf("%s (%s) to %s (%s), %d frames", pair[0].Name, f.Mode, pair[1].Name, last.Mode, rate)
}
