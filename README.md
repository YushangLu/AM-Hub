# AM Hub

[简体中文](README.zh-CN.md)

AM Hub is a native music player for Windows, macOS and Linux. Browse the Apple Music catalog, build a queue from local music and follow synchronized lyrics. Go and Gio draw the interface directly, without a browser runtime.

![Tide with a landscape cover and synchronized lyrics](docs/images/tide.png)

## Start listening

Open `AM Hub.exe` in the project folder. Local audio playback and file inspection require FFmpeg and FFprobe.

Go to **Library → Local → Import** to choose audio files or scan a folder. No account is needed for local music. Click the search field to browse categories or paste an Apple Music link.

**Settings → Preferences → Language** offers System default, 简体中文 and English. Chinese system languages select Simplified Chinese. Other languages select English. Changes take effect immediately. Storefront selection is separate and determines catalog availability.

## What you can do

| View | Controls |
| --- | --- |
| Discover | Browse editorial collections, new releases, playlists and videos. Select a heading to open its collection. |
| Charts | Switch between songs, albums, playlists, videos, city charts and regional top lists. Filter by genre. |
| Library | Manage local favorites, listening history and indexed music. Use a connected account to view cloud music and manage eligible playlists. |
| Player | Shuffle, repeat, reorder the queue and use AutoMix for overlapping transitions. Click a synced lyric to seek. |
| Full screen | Choose Tide or Vinyl. Swipe the cover in Tide to skip tracks, or drag around the record in Vinyl to seek. |
| Downloads | Review tasks and select a preferred format when a compatible service is available. Download quality and streaming quality are independent. |

![Vinyl with the record, tonearm and lyric controls](docs/images/vinyl.png)

### Keyboard shortcuts

| Key | Action |
| --- | --- |
| F11 / Esc | Toggle full screen / close the frontmost panel |
| Space | Play or pause |
| ← / → | Previous or next track |
| Shift + ← / → | Seek five seconds |
| Ctrl + K (⌘ K on macOS) | Focus search |
| Ctrl + L / Ctrl + Q | Lyrics / queue |
| Ctrl + S | Toggle shuffle |

## Scope and privacy

The public catalog and available previews require a network connection. Open **Apple Music Account** in the app to connect your cloud library through the local service. Full tracks, downloads and library actions depend on your service, permissions and region. Actual output depends on the source, decoder and device. WASAPI exclusive mode is available on Windows.

Use **Settings → Open data folder** to locate your profile. Keep personal settings and session files private. Removing an entry from the local library leaves the file on disk. Turn on **Local lyrics only** to disable online matching.

AM Hub is an independent project, unaffiliated with Apple. Use only media and services you are authorized to access.

## Build from source

Use Go 1.24 or later. Source builds need FFmpeg and FFprobe on PATH or in a sibling `tools` directory. On macOS install Xcode Command Line Tools. On Ubuntu 24.04 install the native build dependencies first.

```sh
sudo apt-get install build-essential pkg-config libwayland-dev libx11-dev libx11-xcb-dev \
  libxkbcommon-x11-dev libgles-dev libegl-dev libffi-dev libxcursor-dev \
  libvulkan-dev libasound2-dev libxfixes-dev fonts-noto-cjk ffmpeg
```

Run the tests and build for your host in the directory containing `go.mod`.

```sh
go mod verify
go test ./...
go vet ./...
go build -trimpath -o "AM Hub" .
```

For a Windows GUI build with the application icon, use PowerShell.

```powershell
go build -trimpath -ldflags="-s -w -H windowsgui" -o "AM Hub.exe" .
go run icon_windows.go "AM Hub.exe"
```

Use `AMHUB_HOME` for an isolated test profile and `AMHUB_TOOLS` to locate the local service and download tools. For playback, put FFmpeg and FFprobe in the sibling `tools` folder or on PATH.

## Acknowledgments

Built with [Gio](https://gioui.org/) and Go. Project references include [musicdl](https://github.com/CharlesPikachu/musicdl) and [apple-music-downloader](https://github.com/zhaarey/apple-music-downloader). See [third-party notices](THIRD-PARTY.txt) for dependency licenses.
