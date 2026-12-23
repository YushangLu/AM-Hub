//go:build !windows

package desktop

import (
	"gioui.org/app"
	"gioui.org/op"
)

type windowRenderer struct{}

func (*windowRenderer) configure(*app.Window) {}
func (*windowRenderer) close()                {}
func (*windowRenderer) frame(_ *UI, e app.FrameEvent, ops *op.Ops) error {
	e.Frame(ops)
	return nil
}

// Other platforms use the window system's native Gio fullscreen mode.
type nativeWindow struct{}

func (*nativeWindow) view(app.ViewEvent)     {}
func (*nativeWindow) enter(*app.Window) bool { return false }
func (*nativeWindow) leave(*app.Window)      {}
