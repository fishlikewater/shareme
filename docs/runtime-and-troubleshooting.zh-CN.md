[English](runtime-and-troubleshooting.md) | [简体中文](runtime-and-troubleshooting.zh-CN.md)

# 运行数据与排查

本文说明运行数据目录、默认端口与环境变量，以及桌面壳启动失败的排查方式。

## 数据目录

默认运行根目录为用户主目录下的 `.shareme`；设置 `SHAREME_DATA_DIR` 后优先使用该目录。

| 路径 | 说明 |
|------|------|
| `~/.shareme/config.json` | 用户可编辑配置（设备名、下载目录、自动接收阈值等） |
| `~/.shareme/local-device.json` | 本机设备身份（DeviceID、证书与指纹） |
| `~/.shareme/shareme.db` | SQLite 数据库（设备、配对、会话、消息、传输记录） |
| `~/.shareme/api-token` | 局域网 REST API 的 Bearer token（未通过环境变量覆盖时自动生成并复用） |
| `~/.shareme/ui-state.json` | 浮球位置与吸附形态记忆（`mode` 取值空/`left`/`right`/`top`） |
| `~/.shareme/downloads/` | 默认接收文件目录 |
| `~/.shareme/logs/` | 运行日志目录 |
| `~/.shareme/tmp/` | 临时文件目录 |

下载目录可用 `SHAREME_DOWNLOAD_DIR` 或 `config.json` 覆盖；数据目录整体可用 `SHAREME_DATA_DIR` 覆盖。

## 默认端口

| 端口 | 协议 | 用途 | 覆盖变量 |
|------|------|------|----------|
| 19090 | TCP | 设备间 peer 服务 | `SHAREME_AGENT_TCP_PORT` |
| 19091 | UDP | 设备发现广播/监听 | `SHAREME_DISCOVERY_UDP_PORT` |
| 19092 | TCP | 极速发送数据通道 | `SHAREME_ACCELERATED_DATA_PORT` |
| 52400 | HTTPS | 局域网 REST API | `SHAREME_API_LISTEN_ADDR` |

## 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `SHAREME_DATA_DIR` | `~/.shareme` | 运行数据根目录 |
| `SHAREME_DOWNLOAD_DIR` | `<数据目录>/downloads` | 接收文件目录 |
| `SHAREME_DEVICE_NAME` | 系统主机名 | 设备显示名称 |
| `SHAREME_IDENTITY_FILE` | `<数据目录>/local-device.json` | 设备身份文件路径 |
| `SHAREME_AGENT_TCP_PORT` | `19090` | peer 服务端口 |
| `SHAREME_ACCELERATED_DATA_PORT` | `19092` | 极速发送数据端口 |
| `SHAREME_ACCELERATED_ENABLED` | `true` | 是否启用极速发送 |
| `SHAREME_DISCOVERY_UDP_PORT` | `19091` | 发现广播/监听端口 |
| `SHAREME_DISCOVERY_LISTEN_ADDR` | `:19091` | 发现监听地址 |
| `SHAREME_DISCOVERY_BROADCAST_ADDR` | 自动 | 显式覆盖广播目标（单播地址或广播地址） |
| `SHAREME_DISCOVERY_INTERVAL` | `2s` | 发现公告间隔（实际带 ±20% 抖动） |
| `SHAREME_API_ENABLED` | `true` | 是否启动局域网 REST 监听 |
| `SHAREME_API_LISTEN_ADDR` | `:52400` | REST 监听地址，非法值回退默认 |
| `SHAREME_API_TOKEN` | 空 | Bearer token 覆盖值；未设置时读取/生成 `<数据目录>/api-token` |
| `SHAREME_UPDATE_API_BASE` | `https://api.github.com` | 覆盖更新检查 API 基址（联调/排障用，路径为 `/repos/fishlikewater/shareme/releases/latest`） |
| `SHAREME_UPDATE_WEB_BASE` | `https://github.com` | 覆盖更新检查 API 限流时使用的 github.com 网页基址（此时更新器通过 `releases/latest` 重定向解析最新 tag，不消耗 API 额度） |

## 启动失败排查

桌面壳启动失败不会静默退出：

