package desktop

import (
	"fmt"
	"github.com/YushangLu/AM-Hub/internal/dialog"
	"github.com/YushangLu/AM-Hub/internal/locale"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type action struct {
	icon, title, detail string
	fn                  func()
}

func qualityTitle(p Settings) string {
	switch p.Quality {
	case "hires":
		return fmt.Sprintf("ALAC %d kHz", p.MaxHz/1000)
	case "alac":
		return "ALAC 48 kHz"
	case "atmos":
		return "Dolby Atmos"
	case "aac-lc":
		return "AAC-LC"
	case "aac-binaural":
		return "AAC 双耳"
	case "aac-downmix":
		return "AAC 缩混"
	}
	return "AAC"
}
func (u *UI) trackMenu(t T) {
	u.panel.playlistRow = false
	u.panel.queueIndex = 0
	u.menuTrack = t
	u.pop("track")
}
func (u *UI) queueMenu(j int, t T) { u.trackMenu(t); u.panel.queueIndex = j + 1 }
func (u *UI) ask(title, hint, value string, f func(string)) {
	u.editTitle = title
	u.editHint = hint
	u.input.SetText(value)
	u.focus = "entry"
	u.submitEdit = f
	u.pop("edit")
}
func (u *UI) confirm(title, detail string, goOn func()) {
	u.confirmTitle = title
	u.confirmInfo = detail
	u.confirmAction = goOn
	u.pop("confirm")
}
func (u *UI) write(op, name, playlist string, ts []T) {
	if !u.client.Signed() {
		u.pop("account")
		return
	}
	u.confirm("更改 Apple Music 资料库", map[string]string{"create": "创建私人歌单「" + name + "」", "add": "将选中歌曲添加到资料库", "addAlbum": "将此内容加入资料库", "append": fmt.Sprintf("添加 %d 首歌曲到「%s」", len(ts), name)}[op], func() {
		go func() {
			e := u.client.Write(u.ctx, op, name, playlist, ts)
			u.post(func() {
				if e != nil {
					u.fail(e)
				} else {
					if op == "append" {
						u.playlistImages.drop(playlist)
					}
					u.notify("资料库已更新")
					if strings.HasPrefix(u.screen.Key, "cloud:") {
						u.navigate("refresh", "")
					}
				}
			})
		}()
	})
}
func (u *UI) create(ts []T) {
	u.ask("新建播放列表", "歌单名称", "", func(s string) { u.write("create", s, "", ts) })
}
func (u *UI) playlists(ts []T) {
	if !u.client.Signed() {
		u.pop("account")
		return
	}
	u.selection = ts
	u.pop("lists")
	u.listChoices = nil
	u.panel.listLoading = true
	u.panel.listIssue = ""
	u.panel.listSerial++
	serial := u.panel.listSerial
	go func() {
		p, e := u.client.Cloud(u.ctx, "playlists", 0)
		u.post(func() {
			if serial != u.panel.listSerial {
				return
			}
			u.panel.listLoading = false
			if e != nil {
				u.panel.listIssue = "error"
				u.fail(e)
			} else {
				u.listChoices = p.Playlists
			}
		})
	}()
}
func (u *UI) actions() (string, []action) {
	var a []action
	add := func(k, n, d string, f func()) { a = append(a, action{k, n, d, f}) }
	gotoPop := func(key string) func() { return func() { u.pop(key) } }
	p := u.db.Preferences
	pick := func(name, current string, keys, labels []string, set func(string)) {
		desc := current
		for j, k := range keys {
			if current == k {
				desc = labels[j]
			}
		}
		parent := u.drawer
		add("right", name, desc, func() {
			u.choices = nil
			for j, k := range keys {
				icon := "circle"
				if k == current {
					icon = "checked"
				}
				u.choices = append(u.choices, action{icon, labels[j], "", func() { set(k); u.change(); u.pop(parent) }})
			}
			u.optionTitle = name
			u.pop("options")
		})
	}
	toggle := func(title string, b *bool) {
		k, s := "circle", "关"
		if *b {
			k = "checked"
			s = "开"
		}
		parent := u.drawer
		add(k, title, s, func() {
			*b = !*b
			if b == &u.db.OfflineLyrics && u.lyrTrack != "" {
				u.loadLyrics(true)
			}
			u.change()
			u.pop(parent)
		})
	}
	switch u.drawer {
	case "job":
		return u.jobDetails()
	case "options":
		return u.optionTitle, u.choices
	case "lyrics":
		return u.lyricMenu()
	case "track", "video":
		t := u.menuTrack
		if u.drawer == "video" {
			add("download", "下载音乐视频", fmt.Sprintf("%dp", p.MVHeight), func() { u.requestDownload(nil, "", t.URL) })
			add("open", "在 Apple Music 打开", "", func() { u.fail(openExternal(t.URL)) })
			return t.Title, a
		}
		if j := u.panel.queueIndex - 1; j >= 0 && j < len(u.db.Queue) && ident(u.db.Queue[j]) == ident(t) {
			if j > 0 {
				add("moveup", "上移一位", "", func() { u.editQueue(j, 0) })
			}
			if j+1 < len(u.db.Queue) {
				add("movedown", "下移一位", "", func() { u.editQueue(j, 1) })
			}
			if j != u.db.Current && j != u.db.Current+1 {
				add("nextup", "移到下一首", "", func() {
					dst := u.db.Current + 1
					if j < u.db.Current {
						dst--
					}
					u.moveQueue(j, dst)
				})
			}
		} else {
			add("nextup", "插到下一首", "", func() {
				n := max(0, u.db.Current+1)
				u.insertQueue(n, t)
				u.change()
				u.notify("已设为下一首")
			})
			add("list", "加到队尾", "", func() { u.insertQueue(len(u.db.Queue), t); u.change(); u.notify("已加入播放队列") })
		}
		if t.AlbumURL != "" {
			add("disc", "查看专辑", t.Album, func() { u.navigate("search", t.AlbumURL) })
		}
		if t.Artist != "" {
			add("artist", "搜索艺人", "", func() { u.navigate("search", t.Artist) })
		}
		if t.URL != "" {
			add("plus", "加入云端资料库", "", func() { u.write("add", "", "", []T{t}) })
			add("addlist", "添加到播放列表", "", func() { u.playlists([]T{t}) })
			add("download", "下载", qualityTitle(p), func() { u.requestDownload([]T{t}, "", "") })
			add("online", "试听片段", "", func() { u.playAt(u.queueIndex(t), true) })
			add("open", "在 Apple Music 打开", "", func() { u.fail(openExternal(t.URL)) })
		}
		if u.panel.playlistRow && u.screen.Data.Editable && t.LibraryID != "" {
			add("remove", "从此歌单移出", "", func() { u.confirmRemoval([]T{t}) })
		}
		if path := u.local(t).Path; path != "" {
			if spec := u.local(t).Info; spec != "" {
				add("audio", spec, "", nil)
			}
			add("folder", "打开所在文件夹", "", func() { u.fail(openExternal(filepath.Dir(path))) })
			add("remove", "从本地列表移除", "保留文件", func() {
				for j, v := range u.db.Local {
					if v.Path == path {
						u.db.Local = append(u.db.Local[:j], u.db.Local[j+1:]...)
						break
					}
				}
				u.reindex()
				u.change()
			})
		}
		return t.Title, a
	case "lists":
		add("plus", "新建歌单", "", func() { u.create(u.selection) })
		for _, c := range u.listChoices {
			add("list", c.Title, "", func() { u.write("append", c.Title, c.ID, u.selection) })
		}
		return "选择播放列表", a
	case "detail":
		page := u.screen.Data
		url := first(page.URL, u.screen.Query)
		if !u.panel.hasQuality {
			add("audio", "下载音质", qualityTitle(p), gotoPop("quality"))
		}
		if page.Kind == "album" {
			add("disc", "检查音轨规格", "", func() { u.inspectAlbum(page) })
		}
		if (page.Kind == "album" || page.Kind == "playlist") && !strings.Contains(url, "/library/") {
			add("cloud", "加入资料库", "", func() { u.write("addAlbum", "", url, nil) })
		}
		if page.Kind == "artist" {
			add("download", "下载艺人全部专辑", "", func() {
				if u.officialOnly() {
					u.offlineListening(url)
					return
				}
				u.confirm("下载全部专辑", "将按所选音质加入艺人合集，可能占用较大空间。", func() { u.enqueue(nil, "", url) })
			})
		}
		if strings.HasPrefix(url, "https://") {
			add("open", "在 Apple Music 打开", "", func() { u.fail(openExternal(url)) })
		}
		return page.Title, a
	case "inspect":
		return "音轨规格", u.inspectActions()
	case "account", "playhelp", "service":
		return u.accountActions()
	case "import":
		add("music", "导入音频文件", "", func() {
			go func() {
				path, e := dialog.Pick(false)
				u.post(func() {
					if e != nil {
						u.fail(e)
					} else if path != "" {
						u.scan(path)
					}
				})
			}()
		})
		add("folder", "扫描音乐文件夹", "", func() { u.pickFolder() })
		return "导入音乐", a
	case "sort":
		return "排序方式", u.choices
	case "quality":
		for _, row := range [][3]string{{"hires", "ALAC 高解析度", fmt.Sprintf("最高 %d kHz", p.MaxHz/1000)}, {"alac", "ALAC 无损", "最高 48 kHz"}, {"atmos", "Dolby Atmos", "全景声"}, {"aac-lc", "AAC-LC", "立体声"}, {"aac", "AAC", "原生立体声"}, {"aac-binaural", "AAC 双耳混音", "适合耳机"}, {"aac-downmix", "AAC 立体声缩混", "空间音频转双声道"}} {
			k := "circle"
			if p.Quality == row[0] {
				k = "checked"
			}
			add(k, row[1], row[2], func() {
				u.db.Preferences.Quality = row[0]
				u.change()
				u.notify("下载音质 · " + row[1])
				u.backPop()
			})
		}
		pick("高解析度上限", strconv.Itoa(p.MaxHz), []string{"96000", "192000"}, []string{"96 kHz", "192 kHz"}, func(s string) { u.db.Preferences.MaxHz, _ = strconv.Atoi(s) })
		return "下载音质", a
	case "sound":
		return "播放音质与输出", u.soundActions()
	case "outputs":
		return "输出设备", u.outputActions()
	case "settings":
		prefs := &u.db.Preferences
		add("audio", "下载音质", qualityTitle(p), gotoPop("quality"))
		add("loud", "播放音质与输出", u.db.soundTitle(), gotoPop("sound"))
		add("folder", "下载目录", p.Folder, func() {
			go func() {
				s, e := dialog.Pick(true)
				u.post(func() {
					if e != nil {
						u.fail(e)
					} else if s != "" {
						prefs.Folder = s
						u.change()
					}
					u.pop("settings")
				})
			}()
		})
		add("online", "连接设置", first(u.portState, "本机"), gotoPop("service"))
		add("options", "文件、歌词与视频", "", gotoPop("advanced"))
		pick("语言", first(u.db.Language, "auto"), []string{"auto", "zh", "en"}, []string{"跟随系统", "简体中文", "English"}, func(s string) {
			u.db.Language = s
			locale.Set(s)
			u.types = nil
			u.stage.flow = verseLayout{}
			for _, stack := range [][]screen{u.history, u.future} {
				for i := range stack {
					if stack[i].canReload() {
						stack[i].Loading = true
					}
				}
			}
			if u.screen.canReload() {
				u.load("")
			}
		})
		pick("曲库地区", p.Region, strings.Fields("auto us cn hk tw jp gb sg kr ca au de fr in"), strings.Fields("跟随账号 美国 中国大陆 中国香港 中国台湾 日本 英国 新加坡 韩国 加拿大 澳大利亚 德国 法国 印度"), func(s string) {
			prefs.Region = s
			if u.screen.Key == "discover" || u.screen.Key == "charts" || u.screen.Key == "search" {
				u.screen.Offset = 0
				u.load("")
			}
		})
		toggle("减弱动效", &u.db.ReduceMotion)
		toggle("仅使用本地歌词", &u.db.OfflineLyrics)
		add("radio", "Apple Music 电台", "在官网打开", func() { u.fail(openExternal("https://music.apple.com/radio")) })
		add("plus", "导入音乐", "", gotoPop("import"))
		add("profile", "Apple Music 账户", "", gotoPop("account"))
		add("open", "打开数据目录", "", func() { u.fail(openExternal(u.dir)) })
		add("checked", "AM Hub", runtime.GOOS+" / "+runtime.GOARCH, nil)
		return "设置", a
	case "advanced":
		prefs := &u.db.Preferences
		num := func(name string, to *int, keys string) {
			pick(name, strconv.Itoa(*to), strings.Fields(keys), strings.Fields(keys), func(s string) { *to, _ = strconv.Atoi(s) })
		}
		str := func(name string, to *string, keys, names string) {
			ks := strings.Fields(keys)
			if ks[0] == "-" {
				ks[0] = ""
			}
			pick(name, *to, ks, strings.Fields(names), func(s string) { *to = s })
		}
		num("并行任务", &prefs.Parallel, "1 2 3 4 5")
		str("文件名", &prefs.Naming, "artist title name", "艺人-歌名 歌名-艺人 仅歌名")
		str("单曲归档", &prefs.Subdir, "none album artist source", "直接保存 按专辑 按艺人 按来源")
		toggle("写入封面与歌曲信息", &prefs.Tags)
		toggle("保存动态封面", &prefs.Motion)
		num("封面尺寸", &prefs.CoverSize, "1000 1500 3000 5000")
		str("歌词格式", &prefs.LyricFormat, "lrc ttml", "LRC TTML")
		str("歌词精度", &prefs.LyricType, "lyrics syllable-lyrics", "逐行 逐词")
		str("附加歌词", &prefs.Extra, "- translation pronunciation", "无 翻译 发音")
		str("另存一份", &prefs.Convert, "- flac wav mp3", "无 FLAC WAV MP3")
		num("MV 分辨率", &prefs.MVHeight, "1080 2160")
		str("MV 音频", &prefs.MVAudio, "aac ac3 atmos", "AAC AC-3 Atmos")
		pick("Atmos 码率", fmt.Sprint(p.AtmosMax), []string{"2448", "2768"}, []string{"448 kbps", "768 kbps"}, func(s string) { prefs.AtmosMax, _ = strconv.Atoi(s) })
		return "文件与媒体设置", a
	}
	return "", a
}
func (u *UI) jobChange(id string, fn func(*Task)) {
	if t := u.task(id); t != nil {
		fn(t)
		u.change()
	}
}

// A clean install can open the catalog item in Apple Music. Do not leave
// paused jobs behind when there is no service to process them.
func (u *UI) officialOnly() bool {
	return !u.serviceInstalled && u.portState == "" && !u.connection.starting
}

func (u *UI) offlineListening(link string) {
	if !strings.HasPrefix(link, "https://music.apple.com/") {
		link = "https://music.apple.com/library"
	}
	u.confirm("在 Apple Music 中离线收听", "打开 Apple Music 后，请在官方客户端中添加到资料库并下载。需要有效订阅。", func() { u.fail(openExternal(link)) })
}

func (u *UI) requestDownload(tracks []T, group, link string) {
	if !u.officialOnly() {
		u.enqueue(tracks, group, link)
		return
	}
	if link == "" {
		if len(tracks) == 1 {
			link = tracks[0].URL
		} else {
			link = first(u.screen.Data.URL, u.screen.Data.FullURL, u.screen.Query)
		}
	}
	u.offlineListening(link)
}

func (u *UI) batchLinks() {
	if u.officialOnly() {
		u.offlineListening("")
		return
	}
	u.ask("批量下载", "粘贴链接，多个链接用空格分隔", "", func(s string) {
		links := strings.Fields(s)
		if len(links) > 100 {
			u.notify("请一次提交不超过 100 条链接")
			return
		}
		for _, link := range links {
			if !strings.HasPrefix(link, "https://music.apple.com/") {
				u.notify("请使用 Apple Music 分享链接")
				return
			}
		}
		for _, link := range links {
			u.enqueue(nil, "", link)
		}
	})
}

func (u *UI) resumeJobs() {
	if u.portState == "" {
		u.pop("account")
		return
	}
	for j := range u.db.Jobs {
		t := &u.db.Jobs[j]
		if t.Status == "已暂停" {
			t.Status = "排队中"
			t.Job.Settings.Port = u.db.Preferences.Port
		}
	}
	u.change()
	u.schedule()
}
func jobGroup(t Task) int {
	switch t.Status {
	case "排队中", "进行中", "已暂停":
		return 1
	case "已完成":
		return 2
	default:
		return 3
	}
}
func (u *UI) jobDetails() (string, []action) {
	t := u.task(u.panel.jobID)
	if t == nil {
		return "下载详情", nil
	}
	song := t.Job.Track
	rows := []action{{"music", song.Title, "", nil}}
	if song.Artist != "" {
		rows = append(rows, action{"artist", song.Artist, "", nil})
	}
	if t.Job.Group != "" {
		rows = append(rows, action{"disc", t.Job.Group, "", nil})
	}
	rows = append(rows, action{"audio", "下载音质", qualityTitle(t.Job.Settings), nil}, action{"info", "任务状态", t.Status, nil})
	if t.Message != "" {
		rows = append(rows, action{"info", t.Message, "", nil})
	}
	if t.Status == "已完成" && song.Path != "" {
		if exists(song.Path) {
			rows = append(rows, action{"play", "播放本地文件", "", func() { u.playAt(u.queueIndex(song), false) }})
		}
		rows = append(rows, action{"folder", "打开所在文件夹", "", func() { u.openJobFolder(song.Path) }})
	}
	return "下载详情", rows
}
func (u *UI) openJobFolder(p string) {
	if p == "" {
		p = u.db.Preferences.Folder
	}
	if exists(p) {
		p = filepath.Dir(p)
	}
	u.fail(openExternal(p))
}

func (u *UI) jobsPage(v R, x, w, dy int) {
	var counts [4]int
	paused := false
	var visible []int
	for j, t := range u.db.Jobs {
		group := jobGroup(t)
		counts[group]++
		counts[0]++
		if t.Status == "已暂停" {
			paused = true
		}
		if u.panel.jobFilter == 0 || u.panel.jobFilter == group {
			visible = append(visible, j)
		}
	}
	cy := v.y + 46
	if v.h < 488 {
		cy = v.y + 34
	}
	edge := x + w
	heading := u.labelWidth(tr("下载"), 30, displayText)
	u.text(R{x, cy - 25, heading, 50}, "下载", 30, fg, true)
	state := "登录账户"
	if u.sessionSaved {
		state = "连接账户"
	}
	if u.connection.starting {
		state = "正在连接"
	}
	dot := dim
	if u.portState != "" {
		state = "服务已连接"
		dot = rgb(0x07836c)
	}
	badge := R{x + heading + 12, cy - 17, u.labelWidth(tr(state), 14, bodyText) + 30, 36}
	h := u.hot("engine", badge, "播放与下载服务")
	u.box(R{badge.x + 6, cy - 3, 8, 8}, 4, dot)
	c := sub
	if h.over {
		c = accent
	}
	u.text(R{badge.x + 22, badge.y, badge.w - 22, badge.h}, state, 14, c, false)
	if h.clicked {
		u.intent = func() { u.pop("account") }
	}
	u.button("jobfolder", R{edge - 38, cy - 20, 40, 40}, "folder", "打开下载目录", 21, sub, func() {
		p := u.db.Preferences.Folder
		if e := os.MkdirAll(p, 0755); e != nil {
			u.fail(e)
			return
		}
		u.fail(openExternal(p))
	})
	edge -= 52
	u.pill("batch", R{edge - 116, cy - 19, 116, 38}, "link", "粘贴链接", !paused, u.batchLinks)
	edge -= 126
	if paused {
		u.pill("goJobs", R{edge - 116, cy - 19, 116, 38}, "play", "继续下载", true, u.resumeJobs)
		edge -= 126
	}
	if edge-152 >= badge.x+badge.w+8 {
		u.qualityControl("jobQuality", R{edge - 152, cy - 18, 143, 36})
	}
	cy += 53
	left := x
	for j, tab := range []string{"全部", "未完成", "已完成", "失败与取消"} {
		tab = tr(tab)
		label := fmt.Sprintf("%s   %d", tab, counts[j])
		width := u.labelWidth(tab, 15, bodyText) + 30 + 8*len(strconv.Itoa(counts[j]))
		hit := u.hot("jobsTab"+strconv.Itoa(j), R{left - 6, cy - 19, width + 4, 42}, "")
		c := sub
		if u.panel.jobFilter == j {
			c = accent
			u.underline(R{left, cy + 21, width - 12, 2})
		} else if hit.over {
			c = fg
		}
		u.text(R{left, cy - 19, width, 37}, label, 15, c, j == u.panel.jobFilter)
		if hit.clicked {
			u.intent = func() { u.panel.jobFilter = j; u.screen.Offset = 0 }
		}
		left += width + 20
	}
	edge = x + w
	if counts[2]+counts[3] > 0 {
		u.button("jobclear", R{edge - 37, cy - 17, 36, 36}, "removeall", "清除已结束任务", 19, sub, func() {
			u.confirm("清除下载记录", "清除已完成、失败和已取消的记录，保留本地文件。", func() {
				var tasks []Task
				for _, t := range u.db.Jobs {
					if jobGroup(t) == 1 {
						tasks = append(tasks, t)
					}
				}
				u.db.Jobs = tasks
				u.panel.jobFilter = 0
				u.change()
			})
		})
		edge -= 42
	}
	if counts[1] > 0 {
		u.button("jobstop", R{edge - 37, cy - 17, 36, 36}, "stop", "取消所有下载", 20, sub, func() {
			u.confirm("停止下载", "取消所有未完成的任务？", func() {
				for i := range u.db.Jobs {
					cancelTask(&u.db.Jobs[i])
				}
				u.change()
			})
		})
	}
	cy += 24
	u.line(x, cy, x+w, cy, hair)
	area := R{0, cy + 1, u.W, v.y + v.h - cy - 1}
	if len(visible) == 0 {
		m := area.y + area.h/2
		sym := R{u.W/2 - 31, m - 81, 62, 62}
		u.box(sym, 31, mix(bg, accent, .09))
		u.icon(sym, "download", 30, accent)
		u.text(R{x, m - 6, w, 32}, []string{"还没有下载任务", "没有等待中的任务", "还没有完成的下载", "没有失败或取消的任务"}[u.panel.jobFilter], 19, fg, true, 1)
		if counts[0] == 0 {
			u.pill("jobExplore", R{u.W/2 - 62, m + 41, 124, 38}, "", "发现音乐", false, func() { u.navigate("discover", "") })
		}
		return
	}
	u.scroll("jobs", area, &u.screen.Offset, len(visible)*76+14, func(y int) {
		for j := max(0, (area.y-y)/76); j < len(visible); j++ {
			yy := y + j*76
			if yy >= area.y+area.h {
				break
			}
			task := u.db.Jobs[visible[j]]
			t, id := task.Job.Track, task.Job.ID
			row := R{x - 7, yy + 2, w + 14, 72}
			h := u.hot("job:"+id, row, "查看详情")
			if h.over {
				u.box(row, 10, base)
			}
			if h.clicked {
				u.intent = func() { u.panel.jobID = id; u.pop("job") }
			}
			u.cover(R{x, yy + 14, 48, 48}, 7, t.Cover)
			u.mediaText(R{x + 62, yy + 13, w*4/10 - 75, 25}, t.Title, 15, fg, true)
			u.mediaText(R{x + 62, yy + 39, w*4/10 - 75, 22}, first(t.Artist, task.Job.Group, task.Job.URL), 13, sub, false)
			u.text(R{x + w*4/10, yy, 128, 76}, qualityTitle(task.Job.Settings), 13, sub, true)
			l := x + w*4/10 + 130
			c := sub
			if task.Status == "失败" {
				c = red
			} else if task.Status == "已完成" {
				c = rgb(0x077858)
			} else if task.Status == "进行中" {
				c = accent
			}
			ym := yy + 13
			if task.Message == "" {
				ym += 12
			}
			u.text(R{l, ym, 160, 24}, task.Status, 14, c, true)
			u.text(R{l, yy + 39, x + w - 68 - l, 22}, task.Message, 12, sub, false)
			r := R{x + w - 42, yy + 18, 39, 39}
			switch task.Status {
			case "已完成":
				u.button("open:"+id, r, "folder", "打开文件夹", 19, sub, func() { u.openJobFolder(t.Path) })
			case "失败", "已取消", "已暂停":
				icon := "reload"
				if task.Status == "已暂停" {
					icon = "play"
				}
				u.button("retry:"+id, r, icon, "按原音质重试", 20, accent, func() {
					if u.portState == "" {
						u.pop("account")
						return
					}
					u.jobChange(id, func(t *Task) { t.Status = "排队中"; t.Message = ""; t.Job.Settings.Port = u.db.Preferences.Port })
					u.schedule()
				})
			default:
				u.button("cancel:"+id, r, "close", "取消下载", 18, sub, func() { u.jobChange(id, cancelTask) })
			}
			u.line(x+62, yy+75, x+w, yy+75, hair)
		}
	})
}
func cancelTask(t *Task) {
	switch t.Status {
	case "进行中":
		if t.cancel != nil {
			t.cancel()
		}
		t.Message = "正在停止"
	case "排队中", "已暂停":
		t.Status = "已取消"
		t.Message = ""
	}
}
