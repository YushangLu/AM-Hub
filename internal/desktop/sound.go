package desktop

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/YushangLu/AM-Hub/internal/engine"
	"github.com/YushangLu/AM-Hub/internal/player"
)

var streamOptions = []struct{ key, title, detail string }{
	{"auto", "自动", "按输出模式选择"},
	{"aac", "AAC-LC", "节省流量"},
	{"alac", "ALAC 无损", "最高 24 位 / 48 kHz"},
	{"96", "高解析度无损", "最高 24 位 / 96 kHz"},
	{"192", "高解析度无损", "最高 24 位 / 192 kHz"},
	{"atmos", "Dolby Atmos", "全景声音轨优先"},
}

func (r *Record) normalizeSound() {
	r.Exclusive = r.Exclusive && player.ExclusiveAvailable
	if r.StreamMode == "aac" || r.StreamMode == "atmos" {
		r.LosslessOnly = false
	}
	for _, v := range streamOptions {
		if r.StreamMode == v.key {
			return
		}
	}
	r.StreamMode = "auto"
}

func (r *Record) streamLimit() int {
	limit := 48000
	switch r.StreamMode {
	case "aac":
		return 0
	case "96":
		limit = 96000
	case "192":
		limit = 192000
	case "alac":
	default:
		if r.Exclusive {
			limit = 192000
		}
	}
	if r.LosslessOnly {
		return -limit
	}
	return limit
}

func (r *Record) streamPreference() engine.AudioPreference {
	if r.StreamMode == "atmos" {
		return engine.AudioPreference{Atmos: true}
	}
	return engine.AudioPreference{Ceiling: r.streamLimit()}
}

func (r *Record) soundTitle() string {
	switch r.StreamMode {
	case "aac":
		return "AAC-LC"
	case "atmos":
		return "Dolby Atmos"
	case "alac":
		return "ALAC 无损"
	case "96", "192":
		return "ALAC " + r.StreamMode + " kHz"
	}
	return "自动"
}

// Explicit local files always win. While online, prefer the requested
// Atmos stream over a previously downloaded stereo copy of the same track.
func (u *UI) playable(origin T) T {
	if u.db.StreamMode == "atmos" && origin.Path == "" &&
		(origin.URL != "" || origin.ID != "" && !strings.HasPrefix(origin.ID, "local-")) &&
		(u.portState != "" || u.streaming || u.connection.starting || u.canRestore()) {
		return origin
	}
	t := u.local(origin)
	if origin.Path == "" && t.Path != "" && u.db.LosslessOnly {
		switch strings.ToLower(t.Quality) {
		case "alac", "hires", "flac", "wav", "pcm":
		default:
			return origin
		}
	}
	return t
}

func (u *UI) changeSound(mode string, strict, exclusive bool) {
	r := &u.db
	oldLimit, oldOut := r.streamPreference(), r.Exclusive
	r.StreamMode, r.LosslessOnly, r.Exclusive = mode, strict, exclusive
	r.normalizeSound()
	u.audio.SetExclusive(r.Exclusive)
	u.change()
	u.pop("sound")
	formatChanged := oldLimit != r.streamPreference()
	outputChanged := oldOut != r.Exclusive
	if !formatChanged && !outputChanged {
		return
	}
	u.cancelMix()
	if !u.started && !u.buffering {
		return
	}
	original := u.now()
	remote := !u.preview && original.Path == "" && (u.streaming || u.buffering || u.playable(original).Path == "")
	if formatChanged && remote {
		state := u.audio.State()
		pos, paused := state.Position, state.Paused
		if u.buffering {
			pos, paused = u.pendingSeek, u.pendingPaused
		}
		u.playAt(r.Current, false)
		u.pendingSeek, u.pendingPaused = pos, paused
		return
	}
	if outputChanged && u.started {
		u.audio.Seek(u.audio.State().Position)
	}
}

func (u *UI) soundActions() []action {
	r := &u.db
	var actions []action
	for _, opt := range streamOptions {
		icon := "circle"
		if opt.key == r.StreamMode {
			icon = "checked"
		}
		detail := opt.detail
		if opt.key == "auto" {
			detail = "共享最高 48 kHz"
			if r.Exclusive {
				detail = "独占最高 192 kHz"
			}
		}
		actions = append(actions, action{icon, opt.title, detail, func() {
			u.changeSound(opt.key, r.LosslessOnly, r.Exclusive)
		}})
	}
	val := func(v bool) string {
		if v {
			return "开"
		}
		return "关"
	}
	actions = append(actions, action{"strict", "仅播放无损", val(r.LosslessOnly), func() {
		m := r.StreamMode
		if m == "aac" || m == "atmos" {
			m = "alac"
		}
		u.changeSound(m, !r.LosslessOnly, r.Exclusive)
	}})
	if player.ExclusiveAvailable {
		actions = append(actions, action{"exclusive", "WASAPI 独占", val(r.Exclusive), func() { u.changeSound(r.StreamMode, r.LosslessOnly, !r.Exclusive) }})
	}
	return actions
}
func (u *UI) soundHint(icon string) string {
	if icon == "strict" {
		if u.db.LosslessOnly {
			return "曲目没有可用的 ALAC 时停止播放"
		}
		if u.db.StreamMode == "aac" || u.db.StreamMode == "atmos" {
			return "开启后切换到 ALAC 无损"
		}
		return "没有可用的 ALAC 时改播 AAC"
	}
	if u.db.Exclusive {
		return "已暂停 AutoMix，设备不支持时改用共享输出"
	}
	return "跟随原采样率，独占当前设备并暂停 AutoMix"
}

