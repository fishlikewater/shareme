[English](runtime-and-troubleshooting.md) | [Chinese](runtime-and-troubleshooting.zh-CN.md)

# Runtime data and troubleshooting

This document describes the runtime data directory, default ports, and environment variables, as well as how to troubleshoot desktop shell startup failures.

## Data directory

The default runtime root is `.shareme` in the user's home directory; when `SHAREME_DATA_DIR` is set, that directory is used instead.

| Path | Description |
|------|-------------|
| `~/.shareme/config.json` | User-editable configuration (device name, download directory, auto-accept threshold, etc.) |
| `~/.shareme/local-device.json` | Local device identity (DeviceID, certificate and fingerprint) |
| `~/.shareme/shareme.db` | SQLite database (devices, pairings, conversations, messages, transfer records) |
| `~/.shareme/api-token` | Bearer token for the LAN REST API (generated automatically and reused when not overridden by an environment variable) |
| `~/.shareme/ui-state.json` | Floating ball position and snap form (the `mode` value is empty/`left`/`right`/`top`) |
| `~/.shareme/downloads/` | Default directory for received files |
| `~/.shareme/logs/` | Runtime log directory |
| `~/.shareme/tmp/` | Temporary file directory |

The download directory can be overridden with `SHAREME_DOWNLOAD_DIR` or `config.json`; the data directory as a whole can be overridden with `SHAREME_DATA_DIR`.

## Default ports

| Port | Protocol | Purpose | Override variable |
|------|----------|---------|-------------------|
| 19090 | TCP | Peer service between devices | `SHAREME_AGENT_TCP_PORT` |
| 19091 | UDP | Device discovery broadcast/listen | `SHAREME_DISCOVERY_UDP_PORT` |
| 19092 | TCP | High-speed transfer data channel | `SHAREME_ACCELERATED_DATA_PORT` |
| 52400 | HTTPS | LAN REST API | `SHAREME_API_LISTEN_ADDR` |

## Environment variables

| Variable | Default | Description |
|----------|---------|-------------|
| `SHAREME_DATA_DIR` | `~/.shareme` | Runtime data root directory |
| `SHAREME_DOWNLOAD_DIR` | `<data dir>/downloads` | Directory for received files |
| `SHAREME_DEVICE_NAME` | System hostname | Device display name |
| `SHAREME_IDENTITY_FILE` | `<data dir>/local-device.json` | Device identity file path |
| `SHAREME_AGENT_TCP_PORT` | `19090` | Peer service port |
| `SHAREME_ACCELERATED_DATA_PORT` | `19092` | High-speed transfer data port |
| `SHAREME_ACCELERATED_ENABLED` | `true` | Whether high-speed transfer is enabled |
| `SHAREME_DISCOVERY_UDP_PORT` | `19091` | Discovery broadcast/listen port |
| `SHAREME_DISCOVERY_LISTEN_ADDR` | `:19091` | Discovery listen address |
| `SHAREME_DISCOVERY_BROADCAST_ADDR` | Automatic | Explicitly override the broadcast target (unicast or broadcast address) |
| `SHAREME_DISCOVERY_INTERVAL` | `2s` | Discovery announcement interval (with ±20% jitter in practice) |
| `SHAREME_API_ENABLED` | `true` | Whether to start the LAN REST listener |
| `SHAREME_API_LISTEN_ADDR` | `:52400` | REST listen address; invalid values fall back to the default |
| `SHAREME_API_TOKEN` | Empty | Bearer token override; when unset, `<data dir>/api-token` is read or generated |
| `SHAREME_UPDATE_API_BASE` | `https://api.github.com` | Override the update check API base (for integration testing/troubleshooting; the path is `/repos/fishlikewater/shareme/releases/latest`) |
| `SHAREME_UPDATE_WEB_BASE` | `https://github.com` | Override the github.com web base used when the update check API is rate limited (the updater then resolves the latest tag through the `releases/latest` redirect instead of the REST API) |

## Startup failure troubleshooting

A desktop shell startup failure does not exit silently:

