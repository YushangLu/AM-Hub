# AM Hub v2026.12.28.1 · Windows x64

## 中文

**播放中也可以换耳机和音箱了。** 点击播放器的音质标识，或打开 **设置 → 播放音质与输出 → 输出设备**。

- **跟随系统** 是默认选项。在 Windows 切换默认输出后，正在播放的歌曲会转到新设备。暂停时切换，恢复播放前会重新确认设备。
- **只为 AM Hub 选择设备** 可以把音乐固定到耳机或音箱。选择会保存在本机，不会修改 Windows 或其他应用的输出设置。新接入的设备可用列表右上角的刷新按钮查找。
- **切换时保留进度**，包括暂停状态、播放队列、歌词时间轴和 AutoMix 的两路音频。独占模式会在新设备上重新协商格式，不支持时回到共享模式。修复了部分独占设备在曲尾等待、无法自动切到下一首的问题。

**请注意**，指定设备断开时，AM Hub 会暂用 Windows 默认输出，声音可能转到扬声器。重新连接后会自动尝试切回。选择“跟随系统”可取消固定设备。

[修改文件和测试记录](https://github.com/YushangLu/AM-Hub/blob/v2026.12.28.1/docs/releases/v2026.12.28.1.md) · [对比上一版](https://github.com/YushangLu/AM-Hub/compare/v2026.12.27.1...v2026.12.28.1)

## English

**Switch headphones or speakers during playback.** Click the quality badge, or open **Settings → Playback & output → Output device**.

- **System default** follows the Windows output during playback. If you change devices while paused, AM Hub checks again before resuming.
- **Choose a specific device** to route AM Hub independently. The choice is saved locally. Use the refresh button to find newly connected devices.
- Switching preserves the track position, pause state, queue, synchronized lyrics and both AutoMix streams. Exclusive mode negotiates the format again and falls back to shared mode when needed. This update also fixes a stall at the end of a track on some exclusive endpoints.

If your chosen device disconnects, sound may play through the Windows default speakers until the device returns. Choose **System default** to remove the preference.

[Changes since v2026.12.27.1](https://github.com/YushangLu/AM-Hub/compare/v2026.12.27.1...v2026.12.28.1)