func signalFormat(codec string, bits, rate int) string {
	var parts []string
	if codec != "" {
		parts = append(parts, codec)
	}
	if bits > 0 {
		parts = append(parts, strconv.Itoa(bits)+" 位")
	}
	if rate > 0 {
		parts = append(parts, strconv.FormatFloat(float64(rate)/1000, 'f', -1, 64)+" kHz")
	}
	return strings.Join(parts, " · ")
}

func (u *UI) signalText() (string, string, string) {
	s := u.progress.Signal
	if !u.started || s.Codec == "" {
		if u.buffering || u.progress.Loading {
			return "正在连接音源…", "等待音频设备", ""
		}
		if u.progress.Paused {
			return "已暂停", "继续播放后显示", ""
		}
		return "等待播放", "播放时显示实际格式", ""
	}
	source := signalFormat(s.Codec, s.Bits, s.Rate)
	if u.preview {
		source = "试听 · " + source
	} else if !u.streaming {
		source = "本地 · " + source
	}
	device := signalFormat(s.Mode, s.OutputBits, s.OutputRate)
	var info []string
	if s.Atmos {
		source = "Dolby Atmos"
		if s.Kbps > 0 {
			source += fmt.Sprintf(" · %d kbps", s.Kbps)
		}
		source = signalFormat(source, 0, s.Rate)
		layout := "立体声缩混"
		if s.Channels == 6 {
			layout = "5.1 声道"
		}
		device = signalFormat(s.Mode+" · "+layout, 0, s.OutputRate)
		info = append(info, "E-AC-3 JOC 音源")
	} else if s.AtmosFallback {
		info = append(info, "Atmos 不可用，已改播 "+s.Codec)
	} else if s.Fallback {
		info = append(info, "已改播 AAC")
	}
	if s.Notice != "" {
		info = append(info, s.Notice+"，改用共享")
	}
	if s.Exclusive {
		if u.db.Volume < 1 {
			info = append(info, fmt.Sprintf("应用音量 %d%%", int(math.Round(100*u.db.Volume))))
		}
		if s.Rate == s.OutputRate {
			info = append(info, "原采样率")
		}
	} else if s.Rate > 0 && s.OutputRate > 0 && (s.Rate != s.OutputRate || s.Rate != 48000) && s.Notice == "" {
		info = append(info, "共享模式重采样")
	}
	return source, first(device, "等待输出"), strings.Join(info, " · ")
}

func (u *UI) soundHeader(r R) int {
	source, device, note := u.signalText()
	if u.H < 650 {
		r.h = 72
	}
	u.box(r, 13, mix(side, accent, .055))
	for i, s := range []string{source, device} {
		y := r.y + r.h/2 - 17 + (2*i-1)*(r.h/2-8)/2
		u.text(R{r.x + 15, y, 42, 34}, []string{"音源", "输出"}[i], 12, sub, true)
		u.text(R{r.x + 57, y, r.w - 72, 34}, s, 13, fg, true, 2)
	}
	u.line(r.x+15, r.y+r.h/2, r.x+r.w-15, r.y+r.h/2, mix(side, fg, .085))
	top := r.y + r.h + 12
	if player.DeviceSelectionAvailable {
		u.outputButton(R{r.x, top - 7, r.w, 37})
		top += 37
	}
	if note == "" && u.started && !u.buffering && u.progress.Signal.Exclusive {
		note = "独占输出"
	}
	if note != "" {
		u.text(R{r.x, top - 5, r.w, 24}, note, 12, sub, false)
		top += 25
	}
	return top
}

func (u *UI) shortSignal() string {
	f := u.progress.Signal
	if u.buffering || u.progress.Loading {
		return "连接中"
	}
	if u.preview {
		return "试听"
	}
	if !u.started || f.Codec == "" {
		return "音质"
	}
	if f.Atmos {
		return "Atmos"
	}
	switch f.Codec {
	case "AAC-LC":
		return "AAC"
	case "ALAC":
		if f.Rate > 48000 {
			return "Hi-Res"
		}
	}
	return f.Codec
}
func (u *UI) signalButton(id string, r R, wide bool) {
	source, device, note := u.signalText()
	tip := "播放音质与输出"
	if u.started {
		tip = source + "  →  " + device
		if note != "" {
			tip += " · " + note
		}
	}
	h := u.hot(id, r, tip)
	defer u.zoomAt(r, 1-.04*u.press(h))()
	f := u.progress.Signal
	c := sub
	if u.started && f.Exclusive {
		c = accent
	} else if u.started && (f.Notice != "" || f.Fallback) {
		c = fg
	}
	bgc := mix(side, c, .067+.055*u.hover(h))
	u.box(r, 10, bgc)
	label := u.shortSignal()
	if wide && u.started && f.Exclusive {
		label = "独占 · " + label
	} else if wide && u.started && f.Notice != "" {
		label = "共享 · " + label
	}
	if r.w < 49 {
		u.icon(r, "audio", 19, c)
	} else {
		u.text(R{r.x + 2, r.y - 1, r.w - 4, r.h}, label, 12, c, true, 1)
	}
	if h.clicked {
		u.intent = func() { u.pop("sound") }
	}
}