- When native window initialization fails (unreadable/unwritable user data directory, GTK 4.14+ missing on Linux) or the local services fail to start (ports 19090/19091/19092/52350/52400 in use, data directory unavailable), Windows shows a native "shareme failed to start" dialog with the failure reason, troubleshooting hints, and the diagnostic log path; the process exits after the dialog is closed.
- The diagnostic log is appended to `%LOCALAPPDATA%\shareme\logs\desktop.log`; on macOS/Linux it is written to `shareme/logs/desktop.log` under the user cache directory, falling back to `shareme-desktop.log` in the system temporary directory when the cache directory is unavailable.
- Double-clicking again while an instance is running does not start a second instance: the second process exits immediately and the existing workbench window is shown and brought to front.
- The native build has no browser runtime dependency: Windows no longer needs WebView2, and the `%LOCALAPPDATA%\shareme\webview2` directory left by older Wails-based versions is unused and can be deleted. On Linux the binary links GTK4 and exits at startup when GTK 4.14+ (Ubuntu 24.04+ package `libgtk-4-1`) is unavailable.

## macOS local network permission

macOS 15 introduced Local Network privacy: sending and receiving UDP broadcasts and opening connections to local network addresses all require authorization — exactly the operations device discovery and pairing rely on. Without authorization the traffic is silently dropped, showing up as an empty device list or pairing that never responds:

- The system shows an authorization prompt the first time an app accesses the local network; choose "Allow". If the prompt never appears, enable shareme manually under "System Settings → Privacy & Security → Local Network".
- If authorization behaves oddly after an app update, toggle shareme off and back on in that list, or run `tccutil reset LocalNetwork com.shareme.desktop` to reset it to undetermined (the prompt reappears on the next access).
- When the system firewall is enabled, the first inbound connection prompts "Do you want the application shareme to accept incoming network connections?"; choose "Allow". If the prompt was missed, allow shareme in the firewall options under "System Settings → Network → Firewall".
- Running the binary directly from a terminal (including `go run`) is exempt from Local Network privacy, which is useful for comparison: discovery working in the terminal but not in the .app points to an authorization issue.

## Online update troubleshooting

- Update helper log: `<data dir>/logs/update.log` (default `~/.shareme/logs/update.log`), recording waiting for the old process to exit, running the installer/replacing files, restarting, and failure reasons. The Windows installer log is `installer.log` in the same directory, showing per-file results of the silent install.
- Check failures: when the network is unreachable, the GitHub API is rate-limited (403/429), or the response is abnormal, the settings page shows a readable error; retry later with "Check for updates" in the menu.
- Verification failures: when the downloaded artifact does not match the `SHA256SUMS` from the Release or the checksum file is missing, installation is refused; checking again re-downloads the artifact.
- Installation failures: on Windows the update helper runs `shareme-setup-<version>.exe` silently (`/VERYSILENT /SUPPRESSMSGBOXES /NORESTART /CURRENTUSER`); on failure `update.log` records "installer execution failed" and `installer.log` records installer details; you can download the installer manually from the Release page and reinstall. On macOS/Linux, when the install directory is not writable (e.g. `/Applications`, a read-only mount), the app reports an error and keeps the old version; download the corresponding artifact manually from the Release page and install it over the old one, or place the app in a user-writable directory.
- No restart after update: on Windows the installer starts the new version automatically through `[Run]` after installation; verify that the installer finished successfully (`installer.log`) and start shareme manually if necessary. On macOS/Linux, verify that the helper process was not blocked by security software; `update.log` records the replacement result and restart action.
- Integration testing: set `SHAREME_UPDATE_API_BASE` to a local mock service (providing a `repos/fishlikewater/shareme/releases/latest` compatible response and direct asset links; the Windows asset name is `shareme-setup-<version>.exe`) to exercise the check, download, and verification paths without publishing a release.

## LAN REST API

The desktop app process provides an HTTPS REST API with Bearer authentication and device TLS certificates (default `:52400`), sharing the same runtime services as the desktop UI. For endpoints, authentication, and usage examples, see [LAN REST API](lan-api.md).
