# AM Hub v2026.12.27.1 · Windows x64

## 中文

- **全屏歌词** 当前句在原位展开，下一句提前出现。封面取色的光带随低频和鼓点变化。滚轮或拖动可查找歌词，点击跳转，停下后自动回到当前句。按 F11 进入，Esc 退出。
- **账号连接** 本机服务改用 VirtIO 网卡，有条件时优先尝试 WHPX 加速，保留 TCG 后备。本机三轮空白测试中，服务首次响应时间的中位数从 11.87 秒降至 2.73 秒。此数据不含 Apple 账号验证和网络请求耗时。
- **曲库排序** 歌曲、专辑、播放列表和艺人可按当前页面提供的名称、日期、曲目数等字段排序。“播放全部”沿用显示顺序，原歌单保持不变。
- **AutoMix** 共享输出下按节拍选择交接点，分别处理低、中、高频。下一首的高频可以先进入，低频稍后交接。节奏不明确时采用较保守的过渡。

已有安装可直接运行新版离线安装程序更新。便携版解压即可用。若本机服务遇到启动问题，可按 `INSTALL.txt` 设置 `AMHUB_COMPAT_VM=1`，切回 TCG 和 e1000。

[修改文件、设置与验证方法](https://github.com/YushangLu/AM-Hub/blob/v2026.12.27.1/docs/releases/v2026.12.27.1.md) · [对比上一版](https://github.com/YushangLu/AM-Hub/compare/v2026.12.23.2...v2026.12.27.1)

## English

- **Full-screen lyrics** reveal the current line in place with a preview of the next line. Ribbons take their colors from the artwork and respond to bass and drum hits. Scroll or drag to browse, click to seek, or pause browsing to resume following the song. Use F11 to enter and Esc to leave.
- **Account startup** uses VirtIO networking, tries WHPX when available and keeps TCG as a fallback. In three paired tests on one PC, the median time to the first local service response fell from 11.87 to 2.73 seconds. This measures a blank guest before Apple sign-in.
- **Sorting** now covers songs, albums, playlists and artists. Available fields depend on the view. Play All follows the visible order and leaves the original playlist intact.
- **AutoMix** uses beat timing and separate bass, midrange and treble transitions in shared mode. When the rhythm is unclear, it keeps the transition conservative.

Run the offline installer to update in place, or extract the portable ZIP. If the local service fails to start, launch AM Hub with `AMHUB_COMPAT_VM=1` to use TCG and e1000.

[Changes since v2026.12.23.2](https://github.com/YushangLu/AM-Hub/compare/v2026.12.23.2...v2026.12.27.1)
