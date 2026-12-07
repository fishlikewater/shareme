[English](build-and-release.md) | [Chinese](build-and-release.zh-CN.md)

# Build and release

This document covers environment setup, per-platform desktop builds, the Windows installer, unified packaging, and GitHub Actions releases.

## Environment setup

Common dependencies:

- Go: `Go 1.27.x` matching [backend/go.mod](../backend/go.mod); older Go versions fetch the toolchain automatically via `GOTOOLCHAIN=auto` in the build scripts
- Node.js 22 and npm: to install frontend dependencies and build `dist`
- Git

The desktop shell is built directly with `go build -tags "wails3 production"` (append the `gtk3` tag on Linux) and does not depend on the Wails CLI; the build scripts themselves do not require a globally installed `wails` command.

Platform dependencies:

- Windows: Microsoft Edge WebView2 Runtime
- macOS: Xcode Command Line Tools (`xcode-select --install`, providing `sips`, `iconutil`, `codesign`)
- Linux: `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`

Wails official docs: [Installation](https://wails.io/docs/gettingstarted/installation/), [Building](https://wails.io/docs/gettingstarted/building/).

## Desktop builds

### Windows

Run on a Windows host:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-desktop.ps1 -Platform windows/amd64
powershell -ExecutionPolicy Bypass -File .\scripts\build-desktop.ps1 -Platform windows/arm64
```

`windows/amd64` first builds the frontend `dist`, then runs `go build -tags "wails3 production"`; the PerMonitorV2 DPI manifest resource (`backend/cmd/shareme/rsrc_windows_amd64.syso`) is linked automatically for windows/amd64 builds and ignored by other platforms based on its file-name suffix.

Output:

```text
dist/bin/shareme.exe
```

### Windows installer

Windows publishes only one per-user installer, `shareme-setup-<version>.exe`, and no longer ships `shareme-windows-*.zip`; Windows ARM64 runs the same installer via x64 emulation.

Prerequisite: Inno Setup 6 (`winget install --id JRSoftware.InnoSetup -e`). The GitHub Actions Windows runner installs it with `choco install innosetup` before building.

```powershell
# The version defaults to the current git tag (without the v prefix); it can also be set explicitly
powershell -ExecutionPolicy Bypass -File .\scripts\build-installer.ps1 -Version 0.1.0
```

The script first calls `build-desktop.ps1` to build `dist/bin/shareme.exe`, then downloads and verifies Microsoft's official WebView2 Evergreen Bootstrapper (Authenticode-signed), and finally compiles with Inno Setup:

```text
dist/installer/shareme-setup-0.1.0.exe
```

The installer installs per user into `%LOCALAPPDATA%\Programs\shareme`, creates a Start menu shortcut and an uninstall entry, and requires no administrator privileges. WebView2 is detected during installation: if already installed it is skipped, otherwise the bundled bootstrapper is installed silently. The installer automatically launches shareme after installation (silent installs also launch it). The installer is currently unsigned and the wizard is English-only (the Inno Setup 6.7.3 distribution does not provide a Simplified Chinese language file).

Silent install/uninstall:

```powershell
.\shareme-setup-0.1.0.exe /VERYSILENT /SUPPRESSMSGBOXES /NORESTART /CURRENTUSER
& "$env:LOCALAPPDATA\Programs\shareme\unins000.exe" /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
```

`-SkipWebView2Bundle` skips the bootstrapper download (offline builds or a self-distributed runtime); the installer then prompts the user to install WebView2 manually.

`scripts/build.ps1 -Platform windows/amd64` calls this script and copies the installer into `dist/release/`; the Windows release asset is only this file.

### macOS

Run on a macOS host:

```bash
bash scripts/build-desktop.sh darwin/universal
bash scripts/build-desktop.sh darwin/amd64
bash scripts/build-desktop.sh darwin/arm64
```

The output is `dist/bin/shareme.app`, ad-hoc signed and not notarized. If Gatekeeper blocks the first launch, right-click the app in Finder and choose "Open", or run:

```bash
xattr -dr com.apple.quarantine /Applications/shareme.app
```

Clicking the Dock icon on macOS opens the workbench; the floating ball hides automatically while the main window is in fullscreen.

### Linux

Run on a Linux host:

```bash
bash scripts/build-desktop.sh linux/amd64
bash scripts/build-desktop.sh linux/arm64
```

The output is `dist/bin/shareme` (GTK3 backend).

- The floating ball is based on GTK3/X11: always-on-top, snapping, and position memory work under X11 and XWayland; in pure Wayland sessions, window movement and always-on-top are decided by the compositor and may degrade.
- The system tray relies on StatusNotifierItem; GNOME requires the AppIndicator extension.
- After the last window closes, the process and floating ball stay resident; exit through the tray or the floating ball menu.

### Cross-platform build boundary

Official desktop artifacts should be built natively on the target platform: Windows on Windows, macOS/Linux on the corresponding platform. Cross-platform artifacts are produced by the matching GitHub Actions runners; cross-compiling Go binaries for other platforms on Windows is not equivalent to a usable desktop package.

## Unified packaging and GitHub release

The unified scripts build the desktop app and package it into `dist/release/`:

```powershell
# Windows: build and package the windows/amd64 desktop by default
powershell -ExecutionPolicy Bypass -File .\scripts\build.ps1
# CI single-platform mode
powershell -ExecutionPolicy Bypass -File .\scripts\build.ps1 -Platform windows/amd64
```

```bash
# macOS / Linux: build and package the native platform desktop by default
bash ./scripts/build.sh
# CI single-platform mode
bash ./scripts/build.sh --platform linux/amd64
```

Release artifacts:

| Platform | Artifact | Notes |
|------|------|------|
| Windows amd64 (ARM64 runs via x64 emulation) | `shareme-setup-<version>.exe` | Per-user Inno Setup installer |
| macOS amd64 / arm64 / universal | `shareme-darwin-*.zip`, `shareme-darwin-*.dmg` | `shareme.app` is ad-hoc signed and not notarized |
| Linux amd64 / arm64 | `shareme-linux-*.tar.gz`, `shareme-linux-*.deb` | The deb depends on `libgtk-3-0` and `libwebkit2gtk-4.1-0` |

`.github/workflows/release.yml` builds the platforms above as a matrix on GitHub Actions:

- Trigger: pushing a `v*` tag (for example `v0.1.0`), or a manual `workflow_dispatch` from the Actions page
- A tag trigger creates a GitHub Release automatically; a manual trigger only uploads build artifacts
- The Windows matrix has only `windows/amd64` and uses `scripts/build.ps1 -Platform windows/amd64` (installing Inno Setup before the build); macOS/Linux use `scripts/build.sh --platform <platform>`

## Online update

The desktop app includes online updates: it checks for new versions from GitHub Releases, downloads the artifact in the app and verifies its SHA256, and after user confirmation the update helper performs the installation and restarts (on Windows it runs the installer silently; on macOS/Linux it replaces the installed files).

### Version injection

`scripts/build-desktop.ps1` and `scripts/build-desktop.sh` write the version into `buildinfo.Version` at build time: the current git tag (without the `v` prefix, e.g. `v0.0.3` → `0.0.3`) is preferred, and `dev` is used when no tag exists. Verify with:

```powershell
dist\bin\shareme.exe --version
```

The build uses `-trimpath`; by design Go does not record `-ldflags` in binary metadata ([go.dev/issue/52372](https://go.dev/issue/52372)), so verify the version with `--version`, not `go version -m`.

### Update flow

1. A check runs automatically 10 seconds after startup, then throttled to every 24 hours; "Check for updates" in the tray/floating ball menu and "Settings → Software update → Check for updates" allow a manual check at any time.
2. The check requests `https://api.github.com/repos/fishlikewater/shareme/releases/latest` and compares the semantic version with the current version; when a newer version exists, the version number, release notes, and Release link are shown.
3. The fixed-name artifact is selected and downloaded per platform:

| Platform | Artifact |
|------|------|
| Windows amd64 / ARM64 | `shareme-setup-<version>.exe` (installer) |
| macOS | `shareme-darwin-universal.zip` (the whole `.app`) |
| Linux amd64 / arm64 | `shareme-linux-amd64.tar.gz` / `shareme-linux-arm64.tar.gz` |

The Windows asset name is generated from the release tag (`v0.1.0` → `shareme-setup-0.1.0.exe`); after download it is verified with `SHA256SUMS`; installation is refused if verification fails or `SHA256SUMS` is missing.

4. After the download completes, the selected artifact is verified with the `SHA256SUMS` from the Release; installation is refused if verification fails or `SHA256SUMS` is missing.
5. After the user confirms "Quit and install", the app starts the update helper from the new package's binary; once the main process exits, the helper completes the installation: on Windows it runs the installer silently with `/VERYSILENT /SUPPRESSMSGBOXES /NORESTART /CURRENTUSER`, and the installer replaces files and automatically starts the new version through `[Run]`; on macOS the whole bundle is replaced, and on Linux the binary is replaced, then the app restarts. Helper logs are written to `logs/update.log` in the data directory, and the Windows installer log is `installer.log` in the same directory.

### Release pipeline requirements

`.github/workflows/release.yml` generates `SHA256SUMS` for `release-assets/` before publishing (`sha256sum * > SHA256SUMS`) and uploads it along with the existing `release-assets/*` glob; release asset naming stays consistent with the platform matrix. The release tag (e.g. `v0.1.0`) must match the version injected at build time; the Windows installer file name is also generated from that tag, so the client's semantic version comparison and asset selection can recognize the new version.

### Upgrading from v0.0.4

Windows versions v0.0.4 and earlier still look for update assets named `shareme-windows-*.zip` and cannot upgrade to the installer-based releases automatically. These users need to download `shareme-setup-<version>.exe` once manually from the Release page to migrate; afterwards in-app updates work through the installer path.

### Manual fallback

- When the macOS/Linux install directory is not writable (e.g. a system-level install or a read-only directory), the app shows a clear error and provides an "Open release page" button; the old version remains usable and the corresponding artifact can be downloaded manually from the Release page and installed over it. The Windows installer installs per user into `%LOCALAPPDATA%`, so administrator privileges are normally not required.
- If replacement fails, the update helper keeps the old version: macOS backs up the whole bundle and rolls back on failure, Linux writes a temporary file in the target directory before renaming; on Windows the installer performs the replacement, the failure reason is written to `installer.log`, and re-running the installer repairs the installation.
- When troubleshooting update failures, check `logs/update.log` and the error shown on the settings page first; see [Runtime data and troubleshooting](runtime-and-troubleshooting.md).

## Verification

The repository's automated verification entry points:

```bash
cd frontend && npm test && npm run build
cd backend && go test -count=1 ./...
```

A successful desktop build is itself host-layer verification: `scripts/build-desktop.ps1` / `scripts/build-desktop.sh` build the frontend `dist` first, then compile the complete Wails app. For runtime data locations, port usage, and startup failure troubleshooting, see [Runtime data and troubleshooting](runtime-and-troubleshooting.md).
