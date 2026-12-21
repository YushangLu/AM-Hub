# AM Hub

**English** · [简体中文](README.zh-CN.md)

AM Hub is a native desktop music player written in Go with a [Gio](https://gioui.org/) interface. It brings Apple Music catalog browsing, your local music library, synchronized lyrics, queue management, AutoMix and download tasks into one desktop app. The interface is drawn directly by the application; no browser runtime, Electron or WebView is required.

![AM Hub Tide full-screen player with synced lyrics](docs/images/tide.png)

## Download

Windows x64 builds are published on the repository's [Releases page](https://github.com/YushangLu/AM-Hub/releases/latest):

- **Offline installer** — requests administrator approval, installs under `Program Files\AM Hub`, creates shortcuts and registers an uninstaller.
- **Portable ZIP** — extract and run `AM Hub\AM Hub.exe` without installing.

Both assets are rebuilt from source by GitHub Actions and include the client, AMDL, the pinned wrapper-lite/QEMU runtime, and FFmpeg/FFprobe. The installer is unsigned; verify the attached `SHA256SUMS.txt`.

## Highlights

- **Native and responsive:** Go and Gio handle windows, drawing, typography, pointer input and animation directly. Windows audio uses WASAPI; other platforms use Oto.
- **Apple Music catalog:** Discover editorial collections, charts, genres, albums, artists, playlists and music videos. Search in five categories or paste an Apple Music share link.
- **Local library:** Import individual files or scan folders. Favorites, recently played tracks and the local index are kept on this device; removing an index entry does not delete the music file.
- **Thoughtful playback:** Persistent queue, shuffle, repeat, drag-to-reorder, optional WASAPI exclusive output and separate streaming/download quality preferences. Online full-track playback supports AAC, ALAC and Dolby Atmos streams when the connected service provides them.
- **AutoMix:** Analyze the ending and the next track's intro, then blend or shorten the overlap. Beat alignment is attempted when tempos are close. AutoMix never edits downloaded files.
- **Synchronized lyrics:** Read sidecar LRC/TTML/TXT files or cached lyrics first, then the connected service and LRCLIB. Click a line to seek, adjust timing per track, export LRC and optionally stay fully local.
- **Two full-screen experiences:** *Tide* lets you swipe the cover to change tracks. *Vinyl* turns the artwork into a draggable record with a tonearm. High-resolution artwork loads on demand.
- **Bilingual interface:** Follow the system language or choose Simplified Chinese / English independently from the catalog storefront.
- **Downloads:** Review tasks, choose per-task output preferences and keep completed files in the local library. A compatible local service is required for authorized downloads.

![AM Hub Vinyl full-screen player](docs/images/vinyl.png)

## Features at a glance

| Area | What it does |
| --- | --- |
| Discover | Editorial features, new releases, playlists, videos, genre and mood collections. |
| Charts | Songs, albums, playlists, videos, city charts and daily/global rankings with genre filters. |
| Search | Songs, albums, artists, playlists and music videos; share-link parsing and paginated results. |
| Library | Local import and scanning, favorites, recent history, cloud library and editable playlists when signed in. |
| Player | Queue editing, shuffle, repeat, seek preview, volume curve, AutoMix and live signal information. |
| Lyrics | Synced line highlighting, line click-to-seek, manual offset, refresh, local-only mode and LRC export. |
| Full screen | Tide and Vinyl visual styles, artwork details, gesture seeking and keyboard control. |
| Downloads | Persistent task list, cancel/retry, formats, artwork, lyrics, naming and optional converted copies. |

### Keyboard shortcuts

| Key | Action |
| --- | --- |
| `F11` / `Esc` | Toggle full screen / close the frontmost panel |
| `Space` | Play or pause |
| `←` / `→` | Previous or next track |
| `Shift` + `←` / `→` | Seek backward or forward five seconds |
| `Ctrl+K` (`⌘K` on macOS) | Focus search |
| `Ctrl+L` / `Ctrl+Q` | Lyrics / playback queue |
| `Ctrl+S` | Toggle shuffle |
| `Alt` + `←` / `→` | Navigate back or forward |

## Running AM Hub

Release executables, downloaded music and bundled third-party binaries are not committed to Git. Use the [Releases page](https://github.com/YushangLu/AM-Hub/releases/latest) for packaged Windows builds, or follow [Build from source](#build-from-source) to compile the client yourself. A full offline package includes the client and the external tools listed below.

AM Hub is a client application. Local music, public catalog browsing and available previews work without an account. **Signing in to a cloud library, streaming full tracks and downloading content depend on a separately supplied, compatible local service and the permissions of your Apple Music account.** No subscription, account credentials or DRM components are included in this repository.

## Dependencies and runtime components

| Component | Needed for | Notes |
| --- | --- | --- |
| Go 1.24+ | Building from source | The desktop client module is defined by `go.mod`. |
| [Gio](https://gioui.org/) 0.8.0 | Window, UI, text, input | Vendored through Go modules; no browser runtime. |
| [Oto](https://github.com/ebitengine/oto) 3.3.3 | Cross-platform audio output | Windows uses WASAPI directly, with Oto as a fallback. |
| FFmpeg and FFprobe | Audio decoding, PCM output, probing, artwork, conversion | Put both in a sibling `tools` directory or on `PATH`. |
| AMDL (`amdl`) | Authorized full-track streaming and downloads | Built from the included [`amdl/`](amdl/) Go source; place the executable under `tools` or set `AMHUB_TOOLS`. |
| wrapper-lite / QEMU | Local Apple Music account, licensing and playlist service | Required by the optional full-track, cloud-library and download features. Use only a trusted compatible build. |
| LRCLIB | Public lyric matching | Network service used only when online lyrics are enabled and no local lyrics are available. |

The client only talks to Apple Music and the other services through its normal network clients. The optional `tools` directory is intentionally ignored by Git so credentials, session files and platform binaries cannot be committed by accident.

## Build from source

Use Go **1.24 or newer**. FFmpeg and FFprobe must be available on `PATH`, or placed in a `tools` directory beside the built executable. Windows users need no C compiler for the normal build.

### Windows

```powershell
go mod verify
go test ./...
go vet ./...
go build -trimpath -ldflags="-s -w -H windowsgui" -o "AM Hub.exe" .
go run icon_windows.go "AM Hub.exe"
```

The client searches its own `tools` directory for FFmpeg, FFprobe and AMDL. `AMHUB_TOOLS` can point to a trusted tools directory instead.

### macOS

Install Xcode Command Line Tools and FFmpeg/FFprobe, then run `go build -trimpath -o "AM Hub" .` from the directory containing `go.mod`.

### Linux

On Ubuntu 24.04 install the native build dependencies first:

```sh
sudo apt-get install build-essential pkg-config libwayland-dev libx11-dev libx11-xcb-dev \
  libxkbcommon-x11-dev libgles-dev libegl-dev libffi-dev libxcursor-dev \
  libvulkan-dev libasound2-dev libxfixes-dev fonts-noto-cjk ffmpeg
```

Then run the same `go mod verify`, tests, `go vet` and `go build -trimpath -o "AM Hub" .` commands above.

Optional tests that need a real audio device, network access or private services are opt-in and skip by default. On Windows, `AMHUB_TOOLS` should be an absolute path; `AMHUB_HOME` selects an isolated profile for tests.

## Project layout

```text
.
├── main.go, state.go, draw.go          Window loop, app state, rendering primitives
├── home.go, editorial.go, browse.go    Discover, charts, search and detail pages
├── library.go, listening.go            Library, queue and player controls
├── stage.go, theatre.go, sleeve.go     Player pages, full-screen views, artwork
├── automix.go, sound.go, shuffle.go    Playback preferences and transitions
├── account.go, signin.go               Account state and sign-in UI
├── internal/
│   ├── catalog/                        Apple Music catalog, library and playlist client
│   ├── engine/                         Tools, local service and download pipeline
│   ├── player/                         FFmpeg decoding, WASAPI/Oto, lyrics, AutoMix DSP
│   ├── model/                          Shared Track, Page, Settings and Job models
│   ├── locale/                         Simplified Chinese and English messages
│   ├── dialog/                         Native file dialogs
│   └── appicon/                        Application icon writer
├── cmd/library/                        Linux guest library bridge
├── cmd/guestbuild/                     Build helper for the local-service guest image
├── amdl/                               Companion streaming and download engine source
├── packaging/windows/                  Installer, bootstrap and offline-package scripts
├── .github/workflows/release.yml       Tagged Windows build and GitHub Release job
├── docs/images/                        Screenshots used by the README files
└── THIRD-PARTY.txt                     Third-party notices
```

`internal/catalog` is UI-independent; `internal/engine` launches helper processes and handles their results; `internal/player` decodes PCM and manages audio devices. `state.go` coordinates background work and posts results back to the Gio UI thread.

## Release builds

Pushing a tag such as `v2026.12.21` starts the Windows job in [`.github/workflows/release.yml`](.github/workflows/release.yml). The workflow builds AM Hub from the repository root and AMDL from `amdl/`, restores the pinned wrapper-lite runtime dependency, installs FFmpeg 7.1, compiles the administrator-level installer, checks the embedded manifest and portable archive, uploads workflow artifacts, and publishes the installer, portable ZIP, `INSTALL.txt` and `SHA256SUMS.txt` to GitHub Releases.

The workflow uses the repository-scoped `GITHUB_TOKEN` with `contents: write`; no personal access token or account credential is stored in the repository. Runtime dependency assets and FFmpeg source are verified against pinned SHA-256 hashes before packaging.

## Configuration and data

| Item | Location / variable |
| --- | --- |
| User profile | `%APPDATA%\AM Hub` on Windows; an existing compatible `%APPDATA%\MusicDL` directory may be reused for continuity. |
| Isolated test profile | `AMHUB_HOME` |
| External tools | `tools` beside the executable, or `AMHUB_TOOLS` |
| Saved settings and index | `music.json` inside the profile |
| Covers and lyrics cache | `covers/` and `lyrics/` inside the profile |
| Playback login/session | `wrapper/` inside the profile. Never share it or commit it. |

The app writes `music.json` to a temporary file and then replaces the previous file. If an existing file cannot be read, it opens in read-only mode instead of overwriting the profile. Removing a song from the local list never removes the audio file.

## Scope, privacy and legal notes

- AM Hub is an independent project and is not affiliated with Apple. Only use media and services you are authorized to access.
- Public catalog and preview availability varies by storefront and network conditions. Full-track streaming, downloading and cloud-library actions require a valid subscription, the correct region and a compatible local service.
- Quality choices are preferences. Actual output depends on the selected source, decoder, Bluetooth/audio device and operating system; Dolby Atmos compatibility does not guarantee object-based output on every device. WASAPI exclusive mode is Windows-only.
- Enable **Local lyrics only** to prevent online lyric matching. Hide or remove personal profile/session files before sharing diagnostics.
- Third-party components remain under their respective licenses. See [THIRD-PARTY.txt](THIRD-PARTY.txt) and the notices distributed with external tools.

## Acknowledgements

AM Hub supports the [LINUX DO](https://linux.do/) community. Thank you to everyone there who shares technical knowledge and helps others solve problems.

Built with [Go](https://go.dev/) and [Gio](https://gioui.org/). Project references include [musicdl](https://github.com/CharlesPikachu/musicdl) and [apple-music-downloader](https://github.com/zhaarey/apple-music-downloader). Thank you to the maintainers of the referenced and bundled open-source components.
