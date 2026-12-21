# AM Hub 2026.12.21

## 中文

AM Hub 原生桌面音乐播放器的首个 GitHub Actions 构建版本。界面由 Go 与 Gio 直接绘制，支持本地资料库、Apple Music 公开曲库、同步歌词、队列、AutoMix、全屏播放与下载任务。

本次发布包含：

- **Windows x64 离线安装程序**：默认以管理员身份安装到 `Program Files\AM Hub`，提供开始菜单、可选桌面快捷方式和卸载入口。
- **Windows x64 便携版**：解压后直接运行 `AM Hub\AM Hub.exe`。
- **完整运行组件**：安装包已包含 AM Hub、由 `amdl/` 源码构建的 AMDL、wrapper-lite/QEMU 运行库以及 FFmpeg/FFprobe 7.1，不要求目标电脑预装 Go、Python、WebView 或 FFmpeg。
- `SHA256SUMS.txt`：两个压缩包的 SHA-256 校验值。

系统要求：Windows 10/11 x64。安装包未做商业代码签名，首次启动可能出现 SmartScreen 提示；请先核对校验值。安装程序会请求 UAC 管理员权限。

本地音乐、公开曲库和可用试听无需登录。云端资料库、在线整曲、下载以及 MV 仍需要有效的 Apple Music 订阅、地区权限和配套本机服务登录。本发布不包含账号、订阅、个人配置或已下载音乐。完整说明见仓库中的 [README.zh-CN.md](README.zh-CN.md) 和随包 `INSTALL.txt`。

## English

The first GitHub Actions-built release of AM Hub, a native desktop music player written in Go with a Gio interface. It includes a local library, public Apple Music catalog, synchronized lyrics, queue, AutoMix, full-screen players and download tasks.

Assets in this release:

- **Windows x64 offline installer**: installs for all users under `Program Files\AM Hub` with a start-menu shortcut, optional desktop shortcut and uninstall entry. It requests administrator approval through UAC.
- **Windows x64 portable archive**: extract it and run `AM Hub\AM Hub.exe`.
- **Complete runtime payload**: the installer bundles AM Hub, AMDL built from the `amdl/` source, the wrapper-lite/QEMU runtime, and FFmpeg/FFprobe 7.1. Target machines do not need to preinstall Go, Python, a WebView runtime or FFmpeg.
- `SHA256SUMS.txt`: SHA-256 checksums for both archives.

Requires Windows 10/11 x64. The installer is not commercially code-signed, so SmartScreen may warn on first launch; verify the checksums first. The installer requests UAC administrator approval.

Local music, the public catalog and available previews need no sign-in. Cloud-library access, full-track streaming, downloads and music videos still require a valid Apple Music subscription, regional availability and a compatible signed-in local service. No account, subscription, personal profile or downloaded music is included. See [README.md](README.md) and the bundled `INSTALL.txt` for details.
