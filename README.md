[English](README.md) | [Chinese](README.zh-CN.md)

# shareme

shareme is a peer-to-peer messaging and file transfer desktop app for the local network: computers on the same subnet can discover each other, pair, and send text and large files without accounts or a server.

## Core capabilities

- Automatic LAN device discovery (UDP broadcast) and manual add (`IP[:port]`)
- Two-way confirmed pairing; the short code is valid for 2 minutes
- Text messages and file transfer; large files stream directly from the local disk at high speed
- Online updates: check for new versions from GitHub Releases, download in the app with SHA256 verification, then install and restart after confirmation (desktop only)
- Go-native desktop shell ([mygo](https://github.com/egoist/mygo)): an always-available floating ball plus an IM workbench, rendered natively with no WebView or bundled browser runtime
- The workbench sidebar can collapse into an icon navigation rail; the state is remembered locally
- Configuration and runtime data are consolidated under `.shareme` in the user's home directory

## Desktop form

- After launch, a draggable floating ball appears: double-click it to open or hide the workbench; the right-click menu and the system tray provide entries to open the workbench, show the ball, and exit.
- Releasing the ball within 24 DIP of a screen edge snaps it into a thin strip (left/right/top); the position and form are stored in `ui-state.json` and restored on restart; the strip color reflects idle, online, and transferring states.
- The workbench uses an IM two-column layout: the left sidebar holds conversations, devices, add, and settings; the right chat area shows text and file bubbles; the collapse button on the navigation rail hides the sidebar and keeps only the icon navigation.
- Closing the workbench only hides the window; the process and the floating ball stay alive. Platform differences (floating ball hidden in fullscreen, macOS Dock, Linux tray dependency) and details are covered in [Build and release](docs/build-and-release.md).

## Quick start

Requirements: Go 1.27.x, Git; Windows targets are self-contained, macOS requires Xcode Command Line Tools, and Linux requires the GTK4 development packages (GTK 4.14+).

```powershell
# Windows: build the desktop app -> dist\bin\shareme.exe
powershell -ExecutionPolicy Bypass -File .\scripts\build-desktop.ps1 -Platform windows/amd64
```

```bash
# macOS / Linux: build the desktop app (macOS uses the host chip: arm64 or amd64)
bash ./scripts/build-desktop.sh darwin/arm64
bash ./scripts/build-desktop.sh darwin/amd64
bash ./scripts/build-desktop.sh linux/amd64
```

Verification:

```bash
cd backend && go test -count=1 ./...
```

For the installer, unified packaging, and the GitHub release process, see [Build and release](docs/build-and-release.md).

## Tech stack

- Backend: Go 1.27, SQLite
- Desktop: Go-native UI via mygo (floating ball + workbench; GTK4 on Linux, Cocoa/AppKit on macOS, Win32 on Windows)

## Repository layout

- `backend/`: Go desktop host, native mygo UI, runtime core, and SQLite storage
- `scripts/`: desktop and installer build scripts, ioc generation
- `docs/`: build and release, runtime troubleshooting, discovery and pairing, and LAN API documentation
- `.github/workflows/`: multi-platform GitHub Actions release
- `AGENTS.md`: collaboration conventions and development workflow entry point

## Documentation

- [Build and release](docs/build-and-release.md)
- [Runtime data and troubleshooting](docs/runtime-and-troubleshooting.md)
- [Discovery and pairing](docs/discovery-and-pairing.md)
- [LAN REST API](docs/lan-api.md)

## Current scope

LAN-only peer-to-peer transfer: no offline messages, cross-subnet traversal, or account system.
