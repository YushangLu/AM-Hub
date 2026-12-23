# AM Hub v2026.12.23.1 · Windows x64

按 **F11** 进入沉浸式播放，按 **Esc** 恢复原来窗口的大小、位置和最大化状态。静置约 3 秒后，播放和退出控件一起淡出。移动鼠标、触摸或按键即可唤回。

Windows 10/11 x64 用户可以选择离线安装程序（需管理员权限）或便携版 ZIP（解压后运行 `AM Hub\AM Hub.exe`）。两个版本均包含运行组件。安装程序未做商业代码签名，运行前请使用 `SHA256SUMS.txt` 核对下载文件。安装步骤和账户要求见 `INSTALL.txt`。

## 播放与歌词

- 光带从当前封面取色，随实际播放的低频、高频和节奏缓慢起伏。去掉叠加噪点，强拍经过平滑处理。可通过已有的“减少动效”设置关闭动态效果。
- 当前歌词沿字形渐变高亮。增强 LRC 和带时间的 TTML 片段使用原始词时间，只有行时间的歌词按行估算。滚轮或拖动可以浏览，点击可定位，约 4 秒后恢复跟唱。
- 中英文歌名、换行歌词和双语译文按实际字形排版。中文和英文主歌词优先使用本机安装的方正姚体和 Century Gothic Bold，缺少字体时自动回退。无需安装额外字体。

## 代码和设置

| 文件 | 变更 |
| --- | --- |
| internal/desktop 下的 fullscreen_windows.go、fullscreen_other.go、run.go、theatre.go | 全屏切换、窗口恢复、控件淡出和输入处理，移除程序内置的 99 MiB Go 内存软上限。 |
| theatre_art.go、resonance.go、stage.go、listening.go | 封面取色、曲线分层与阻尼、播放控制和歌词滚动。 |
| theatre_type.go、theatre_ink.go、draw.go、motion.go、internal/locale/english.go | 字体选择、长句排版、动态高光和英文提示。 |
| renderer_windows.go、art.go、sleeve.go、playlist_art.go | 复用绘制资源，释放闲置缓存。接电且未开启节电模式时创建图形设备优先选高性能适配器，可能增加独显功耗。电池供电启动时使用系统默认适配器。 |
| internal/player 下的 player.go、levels.go、lyrics.go、lyric_source.go | 从已有音频流提取能量，按播放时钟驱动画面，保留词时间及缓存。 |

## 验证与限制

Windows 2560×1440、150% 缩放下验证了普通窗口和最大化窗口的进入、退出与恢复，以及本地音频播放。101 项测试通过，18 项条件测试跳过。触控通过模拟输入验证。双语曲目控件隐藏后，主进程专用工作集约 152–155 MB，切换时更高。没有设置 150 MB 硬上限，实际占用受封面尺寸、字体和显卡驱动影响。

## Windows release

Press **F11** to open the immersive player and **Esc** to restore the previous window. The artwork sets the palette and the music drives the ribbons. Move the mouse, touch the screen or press a key to reveal the controls. Scroll or drag to browse lyrics. Highlights follow word timings when available and use line timing otherwise.

The built-in 99 MiB Go memory limit has been removed. Memory usage can exceed 150 MB. On AC power, the app may use a dedicated GPU when battery saver is off.

[完整更新说明 / Full update notes](https://github.com/YushangLu/AM-Hub/blob/v2026.12.23.1/docs/releases/v2026.12.23.1.md) · [本次源码变更 / Compare](https://github.com/YushangLu/AM-Hub/compare/v2026.12.21.1...v2026.12.23.1)
