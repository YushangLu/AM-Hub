# AM Hub v2026.12.21.1 · Windows x64

本次修复英文界面遮挡、详情页大图加载失败和最小化后播放中断。无需更改现有设置。以下文件路径均相对于源码根目录。

Windows 10/11 x64 用户可以选择离线安装程序（需管理员权限）或便携版 ZIP（解压后运行 `AM Hub\AM Hub.exe`）。两个版本均包含运行组件。安装程序未做商业代码签名，运行前请使用 `SHA256SUMS.txt` 核对下载文件。安装步骤和账户要求见 `INSTALL.txt`。

## 英文界面和控件遮挡

- `internal/locale/english.go`、`internal/locale/locale.go` 补齐分类、年代、曲风、下载进度、音频输出和连接提示的英文。拆开翻译含多个状态的提示，保留歌曲、歌手、用户歌单名和路径原文。
- `controls.go`、`state.go` 在切换语言时刷新当前在线页面。前进或后退到旧页面时再按新语言加载，保留原曲库地区。
- `draw.go`、`browse.go`、`controls.go` 改为按实际文字宽度分配空间，为搜索快捷键、下载页状态圆点、按钮和图标预留位置。按钮放不下时先缩小字号、隐藏图标，仍放不下时悬停可查看完整文字。
- `editorial.go`、`home.go`、`library.go` 修正推荐区、榜单标题与地区标签间距。`listening.go`、`stage.go`、`panels.go` 调整播放队列、歌词页签和面板中的文字布局。

## 专辑、播放列表和歌手大图

- `internal/catalog/resources.go`、`internal/catalog/editorial.go` 统一解析图片地址，兼容大小写混用的转义占位符。主图地址缺失时尝试编辑方提供的方图、订阅封面或歌手大图。
- `art.go`、`sleeve.go` 保留地址中的转义路径、复合后缀和查询参数。常规图片失败时尝试 512 像素版本和 400 像素 JPEG。高清图增加 1200 像素 JPEG 备选。遇到限流即停止本轮请求，停留在页面时约一分钟后重试。取消已淘汰的请求，避免旧结果覆盖新图。
- `main.go` 避免同一画面中的图片互相挤出缓存。`state.go`、`transitions.go`、`library.go`、`playlist_art.go` 保留入口卡片的图，详情缺图时优先复用，再从本页专辑或歌曲中选取替代封面。私人歌单继续使用独立的会话缓存。

## 最小化后停止切歌

- `main.go` 过去只在绘制窗口时处理歌曲结束、下一首载入和 AutoMix 交接。Windows 最小化后可能暂停绘制，导致队列停在上一首。现在播放、缓冲或等待保存期间，如没有新画面，事件循环会按约 120 毫秒的间隔继续处理这些工作。前台和后台使用同一套切歌逻辑，避免恢复窗口时重复处理曲尾。
- 播放或缓冲期间不触发五分钟空闲断开。无需修改语言、自动混音、循环、系统电源或后台权限设置，也无需清空封面缓存。

## 验证范围

Windows x64 上 `go vet` 通过。全套回归中 97 项顶层测试通过，14 项可选测试跳过，0 项失败。另用英文配置单独启动根目录的测试程序，确认能够加载公开封面并正常退出。`--check-window` 首帧检查和 `--check-media` 的 AAC、ALAC 读取及跳转检查均通过，媒体自检使用本机 FFmpeg 和 FFprobe。

- `locale_test.go` 检查英文状态及重点控件在 820、902、1040、1320 逻辑像素宽度和 100%、125%、150%、200% 缩放下的布局。
- `art_test.go`、`internal/catalog/artwork_test.go` 覆盖图片地址、请求失败、损坏图片、缓存与详情回退。另用公开曲库中的 Coldplay、Parachutes 和 Coldplay Essentials 检查三类图片。
- `background_test.go`、`background_windows_test.go` 使用隔离配置检查无绘制时的队列推进和保存，并通过本地静音音轨验证顺序播放与 Windows 最小化时的 AutoMix 交接。最后一轮每秒采样一次，30 次均处于最小化状态，观察期间没有新画面，队列从第一首推进到第三首。未使用个人账号长时间播放订阅整曲，未模拟系统睡眠或断网。

## Windows release

Choose the offline installer (administrator access required) or extract the portable ZIP and run `AM Hub\AM Hub.exe` on Windows 10/11 x64. Both include the runtime components. The installer is unsigned. Verify your download against `SHA256SUMS.txt` before running it. No settings changes or cache reset are needed.

- **English UI.** Added translations for categories, download progress and playback status. Online pages refresh after a language change. Headings, status badges, search hints and playback tabs now use measured text widths.
- **Artwork.** Fixed encoded artwork URLs and compound file suffixes. Added alternative image sizes, retries and fallback to the original card or related collection artwork. Private playlists keep their session-scoped cache.
- **Background playback.** Queue advancement, pending loads, AutoMix handoffs and saving can continue when Windows stops drawing the window. Active playback and buffering prevent the idle disconnect.

Checks covered four widths and four scale factors, public catalog art, simulated image failures and silent local tracks with no frames or a minimized window. Long-running subscriber playback was outside this test.

[本次源码变更 / Full changelog](https://github.com/YushangLu/AM-Hub/compare/v2026.12.21...v2026.12.21.1)
