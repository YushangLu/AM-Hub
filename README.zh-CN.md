# AM Hub

[English](README.md) · **简体中文**

AM Hub 是一款用 Go 编写、使用 [Gio](https://gioui.org/) 直接绘制界面的原生桌面音乐播放器。它把 Apple Music 曲库浏览、本地音乐管理、同步歌词、播放队列、AutoMix 和下载任务集中在一个桌面应用中。界面由程序直接渲染，不依赖浏览器运行时、Electron 或 WebView。

![AM Hub「潮汐」全屏播放与同步歌词](docs/images/tide.png)

## 下载

Windows x64 版本发布在仓库的 [Releases 页面](https://github.com/YushangLu/AM-Hub/releases/latest)：

- **离线安装程序**：请求管理员权限，安装到 `Program Files\AM Hub`，创建快捷方式并登记卸载入口。
- **便携版 ZIP**：解压后直接运行 `AM Hub\AM Hub.exe`，无需安装。

两个资产都由 GitHub Actions 从源码重新构建，包含客户端、AMDL、固定版本的 wrapper-lite/QEMU 运行库以及 FFmpeg/FFprobe。安装程序未做商业签名，请先核对随附的 `SHA256SUMS.txt`。

## 主要特性

- **原生且流畅：** Go 与 Gio 直接完成窗口、绘制、文字排版、指针输入和动画；Windows 音频使用 WASAPI，其他系统使用 Oto。
- **Apple Music 曲库：** 浏览编辑精选、榜单、曲风、专辑、艺人、歌单与音乐视频；支持五类搜索以及粘贴 Apple Music 分享链接。
- **本地资料库：** 可导入单个文件或扫描整个文件夹。喜欢、最近播放和本地索引保存在本机；从索引移除歌曲不会删除音频文件。
- **完整的播放体验：** 持久队列、随机、循环、拖动排序、可选的 WASAPI 独占输出，以及彼此独立的在线播放与下载音质设置。连接配套服务后可选 AAC、ALAC 和 Dolby Atmos 音源。
- **AutoMix 智能混音：** 分析当前歌曲尾部与下一首前奏，在节拍接近时尝试对齐速度并调整交叠；只影响播放，不修改下载文件。
- **同步歌词：** 优先读取同名 LRC/TTML/TXT 与本地缓存，再使用已连接的服务和 LRCLIB。支持点击歌词跳转、逐曲校准、重新匹配、LRC 导出和仅本地模式。
- **两种全屏风格：** 「潮汐」支持左右滑动封面切歌；「唱片志」可以把封面当作唱片拖动定位。大播放页按需加载原始尺寸封面。
- **双语界面：** 界面可跟随系统或独立选择简体中文/English；曲库地区单独设置，不随界面语言改变。
- **下载任务：** 可查看、取消、重试任务，按任务选择输出偏好并把完成的文件加入本地资料库。授权下载需要可用的配套本机服务。

![AM Hub「唱片志」全屏播放](docs/images/vinyl.png)

## 功能一览

| 页面或模块 | 可以做什么 |
| --- | --- |
| 发现 | 编辑精选、新发行、歌单、视频、曲风和场景专题。 |
| 榜单 | 歌曲、专辑、歌单、视频、城市榜及每日/全球榜，支持按曲风筛选。 |
| 搜索 | 歌曲、专辑、艺人、歌单和音乐视频；支持分享链接解析和分页加载。 |
| 资料库 | 本地导入与扫描、喜欢、最近播放、云端资料库和可编辑歌单。 |
| 播放器 | 队列编辑、随机、循环、进度预览、听感音量曲线、AutoMix 与实际输出信号。 |
| 歌词 | 当前行高亮、点击定位、手动偏移、刷新、仅本地模式和 LRC 导出。 |
| 全屏播放 | 「潮汐」与「唱片志」、封面细节、手势定位和键盘操作。 |
| 下载 | 持久任务列表、取消/重试、格式、封面、歌词、命名与额外转码副本。 |

### 快捷键

| 按键 | 操作 |
| --- | --- |
| `F11` / `Esc` | 切换全屏 / 关闭最上层弹窗或页面 |
| `Space` | 播放或暂停 |
| `←` / `→` | 上一首或下一首 |
| `Shift` + `←` / `→` | 快退或快进五秒 |
| `Ctrl+K`（macOS 可用 `⌘K`） | 聚焦搜索框 |
| `Ctrl+L` / `Ctrl+Q` | 打开歌词 / 播放队列 |
| `Ctrl+S` | 切换随机播放 |
| `Alt` + `←` / `→` | 后退或前进历史页面 |

## 运行 AM Hub

可执行文件、下载的音乐和捆绑的第三方二进制不提交到 Git。Windows 用户请从 [Releases 页面](https://github.com/YushangLu/AM-Hub/releases/latest) 获取构建成品；也可以按[自行构建](#自行构建)从源码编译。完整的 Windows 离线包同时带上客户端及下文列出的外部工具。

AM Hub 是一个客户端。本地音乐、公开曲库浏览和可用的试听片段无需账号即可使用。**登录云端资料库、在线播放整曲和下载歌曲，需要另行提供的兼容本机服务，并取决于你的 Apple Music 账号权限。** 本仓库不包含订阅、账号凭据或受保护内容的解密组件。

## 依赖与运行组件

| 组件 | 用途 | 说明 |
| --- | --- | --- |
| Go 1.24+ | 从源码构建 | 桌面客户端模块由 `go.mod` 定义。 |
| [Gio](https://gioui.org/) 0.8.0 | 窗口、界面、文字、输入 | 通过 Go 模块引入，不需要浏览器运行时。 |
| [Oto](https://github.com/ebitengine/oto) 3.3.3 | 跨平台音频输出 | Windows 优先使用 WASAPI，Oto 作为回退。 |
| FFmpeg、FFprobe | 音频解码、PCM 输出、探测、封面与转码 | 放到可执行文件旁的 `tools` 目录或加入 `PATH`。 |
| AMDL（`amdl`） | 获得授权的在线整曲与下载 | 由仓库随附的 [`amdl/`](amdl/) Go 源码构建；放入 `tools` 或通过 `AMHUB_TOOLS` 指定。 |
| wrapper-lite / QEMU | 本机 Apple Music 账号、许可和歌单服务 | 可选但完整的在线播放、云端资料库和下载功能需要它；请仅使用可信的兼容版本。 |
| LRCLIB | 公开歌词匹配 | 仅在启用在线歌词且本地没有可用歌词时联网查询。 |

`.gitignore` 会排除可选的 `tools` 目录，避免把账号、会话、平台二进制或下载文件误提交到仓库。

## 自行构建

需要 **Go 1.24 或更新版本**。FFmpeg 和 FFprobe 必须位于 `PATH`，或放在构建产物旁的 `tools` 目录。Windows 的正常构建不需要 C 编译器。

### Windows

```powershell
go mod verify
go test ./...
go vet ./...
go build -trimpath -ldflags="-s -w -H windowsgui" -o "AM Hub.exe" .
go run icon_windows.go "AM Hub.exe"
```

客户端会在同级的 `tools` 目录中寻找 FFmpeg、FFprobe 和 AMDL；也可以用 `AMHUB_TOOLS` 指向可信的工具目录。

### macOS

安装 Xcode Command Line Tools 及 FFmpeg/FFprobe，然后在包含 `go.mod` 的目录运行 `go build -trimpath -o "AM Hub" .`。

### Linux

Ubuntu 24.04 请先安装构建与运行依赖：

```sh
sudo apt-get install build-essential pkg-config libwayland-dev libx11-dev libx11-xcb-dev \
  libxkbcommon-x11-dev libgles-dev libegl-dev libffi-dev libxcursor-dev \
  libvulkan-dev libasound2-dev libxfixes-dev fonts-noto-cjk ffmpeg
```

随后执行与上文相同的 `go mod verify`、测试、`go vet` 和 `go build -trimpath -o "AM Hub" .`。

需要真实音频设备、联网或私有服务的测试默认跳过，可按需开启。Windows 上 `AMHUB_TOOLS` 应填绝对路径；测试时可用 `AMHUB_HOME` 指定独立配置目录。

## 项目结构

```text
.
├── main.go, state.go, draw.go          窗口循环、应用状态、绘制基础
├── home.go, editorial.go, browse.go    发现、榜单、搜索与详情页
├── library.go, listening.go            资料库、队列与播放控制
├── stage.go, theatre.go, sleeve.go     播放页、全屏视图、封面细节
├── automix.go, sound.go, shuffle.go    播放偏好、混音与随机顺序
├── account.go, signin.go               账号状态与登录界面
├── internal/
│   ├── catalog/                        Apple Music 曲库、资料库和歌单客户端
│   ├── engine/                         外部工具、本机服务与下载管道
│   ├── player/                         FFmpeg 解码、WASAPI/Oto、歌词与 AutoMix
│   ├── model/                          Track、Page、Settings、Job 等共享模型
│   ├── locale/                         简体中文与英文文案
│   ├── dialog/                         系统原生文件对话框
│   └── appicon/                        应用图标写入工具
├── cmd/library/                        虚拟机内的资料库桥接程序
├── cmd/guestbuild/                     构建本机服务镜像的辅助程序
├── amdl/                               配套播放与下载引擎源码
├── packaging/windows/                  安装器、包装器和离线包构建脚本
├── .github/workflows/release.yml       标签触发的 Windows 构建与 GitHub Release 任务
├── docs/images/                        README 使用的界面截图
└── THIRD-PARTY.txt                     第三方组件声明
```

`internal/catalog` 不依赖界面；`internal/engine` 启动并管理外部程序及其结果；`internal/player` 负责 PCM 解码和音频设备。`state.go` 调度后台工作，并把结果交回 Gio 界面线程。

## 发布构建

推送形如 `v2026.12.21` 的标签会启动 [`.github/workflows/release.yml`](.github/workflows/release.yml) 中的 Windows 任务。工作流从仓库根目录构建 AM Hub、从 `amdl/` 构建 AMDL，还原固定版本的 wrapper-lite 运行依赖，安装 FFmpeg 7.1，编译默认管理员的安装程序，检查嵌入清单及便携包，上传工作流工件，并把安装程序、便携 ZIP、`INSTALL.txt` 和 `SHA256SUMS.txt` 发布到 GitHub Releases。

工作流使用仓库作用域的 `GITHUB_TOKEN` 和 `contents: write`，仓库中不保存个人访问令牌或账号凭据。运行依赖资产与 FFmpeg 源码在打包前都会校验固定的 SHA-256。

## 配置与数据

| 项目 | 位置或环境变量 |
| --- | --- |
| 用户配置目录 | Windows 下为 `%APPDATA%\AM Hub`；若已有兼容的 `%APPDATA%\MusicDL`，为延续旧配置可能继续沿用。 |
| 独立测试配置 | `AMHUB_HOME` |
| 外部工具 | 可执行文件旁的 `tools`，或 `AMHUB_TOOLS` |
| 设置与本地索引 | 配置目录中的 `music.json` |
| 封面与歌词缓存 | 配置目录下的 `covers/`、`lyrics/` |
| 播放登录与会话 | 配置目录下的 `wrapper/`，请勿分享或提交。 |

程序会先写临时文件再替换 `music.json`；读取旧配置失败时会进入只读模式，避免覆盖个人数据。从本地列表移除歌曲不会删除磁盘上的音频文件。

## 使用范围、隐私与法律说明

- AM Hub 是独立项目，与 Apple 没有隶属关系。请仅访问和使用你有权使用的媒体与服务。
- 公开曲库和试听片段的可访问性取决于地区与网络。在线整曲、下载和云端资料库操作需要有效订阅、正确地区以及可用的配套本机服务。
- 音质选项表示偏好，实际输出取决于音源、解码器、蓝牙/音频设备及操作系统；支持 Dolby Atmos 音源并不保证每个设备都能输出对象音频。WASAPI 独占仅适用于 Windows。
- 开启「仅使用本地歌词」可关闭在线歌词匹配。分享诊断信息前，请移除个人配置、缓存与会话文件。
- 第三方组件遵循各自的许可证，详见 [THIRD-PARTY.txt](THIRD-PARTY.txt) 以及外部工具随附的许可文件。

## 致谢

AM Hub 认可并支持 [LINUX DO](https://linux.do/) 社区。感谢每一位分享技术经验、耐心解答问题的社区成员。

使用 [Go](https://go.dev/) 和 [Gio](https://gioui.org/) 构建。项目参考了 [musicdl](https://github.com/CharlesPikachu/musicdl) 与 [apple-music-downloader](https://github.com/zhaarey/apple-music-downloader)。感谢所有被引用与随附开源组件的维护者。
