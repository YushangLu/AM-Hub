# AM Hub v2026.12.23.2 · Windows x64

## 中文

本次是 **Windows 安装体验的修复更新**，应用功能和 v2026.12.23.1 相同。

- 安装新版时，安装向导会识别已有的 AM Hub 安装，在欢迎页显示已安装版本和目标版本；就绪页的主按钮显示 **更新**，不再按首次安装对待。
- 更新会沿用原来的安装目录、开始菜单组、界面语言、快捷方式和桌面图标选择，不再强制回到默认目录。
- 程序文件在原位置替换，卸载登记和“应用和功能”中的版本号随之更新。个人设置、下载的音乐、歌词和封面缓存以及本地资料库不会删除。
- 仍为默认管理员安装，包含 AM Hub、AMDL、wrapper-lite/QEMU 和 FFmpeg/FFprobe。建议更新前关闭正在运行的 AM Hub；安装器也会检测并提示关闭占用文件的程序。

已经安装过旧版本的用户直接下载并运行新的离线安装程序即可；便携版 ZIP 仍保持解压即用。

完整的原因、修改位置与验证记录见[本次更新说明](https://github.com/YushangLu/AM-Hub/blob/v2026.12.23.2/docs/releases/v2026.12.23.2.md)。

## English

This is a **Windows installer experience fix**. Application features are the same as v2026.12.23.1.

- When a newer installer starts, it recognizes the existing AM Hub installation, shows the installed and target versions on the welcome page, and changes the ready-page action to **Update** instead of presenting a first-time install.
- Updates reuse the existing installation folder, Start-menu group, UI language, shortcuts and desktop-icon choice. A custom installation folder is no longer reset to the default.
- Application files are replaced in place, and the uninstall registration and version shown in Apps & features are updated. Personal settings, downloaded music, lyric and cover caches, and the local library are preserved.
- The installer remains administrator-level and still bundles AM Hub, AMDL, wrapper-lite/QEMU and FFmpeg/FFprobe. Close any running AM Hub before updating; Setup also checks for and prompts about processes holding locked files.

Existing users can download and run the new offline installer directly. The portable ZIP remains extract-and-run.

Sources and verification details: [v2026.12.23.2 release notes](https://github.com/YushangLu/AM-Hub/blob/v2026.12.23.2/docs/releases/v2026.12.23.2.md).

[Previous release: v2026.12.23.1](https://github.com/YushangLu/AM-Hub/releases/tag/v2026.12.23.1) · [本次源码变更 / Compare](https://github.com/YushangLu/AM-Hub/compare/v2026.12.23.1...v2026.12.23.2)
