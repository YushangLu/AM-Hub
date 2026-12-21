# AM Hub

[English](README.md) · [项目结构和依赖](../../项目说明.md)

AM Hub 是一款用 Go 和 Gio 开发的原生桌面音乐播放器，支持 Windows、macOS 和 Linux。你可以浏览 Apple Music 曲库、整理本地音乐、跟随同步歌词听歌。应用直接绘制界面，无需浏览器运行环境。

![潮汐全屏播放与同步歌词](docs/images/tide.png)

## 开始使用

双击项目主目录中的 `AM Hub.exe`。本地音频读取与播放需要系统能找到 FFprobe 和 FFmpeg。

打开 **资料库 → 本地音乐 → 导入音乐**，可以选择音频文件或扫描整个文件夹。播放本地音乐无需登录。点击搜索框可以浏览分类，也可以直接粘贴 Apple Music 分享链接。

在 **设置 → 偏好 → 语言** 选择跟随系统、简体中文或 English。默认跟随系统，中文环境使用简体中文，其余环境使用英文。切换后立即生效。曲库地区单独设置，决定可用内容。

## 常用功能

| 页面 | 可以做什么 |
| --- | --- |
| 发现 | 浏览编辑精选、新发行、歌单和视频，点击栏目标题查看更多。 |
| 榜单 | 在歌曲、专辑、歌单、视频、城市榜和地区榜之间切换，也可以按曲风筛选。 |
| 资料库 | 管理本地喜欢、最近播放和导入的音乐。连接账户后可查看云端内容、编辑有权限的播放列表。 |
| 播放器 | 随机播放、循环、拖动排序、使用 AutoMix 混音过渡。点击同步歌词跳到对应时间。 |
| 全屏 | 「潮汐」支持左右滑动封面切歌。「唱片志」可以沿唱片拖动定位。轻点封面或顶部开关切换风格。 |
| 下载 | 查看任务，连接兼容服务后选择格式。在线播放与下载的音质设置互相独立。 |

![唱片志的黑胶唱片、唱臂和歌词](docs/images/vinyl.png)

### 快捷键

| 按键 | 操作 |
| --- | --- |
| F11 / Esc | 切换全屏 / 逐层关闭面板 |
| 空格 | 播放或暂停 |
| ← / → | 上一首或下一首 |
| Shift + ← / → | 快退或快进五秒 |
| Ctrl + K（macOS 可用 ⌘ K） | 聚焦搜索 |
| Ctrl + L / Ctrl + Q | 歌词 / 播放队列 |
| Ctrl + S | 切换随机播放 |

## 功能范围与隐私

公开曲库与可用的试听片段需要联网。要连接云端资料库，请在程序内选择「Apple Music 账户」。本机服务负责登录和会话恢复。在线整曲、下载和云端操作取决于服务、授权与曲库地区。音质选项表示偏好，实际输出取决于音源、解码器和音频设备。WASAPI 独占仅适用于 Windows。

通过 **设置 → 打开数据目录** 查看配置。请妥善保管个人配置与会话文件。从本地列表移除歌曲会保留音频文件。开启「仅使用本地歌词」可关闭在线歌词匹配。

AM Hub 是独立项目，与 Apple 没有隶属关系。请仅访问自己有权使用的媒体和服务。

## 自行构建

需要 Go 1.24 或更高版本。自行构建时需将 FFmpeg 和 FFprobe 加入 PATH，或放到可执行文件旁的 `tools` 目录中。macOS 需安装 Xcode 命令行工具。Ubuntu 24.04 请先安装以下依赖。

```sh
sudo apt-get install build-essential pkg-config libwayland-dev libx11-dev libx11-xcb-dev \
  libxkbcommon-x11-dev libgles-dev libegl-dev libffi-dev libxcursor-dev \
  libvulkan-dev libasound2-dev libxfixes-dev fonts-noto-cjk ffmpeg
```

在包含 `go.mod` 的主程序源码目录运行测试并构建当前平台的程序。

```sh
go mod verify
go test ./...
go vet ./...
go build -trimpath -o "AM Hub" .
```

Windows 在 PowerShell 中运行以下命令可生成带图标的图形程序。

```powershell
go build -trimpath -ldflags="-s -w -H windowsgui" -o "AM Hub.exe" .
go run icon_windows.go "AM Hub.exe"
```

可通过 `AMHUB_HOME` 指定独立测试配置，通过 `AMHUB_TOOLS` 指定配套服务和下载工具目录。播放用的 FFmpeg 与 FFprobe 可放在程序旁的 `tools` 目录或加入系统 PATH。

## 致谢

使用 Go 和 [Gio](https://gioui.org/) 构建。项目参考了 [musicdl](https://github.com/CharlesPikachu/musicdl) 和 [apple-music-downloader](https://github.com/zhaarey/apple-music-downloader)。依赖许可请见[第三方声明](THIRD-PARTY.txt)。