- 原生窗口初始化失败（用户数据目录不可读写、Linux 缺少 GTK 4.14+）或本地服务启动失败（19090/19091/19092/52350/52400 端口被占用、数据目录不可用）时，Windows 会弹出「shareme 启动失败」原生对话框，包含失败原因、排查提示与诊断日志路径；关闭对话框后进程退出。
- 诊断日志追加写入 `%LOCALAPPDATA%\shareme\logs\desktop.log`；macOS/Linux 写入用户缓存目录下的 `shareme/logs/desktop.log`，缓存目录不可用时回退系统临时目录的 `shareme-desktop.log`。
- 已有实例运行时再次双击不会重复启动：第二个进程立即退出，已有实例的工作台窗口显示并前置。
- 原生版不依赖任何浏览器运行时：Windows 不再需要 WebView2，旧 Wails 版本遗留的 `%LOCALAPPDATA%\shareme\webview2` 目录已不再使用，可以删除。Linux 二进制链接 GTK4，缺少 GTK 4.14+（Ubuntu 24.04+ 的软件包 `libgtk-4-1`）时会在启动阶段退出。

## macOS 局域网权限排查

macOS 15 起引入「本地网络」隐私权限：UDP 广播的收发与向局域网地址发起连接都需要授权，而这正是设备发现与配对依赖的操作。权限缺失时连接被静默丢弃，表现为设备列表为空、配对无响应：

- 首次访问局域网时系统会弹授权提示，选择「允许」即可；应用未声明用途时不会弹提示，请手动到「系统设置 → 隐私与安全性 → 本地网络」打开 shareme。
- 应用更新重建后如授权异常，可在上述列表中先关闭再打开 shareme，或执行 `tccutil reset LocalNetwork com.shareme.desktop` 重置为未授权状态（下次访问会重新弹提示）。
- 系统防火墙开启时，未受信任签名的应用首次入站连接会弹「是否允许 shareme 接受传入网络连接」，选择「允许」；错过弹窗可在「系统设置 → 网络 → 防火墙」的选项列表中放行。
- 从终端直接运行二进制（含 `go run`）不受本地网络权限限制，可用于对照排查：终端下发现正常而 .app 下发现不到，基本可确认是授权问题。

## 在线更新排查

- 更新助手日志：`<数据目录>/logs/update.log`（默认 `~/.shareme/logs/update.log`），记录等待旧进程退出、运行安装包/替换、重启与失败原因。Windows 安装器日志为同目录的 `installer.log`，可查看静默安装的逐文件结果。
- 检查失败：网络不可达、GitHub API 限流（403/429）或响应异常时，设置页展示可读错误；稍后可用菜单「检查更新」重试。
- 校验失败：下载产物与 Release 的 `SHA256SUMS` 不一致或缺少校验文件时拒绝安装；重新检查更新会重新下载。
- 安装失败：Windows 由更新助手静默运行 `shareme-setup-<version>.exe`（`/VERYSILENT /SUPPRESSMSGBOXES /NORESTART /CURRENTUSER`），失败时 `update.log` 记录「安装包执行失败」，`installer.log` 记录安装器细节；可从 Release 页面手动下载安装包重新安装。macOS/Linux 在安装目录不可写（如 `/Applications`、只读挂载）时，应用给出错误并保留旧版本，请从 Release 页面手动下载对应产物覆盖安装，或将应用放到用户可写目录。
- 更新后未重启：Windows 由安装器 `[Run]` 在安装完成后自动启动新版本；确认安装器是否成功结束（`installer.log`），必要时手动启动 shareme。macOS/Linux 确认助手进程未被安全软件拦截，`update.log` 会记录替换结果与重启动作。
- 联调：设置 `SHAREME_UPDATE_API_BASE` 指向本地模拟服务（需提供 `repos/fishlikewater/shareme/releases/latest` 兼容响应与资产直链；Windows 资产名为 `shareme-setup-<version>.exe`），即可在不发版时走查检查、下载与校验路径。

## 局域网 REST API

桌面应用进程内提供带 Bearer 鉴权与设备 TLS 证书的 HTTPS REST 接口（默认 `:52400`），与桌面 UI 共用同一运行时服务。端点、鉴权方式与调用示例见[局域网 REST API](lan-api.zh-CN.md)。
