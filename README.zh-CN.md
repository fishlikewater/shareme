[English](README.md) | [简体中文](README.zh-CN.md)

# shareme

shareme 是一个局域网点对点消息与文件传输桌面应用：同一网段内的多台电脑无需账号或服务器，即可互相发现、配对并发送文字与大文件。

## 核心能力

- 局域网设备自动发现（UDP 广播）与手动添加（`IP[:端口]`）
- 双向确认的配对流程，短码 2 分钟有效
- 文字消息与文件传输，大文件支持本地磁盘直读的极速发送
- 在线更新：从 GitHub Releases 检查新版本，应用内下载并校验 SHA256，确认后自动替换安装并重启（仅桌面版）
- Wails v3 桌面壳：常驻浮球 + IM 工作台，不依赖手动打开本地网页
- 工作台左侧列表栏可折叠为图标导航条，状态本地记忆
- 配置与运行数据统一收敛到用户目录下的 `.shareme`

## 桌面形态

- 启动后显示可拖拽浮球：双击打开或隐藏工作台；右键菜单与系统托盘提供打开工作台、显示浮球、退出等入口。
- 浮球拖到屏幕边缘 24 DIP 内释放会吸附为细条（左/右/顶），位置与形态写入 `ui-state.json`，重启后恢复；条体颜色反映空闲、在线、传输中状态。
- 工作台为 IM 双栏布局：左侧为会话/设备/添加/设置列表栏，右侧聊天区展示文字与文件气泡；导航条上的折叠按钮可收起列表栏，仅保留图标导航。
- 关闭工作台只隐藏窗口，进程与浮球保留。平台差异（全屏隐藏浮球、macOS Dock、Linux 托盘依赖）与细节见[构建与发布](docs/build-and-release.zh-CN.md)。

## 快速开始

要求：Go 1.27.x、Node.js 22、Git；Windows 需要 WebView2 Runtime，macOS 需要 Xcode Command Line Tools，Linux 需要 GTK3/WebKitGTK 开发包。

```powershell
# Windows：构建桌面应用 → dist\bin\shareme.exe
powershell -ExecutionPolicy Bypass -File .\scripts\build-desktop.ps1 -Platform windows/amd64
```

```bash
# macOS / Linux：构建桌面应用
bash ./scripts/build-desktop.sh darwin/universal
bash ./scripts/build-desktop.sh linux/amd64
```

验证：

```bash
cd frontend && npm test && npm run build
cd ../backend && go test -count=1 ./...
```

安装包、统一打包与 GitHub 发布流程见[构建与发布](docs/build-and-release.zh-CN.md)。

## 技术栈

- 后端：Go 1.27、Wails v3、SQLite
- 前端：React 18、TypeScript、Vite、Vitest、Testing Library
- 桌面：Wails v3 浮球 + 工作台（Windows 使用 WebView2，Linux 使用 GTK3）

## 仓库结构

- `backend/`：Go 桌面宿主、运行时核心与 SQLite 存储
- `frontend/`：React 工作台与浮球页面
- `scripts/`：桌面与安装包构建、ioc 生成脚本
- `docs/`：构建发布、运行排查、发现配对与局域网 API 文档
- `.github/workflows/`：GitHub Actions 多平台发布
- `AGENTS.md`：协作约定与开发流程入口

## 文档

- [构建与发布](docs/build-and-release.zh-CN.md)
- [运行数据与排查](docs/runtime-and-troubleshooting.zh-CN.md)
- [发现与配对](docs/discovery-and-pairing.zh-CN.md)
- [局域网 REST API](docs/lan-api.zh-CN.md)

## 当前边界

仅支持局域网内点对点传输：不包含离线消息、跨网段穿透与账号体系。
