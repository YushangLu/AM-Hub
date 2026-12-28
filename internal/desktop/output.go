package desktop

import "github.com/YushangLu/AM-Hub/internal/player"

type outputMenu struct {
	devices         []player.OutputDevice
	defaultID       string
	loading, failed bool
}

func (u *UI) outputButton(r R) {
	hit := u.hot("output-device", r, "输出设备")
	u.box(r, 9, mix(side, accent, .08*u.hover(hit)))
	u.text(R{r.x + 12, r.y, 102, r.h}, "输出设备", 13, fg, true)
	selected := u.db.OutputDevice
	actual := u.progress.Signal.Device
	label := selected.Name
	if selected.ID == "" {
		label = tr("跟随系统")
		if u.started && actual.Name != "" {
			label += " · " + actual.Name
		}
	} else if u.started && actual.ID != "" && actual.ID != selected.ID {
		label = tr("临时输出") + " · " + actual.Name
	}
	u.mediaText(R{r.x + 116, r.y, r.w - 148, r.h}, label, 12, sub, false, 2)
	u.icon(R{r.x + r.w - 26, r.y, 18, r.h}, "right", 16, accent)
	if hit.clicked {
		u.intent = func() {
			u.pop("outputs")
			u.outputs = outputMenu{}
			u.scanOutputs()
		}
	}
}

func (u *UI) scanOutputs() {
	if u.outputs.loading {
		return
	}
	serial := u.panel.serial
	u.outputs.loading = true
	u.wake()
	u.workers.Add(1)
	go func() {
		defer u.workers.Done()
		devices, current, err := player.OutputDevices()
		u.post(func() {
			if u.drawer != "outputs" || u.panel.serial != serial {
				return
			}
			u.outputs = outputMenu{devices: devices, defaultID: current, failed: err != nil}
		})
	}()
}

func (u *UI) outputCaption() string {
	switch {
	case u.outputs.loading:
		return "正在查找音频设备…"
	case u.outputs.failed:
		return "无法读取音频设备，请刷新重试。"
	case len(u.outputs.devices) == 0:
		return "没有可用的输出设备，请连接设备后刷新。"
	}
	if id := u.db.OutputDevice.ID; id != "" && u.started && u.progress.Signal.Device.ID != "" && id != u.progress.Signal.Device.ID {
		return "所选设备不可用，正在使用其他输出。"
	}
	return "仅影响 AM Hub。所选设备不可用时暂用系统默认设备，重新连接后自动切回。"
}

func (u *UI) outputActions() []action {
	options := make([]action, 0, len(u.outputs.devices)+1)
	add := func(device player.OutputDevice, title, detail string) {
		icon := "circle"
		if device.ID == u.db.OutputDevice.ID {
			icon = "checked"
		}
		options = append(options, action{icon, title, detail, func() {
			u.db.OutputDevice = device
			u.audio.SetOutputDevice(device)
			if u.transition != nil {
				u.transition.audio.SetOutputDevice(device)
			}
			u.change()
			u.backPop()
		}})
	}
	name := ""
	for _, d := range u.outputs.devices {
		if d.ID == u.outputs.defaultID {
			name = d.Name
			break
		}
	}
	add(player.OutputDevice{}, tr("跟随系统"), name)
	for _, d := range u.outputs.devices {
		add(d, d.Name, "")
	}
	return options
}
