//go:build !windows

package player

import "io"

const ExclusiveAvailable = false
const DeviceSelectionAvailable = false

func OutputDevices() ([]OutputDevice, string, error) { return nil, "", nil }
func surroundLayout(OutputDevice) uint32             { return 0 }

func openOutput(r io.Reader, rate int, exclusive bool, f *Signal, _ *deviceRoute) (output, error) {
	f.Mode = "系统共享"
	f.OutputRate = rate
	return speaker(r)
}
