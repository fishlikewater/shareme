# 构建与发布

本文覆盖环境准备、各平台桌面构建、Windows 安装包、headless agent、统一打包与 GitHub Actions 发布。

## 环境准备

通用依赖：

- Go：与 [backend/go.mod](../backend/go.mod) 一致的 `Go 1.27.x`；低版本 Go 通过构建脚本中的 `GOTOOLCHAIN=auto` 自动获取工具链
- Node.js 22 与 npm：安装前端依赖并构建 `dist`
- Git

桌面壳直接以 `go build -tags "wails3 production"` 构建（Linux 追加 `gtk3` 标签），不依赖 Wails CLI；构建脚本本身不要求全局安装 `wails` 命令。

平台依赖：

- Windows：Microsoft Edge WebView2 Runtime
- macOS：Xcode Command Line Tools（`xcode-select --install`，提供 `sips`、`iconutil`、`codesign`）
- Linux：`build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`

Wails 官方文档： [Installation](https://wails.io/docs/gettingstarted/installation/)、[Building](https://wails.io/docs/gettingstarted/building/)。

## 桌面构建

### Windows

在 Windows 主机执行：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-desktop.ps1 -Platform windows/amd64
powershell -ExecutionPolicy Bypass -File .\scripts\build-desktop.ps1 -Platform windows/arm64
```

`windows/amd64` 会先构建前端 `dist`，临时复制 `scripts/windows/rsrc_windows_amd64.syso`（PerMonitorV2 DPI 清单）到后端目录，执行 `go build -tags "wails3 production"`，结束后自动移除临时 syso；arm64 不复制该 syso。

产物：

```text
backend/build/bin/shareme.exe
```

### Windows 安装包（仅本机构建）

前置条件：Inno Setup 6（`winget install --id JRSoftware.InnoSetup -e`）。

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-installer.ps1 -Version 0.1.0
```

脚本先调用 `build-desktop.ps1` 构建 `backend/build/bin/shareme.exe`，再下载并校验微软官方 WebView2 Evergreen Bootstrapper（Authenticode 签名），最后用 Inno Setup 编译：

```text
backend/build/installer/shareme-setup-0.1.0.exe
```

安装包按用户安装到 `%LOCALAPPDATA%\Programs\shareme`，创建开始菜单快捷方式与卸载项，无需管理员权限。安装时检测 WebView2：已安装则跳过，缺失时静默安装随包 bootstrapper。当前安装包未做代码签名，向导为英文（Inno Setup 6.7.3 发行版未提供简体中文语言文件）。

静默安装/卸载：

```powershell
.\shareme-setup-0.1.0.exe /VERYSILENT /SUPPRESSMSGBOXES /NORESTART /CURRENTUSER
& "$env:LOCALAPPDATA\Programs\shareme\unins000.exe" /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
```

`-SkipWebView2Bundle` 可跳过 bootstrapper 下载（离线构建或自行分发运行时），此时安装包改为提示用户手动安装 WebView2。安装包不在 GitHub Actions 发布矩阵内。

### macOS

在 macOS 主机执行：

```bash
bash scripts/build-desktop.sh darwin/universal
bash scripts/build-desktop.sh darwin/amd64
bash scripts/build-desktop.sh darwin/arm64
```

产物为 `backend/build/bin/shareme.app`，采用 ad-hoc 签名、未公证。首次打开若被 Gatekeeper 阻止，可在 Finder 中右键选择「打开」，或执行：

```bash
xattr -dr com.apple.quarantine /Applications/shareme.app
```

macOS 点击 Dock 图标会打开工作台；主窗口进入全屏时浮球自动隐藏。

### Linux

在 Linux 主机执行：

```bash
bash scripts/build-desktop.sh linux/amd64
bash scripts/build-desktop.sh linux/arm64
```

产物为 `backend/build/bin/shareme`（GTK3 后端）。

- 浮球基于 GTK3/X11：X11 与 XWayland 下置顶、吸附、位置记忆可用；纯 Wayland 会话下窗口移动与置顶由合成器决定，可能降级。
- 系统托盘依赖 StatusNotifierItem，GNOME 需安装 AppIndicator 扩展。
- 关闭最后一个窗口后进程与浮球继续常驻，通过托盘或浮球菜单退出。

### 跨平台构建边界

正式桌面产物应在目标平台本机构建：Windows 在 Windows 上构建，macOS/Linux 在对应平台构建。跨平台产物由 GitHub Actions 的对应 runner 完成；在 Windows 上交叉编译其他平台的 Go 二进制不等价于产出可用的桌面包。

## Headless Agent 与本地 Web UI

`backend/cmd/shareme-agent` 提供无窗口 agent，在本机 loopback 提供 Web UI：

- 默认访问地址 `http://127.0.0.1:52350/`，仅本机可访问
- 复用同一套 React 前端，不维护第二套页面
- 普通文件发送走 `multipart/form-data`，极速发送走 agent 原生本地文件选择 + `localFileId`

构建：

```powershell
# Windows，默认输出 dist\shareme-agent.exe
powershell -ExecutionPolicy Bypass -File .\scripts\build-agent.ps1

# 指定目标
powershell -ExecutionPolicy Bypass -File .\scripts\build-agent.ps1 -GOOS linux -GOARCH amd64 -Output dist\shareme-agent-linux-amd64
```

```bash
# macOS / Linux，默认输出 dist/shareme-agent
bash ./scripts/build-agent.sh

# 指定输出
bash ./scripts/build-agent.sh dist/shareme-agent-linux-amd64
```

agent 构建默认 `CGO_ENABLED=0`，可在任意主机交叉编译六个目标平台。

## 统一打包与 GitHub 发布

统一脚本同时构建桌面与 agent，并打包到 `dist/release/`：

```powershell
# Windows：默认构建 windows/amd64 桌面 + 六个平台 agent 并打包
powershell -ExecutionPolicy Bypass -File .\scripts\build.ps1
# CI 单平台模式
powershell -ExecutionPolicy Bypass -File .\scripts\build.ps1 -Platform windows/amd64
```

```bash
# macOS / Linux：默认构建本机平台桌面 + 六个平台 agent 并打包
bash ./scripts/build.sh
# CI 单平台模式
bash ./scripts/build.sh --platform linux/amd64
```

发布产物：

| 平台 | 产物 | 说明 |
|------|------|------|
| Windows amd64 / arm64 | `shareme-windows-*.zip` | 桌面程序 + `shareme-agent.exe` |
| macOS amd64 / arm64 / universal | `shareme-darwin-*.zip`、`shareme-darwin-*.dmg` | `shareme.app` 采用 ad-hoc 签名，未公证；universal 包内 agent 由 `lipo` 合并 |
| Linux amd64 / arm64 | `shareme-linux-*.tar.gz`、`shareme-linux-*.deb` | deb 依赖 `libgtk-3-0`、`libwebkit2gtk-4.1-0` |

`.github/workflows/release.yml` 在 GitHub Actions 上按矩阵构建上述平台：

- 触发：推送 `v*` 标签（如 `v0.1.0`），或在 Actions 页面手动 `workflow_dispatch`
- 标签触发时自动创建 GitHub Release；手动触发只上传构建产物
- Windows 使用 `scripts/build.ps1 -Platform <platform>`，macOS/Linux 使用 `scripts/build.sh --platform <platform>`

## 在线更新

桌面版内置在线更新：从 GitHub Releases 检查新版本，应用内下载产物并校验 SHA256，用户确认后由更新助手替换当前安装并重启。

### 版本注入

`scripts/build-desktop.ps1` 与 `scripts/build-desktop.sh` 在构建时把版本写入 `buildinfo.Version`：优先使用当前 git 标签（去掉 `v` 前缀，如 `v0.0.3` → `0.0.3`），无标签时为 `dev`。验证：

```powershell
backend\build\bin\shareme.exe --version
```

构建使用 `-trimpath`，Go 按设计不把 `-ldflags` 记录进二进制元数据（[go.dev/issue/52372](https://go.dev/issue/52372)），因此请用 `--version` 而不是 `go version -m` 验证版本。

### 更新流程

1. 启动 10 秒后自动检查一次，之后按 24 小时节流；托盘/浮球菜单的「检查更新」与「设置 → 软件更新 → 检查更新」可随时手动检查。
2. 检查请求 `https://api.github.com/repos/fishlikewater/shareme/releases/latest`，按语义化版本与当前版本比较；有新版时展示版本号、发布说明与 Release 链接。
3. 按平台选择固定命名产物下载：

| 平台 | 产物 |
|------|------|
| Windows amd64 / arm64 | `shareme-windows-amd64.zip` / `shareme-windows-arm64.zip` |
| macOS | `shareme-darwin-universal.zip`（`.app` 整包） |
| Linux amd64 / arm64 | `shareme-linux-amd64.tar.gz` / `shareme-linux-arm64.tar.gz` |

4. 下载完成后用 Release 中的 `SHA256SUMS` 校验所选产物；校验失败或缺少 `SHA256SUMS` 时拒绝安装。
5. 用户确认「退出并安装」后，应用以新包内二进制启动更新助手；主进程退出后助手替换安装目录（Windows 单 exe、macOS `.app` 整包、Linux 二进制）并重新启动。助手日志写入数据目录 `logs/update.log`。

### 发布流水线要求

`.github/workflows/release.yml` 在发布前对 `release-assets/` 生成 `SHA256SUMS`（`sha256sum * > SHA256SUMS`），并随既有 `release-assets/*` glob 一并上传；发布资产命名与平台矩阵保持不变。发布 tag（如 `v0.1.0`）需与构建注入版本一致，用户端的语义化版本比较才能正确识别新版。

### 手动回退

- 安装目录不可写（如系统级安装、只读目录）时，应用给出明确错误并提供「打开发布页面」按钮；旧版本保持可用，可从 Release 页面手动下载对应产物覆盖安装。
- 替换失败时更新助手保留旧版本：Windows/Linux 先写目标目录临时文件再重命名，macOS 使用整包备份并在失败时回滚。
- 排查更新失败时先看 `logs/update.log` 与设置页错误提示，详见[运行数据与排查](runtime-and-troubleshooting.md)。

## 验证

当前仓库的自动化验证入口：

```bash
cd frontend && npm test && npm run build
cd backend && go test -count=1 ./...
```

桌面构建成功本身也是宿主层验证：`scripts/build-desktop.ps1` / `scripts/build-desktop.sh` 会先构建前端 `dist` 再编译完整的 Wails 应用。运行时数据位置、端口占用与启动失败排查见[运行数据与排查](runtime-and-troubleshooting.md)。
