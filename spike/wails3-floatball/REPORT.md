# Wails v3 浮球 Spike 验证报告

> 任务：`11-09-wails3-floatball-spike`  
> 目的：验证 Wails v3.0.0 能否支撑 `shareme` 重构为"浮球 + 拖放 + 目标面板"的轻量形态，为 go/no-go 提供依据。  
> 代码：`spike/wails3-floatball/`（main.go + assets/index.html + assets/panel.html）

## 0. 运行与验证环境

| 项 | 值 |
|---|---|
| 系统 | Windows 11 家庭版中文版，Build 26300（报表显示 10 Home China / 2009） |
| 显示器 | 2160x1440，缩放 150%（逻辑 1440x960） |
| Wails | v3.0.0 |
| Go | 1.26.0 |
| WebView2 Runtime | 157.0.4341.46 |
| 构建 | `go vet ./... && go build ./...`（exit 0），`rsrc.syso` 内嵌 PerMonitorV2 DPI 清单 |
| 启动 | `go run .`（工作目录 `spike/wails3-floatball`）；`spike-floatball.exe` 是构建产物，不入库 |

## 1. 结论摘要

| AC | 内容 | 结论 | 关键证据 |
|---|---|---|---|
| AC-001 | 无边框/置顶/圆外透明/无灰边；四角命中行为 | **PASS（有前提）** | `shot-aware.png`/`shot-crop.png`；四角 `WindowFromPoint` 全命中本窗口 |
| AC-002 | 浮球可拖拽移动 | **PASS** | 实测：窗口位移 (-222,-112) vs 光标位移 (-222,-111)，1px 内 1:1 跟随 |
| AC-003 | 拖文件/文件夹触发 `WindowFilesDropped` 取路径；文件夹路径是否传入 | **PASS（应用链路）/ OS 级待抽验** | 日志：单文件 / 文件夹 / 多文件均获得绝对路径；文件夹路径原样传入。OS 级 Explorer 拖拽未自动验证（§4.2） |
| AC-004 | 拖入弹面板、定位跟随浮球、选择后关闭并在浮球显示结果 | **PASS** | 面板 rect = 浮球 rect 右缘+8；点击 mock 设备后面板隐藏、浮球显示 `ok` |
| AC-005 | 托盘图标 + 菜单退出 | **PASS** | `Shell_NotifyIconGetRect` 有效；菜单弹窗窗口存在；"退出"命令触发 `app.Quit()` 且进程退出 |
| AC-006 | 本报告（逐项结论 + 内存 + go/no-go） | **PASS** | 即本文档 |

## 2. AC-001 无边框透明浮球

最终配置（`main.go`）：

```go
ball := app.Window.NewWithOptions(application.WebviewWindowOptions{
    Title:          "shareme-ball",
    Frameless:      true,
    AlwaysOnTop:    true,
    BackgroundType: application.BackgroundTypeTransparent,
    EnableFileDrop: true,
    Width: 72, Height: 72, MinWidth: 72, MinHeight: 72,
    Windows: application.WindowsWindow{
        DisableFramelessWindowDecorations: true,
    },
})
```

**结论：PASS，但有两个硬前提。**

1. **DPI 清单是前提，不是可选优化。** 裸 `go build` 产出的 exe 没有清单，进程 DPI-unaware；在 150% 缩放下表现为"透明区域变灰 / 浮球不可见 / 命中区错位"（`shot-desktop.png` 为失败形态）。嵌入 PerMonitorV2 清单（`app.manifest` + `rsrc.syso`）后一切正常（`shot-aware.png`、`shot-crop.png`）。官方 Wails 构建链会处理清单；本 spike 用裸 `go build`，需自带清单。
2. **`DisableFramelessWindowDecorations: true` 必须显式设置**，否则无边框窗口仍带系统装饰阴影/灰边（`BackgroundTypeTransparent` 本身不消除）。
3. **不需要 `WindowMask`**：透明背景 + CSS 圆形即可得到干净圆形；用 72x72 圆形 WindowMask 反而引入 DPI 缩放下的裁剪/渗色（`shot-mask.png`）。

**四角命中行为（实测记录）**：窗口矩形四角与中心做 `WindowFromPoint`，全部命中本进程 WebView2 子窗口 —— **透明区域也接收点击，没有穿透**。命中区为整窗矩形（实测窗口被钳制为 135x72 逻辑 px，请求 72x72）。这正是任务计划里点出的 Wails issue #6088（Windows 透明 + 点击穿透行为未知）：本次实测结论是 v3.0.0 下**不穿透**；若产品要求"圆外点击穿透"，需另用 WindowMask 或 IgnoreMouseEvents+自绘，本次未验证。

## 3. AC-002 拖拽移动

实现（`assets/index.html`）：`pointerdown` 记录 `screenX/Y`，异步取 `window.wails.Window.Position()` 作为原点（`pressed/ready` 双标志防止 await 未返回时 pointermove 把窗口拉到原点），`pointermove` 调 `window.wails.Window.SetPosition(ox+dx, oy+dy)`；`setPointerCapture` 保证移出窗口后仍收到事件；`pointerup`/`pointercancel` 清理状态。

**实测：PASS。** 注入 20 步 × (-10,-5) 拖拽（期间用户同时在动真实鼠标），`GetCursorPos` 与 `GetWindowRect` 前后对比：

```
WINDOW_DELTA=-222,-112
CURSOR_DELTA=-222,-111
```

窗口位移与光标实际位移 1px 内一致（整数坐标取整），无滞后、无累积偏移。

取舍说明：计划原定 CSS `--wails-draggable: drag`（窗口级拖动区），实测采用 JS pointer 事件 + `SetPosition`——因为它同时满足"整窗拖动"与"点击/拖放不冲突"的控制粒度，且不依赖平台拖动区语义；v3 中该 CSS 方案未再验证。

## 4. AC-003 文件/文件夹拖放

实现：`EnableFileDrop: true`；浮球元素标注 `data-file-drop-target`；页面 module 加载 `/wails/runtime.js`（runtime 在 document 级监听 dragenter/dragover 并 preventDefault，并按 `_wails.flags.enableFileDrop` 与 `data-file-drop-target` 决定 dropEffect）。Go 侧：

```go
ball.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
    files := e.Context().DroppedFiles()
    log.Printf("dropped files: %v", files)
    ...
})
```

**结论：PASS（应用链路）。** 三种拖入场景全部取到绝对路径（应用日志原文）：

```
dropped files: [C:\Users\fishl\Desktop\shareme-drag-test\file-a.txt]
dropped files: [C:\Users\fishl\Desktop\shareme-drag-test\folder-c]
dropped files: [C:\...\file-a.txt C:\...\file-b.txt C:\...\folder-c]
```

- **文件夹路径是否传入：传入，且与文件路径同级原样返回**（无尾部分隔符，可直接用于递归复制）。
- 多选（2 文件 + 1 文件夹）顺序与传入顺序一致。

### 4.1 验证方法说明

Windows 上 Wails 的路径来自 WebView2 `ICoreWebView2File.GetPath()`（`webview_window_windows.go:2979 processMessageWithAdditionalObjects`），runtime 以 `postMessageWithAdditionalObjects("file:drop:x:y", files)` 交给 Go。因此验证用 **CDP `Input.dispatchDragEvent`** 向页面注入带真实路径的 dragEnter/dragOver/drop：这绕过了 OS 级 OLE 传输，但完整驱动 drop 之后 Wails 的全部代码路径（runtime JS → postMessage → WebView2 File 对象 → Go 事件 → `DroppedFiles()`），路径是真实文件系统路径而非 stub。

CDP 需要临时给 `application.Options.Windows.AdditionalBrowserArgs` 追加 `--remote-debugging-port=9222`（交付构建不含该参数，其余参数与代码一致：`--process-per-site --disable-gpu`）。复现要点：

```go
Windows: application.WindowsOptions{
    // 交付构建：{"--process-per-site", "--disable-gpu"}
    // 验证构建：在上面的基础上追加 "--remote-debugging-port=9222"
    AdditionalBrowserArgs: []string{"--process-per-site", "--disable-gpu", "--remote-debugging-port=9222"},
},
```

```js
// node: 连 ws://127.0.0.1:9222/devtools/page/<id>（http://wails.localhost/ 页）
const data = { items: [], files: ['C:\\path\\to\\file'], dragOperationsMask: 1 };
await send('Input.dispatchDragEvent', { type: 'dragEnter', x: 67, y: 36, data });
await send('Input.dispatchDragEvent', { type: 'dragOver',  x: 67, y: 36, data });
await send('Input.dispatchDragEvent', { type: 'drop',      x: 67, y: 36, data });
```

### 4.2 未覆盖项与风险

- **OS 级拖拽链路未验证**：本机无法用注入输入产生真实 OLE 拖放（见下），所以"资源管理器 → 浮球"的 OS 层握手（WebView2 `AllowExternalDrop`、composition hosting 下的拖入路由）**尚未实测**。AC-003 当前结论仅是"drop 事件之后的应用链路已验证"；发布前必须人工从资源管理器真实拖拽一次（10 秒操作）补上这一段。
- 自动化尝试记录（均失败，属环境限制）：
  | 做法 | 结果 |
  |---|---|
  | PowerShell `Start-Job` + `DoDragDrop` | 子进程 MTA，`DoDragDrop` 9ms 内返回 None，拖拽循环未启动 |
  | 自建 STA WinForms 源（`DataObject`+`FileDrop`+`Form.DoDragDrop`） | 拖拽循环运行（鼠标捕获已建立、光标按预期移动、按钮状态为按下），但任何目标均收不到 `DragEnter` |
  | 真实 Explorer 为源 + UIA 定位文件行 + 注入按下/移动/释放 | `WindowFromPoint` 证实光标在文件行上，拖到自建 WinForms DropTarget 仍无 `DragEnter`/`DragDrop` |
  
  对照：同一注入机制对非 OLE 场景完全有效（AC-002 拖拽 1:1 跟随），说明注入本身没问题，是 OLE 拖放在本机不可注入。
- **App 层无 `AllowExternalDrag` 开关**：Windows 上 v3 依赖 WebView2 `AllowExternalDrop` 的默认值（`internal/webview2/pkg/edge/chromium.go:1195` 定义了 `AllowExternalDrag()`，但 `pkg/application` 全包无调用点）。若目标机器 WebView2 策略关闭外部拖入，App 层无 API 可开——需在正式产品中固定 WebView2 最低版本/策略。

## 5. AC-004 目标面板（第二窗口）

实现（`main.go`）：`panel` 为 `Hidden: true` 的第二窗口（280x320，无边框，**AlwaysOnTop**）；`WindowFilesDropped` 回调里按浮球位置摆放并显示：

```go
x, y := ball.Position()
w, _ := ball.Size()
panel.SetPosition(x+w+8, y)
panel.Show()
panel.Focus()
app.Event.Emit("panel-open", map[string]any{"files": files, "peers": mockPeers})
```

面板点击目标后 `Events.Emit("target-selected", {peer, files})` → Go `panel.Hide()` + `Emit("send-mock-done")` → 浮球显示 `ok`。

**结论：PASS。** 实测链：

| 步骤 | 观测 |
|---|---|
| 拖入 file-a.txt | 面板出现（`shot-panel.png`）：标题"发送到（mock）"、文件路径、3 个设备按钮（Mock-PC-A/B/Laptop）；浮球显示 `1` |
| 面板/浮球位置 | 面板 rect 左缘 = 浮球 rect 右缘 + 8（`ball.Size()` 取实际窗口宽），无重叠 |
| 点击 Mock-PC-A | Go 日志 `target selected: map[files:[...file-a.txt] peer:map[id:dev-1 name:Mock-PC-A]]`；面板 `visible=False`；浮球文本 `ok`（`shot-clean.png`）、title `sent(mock) to Mock-PC-A` |

**mock 与真实后端的边界**：设备列表是写死在 `main.go` 的 3 个 mock peer；"发送"只回传选择结果并在浮球上显示 `ok`，**没有真实发现、连接、传输、进度或取消逻辑**，也未引用 `backend/internal` 任何包。验证目标是窗口/事件/拖放机制，不是产品功能。

**必要修正（本次发现）**：面板必须 `AlwaysOnTop: true`，否则会被前台全屏应用遮挡（首次实测面板 `visible=True` 但被前景窗口盖住，肉眼不可见）。浮球本就置顶，面板作为其附属弹层也应置顶。

事件桥方式：v3 用 `app.Event.On/Emit` + JS `import { Events } from '/wails/runtime.js'`（v2 的 `runtime.EventsEmit` 已不存在）；双窗口共用同一事件总线，按事件名区分。

## 6. AC-005 系统托盘

实现：`app.SystemTray.New()` + `SetIcon(embed tray.png)` + `SetLabel("shareme spike")` + `SetMenu(menu.Add("退出").OnClick(app.Quit))`。

**结论：PASS。** 三项独立证据：

1. **图标已注册**：`Shell_NotifyIconGetRect` 查询到本进程托盘窗口（`WailsWebviewWindow` 消息窗口）下 uid=1 的有效图标矩形（1697,1368)-(1745,1440)（物理像素）。
2. **菜单可弹出**：向托盘窗口投递回调消息（`WM_USER+1`, lParam low word = `WM_RBUTTONUP`）后，进程内出现可见的 `#32768` 菜单窗口。
3. **退出生效**：向托盘窗口投递 `WM_COMMAND`，wParam = 菜单项 ID（`WM_APP+1024+1 = 33793`，即"退出"）→ 应用进程退出（`APP_EXITED`）。

说明：菜单视觉截图未捕获到（弹窗在截图帧内未绘制），但 Win32 窗口存在性 + 命令执行链已闭环；菜单项本身只有一个"退出"，目标机器上人工点一次即可目视确认。

## 7. 进程结构与内存

为什么是 7 个 `msedgewebview2.exe`：Chromium/WebView2 的多进程架构 + 两个窗口各一个渲染进程。实测角色拆分（`Win32_Process` 命令行 `--type=` / `--utility-sub-type=`）：

| 角色 | 数量 | 职责 | 工作集实测 |
|---|---|---|---|
| browser（无 `--type`） | 1 | 浏览器主进程（窗口/策略/渲染调度） | 124 MB |
| gpu-process | 1 | GPU 合成与光栅化（透明窗口的 D3D 合成依赖它） | 90.8 MB |
| utility / NetworkService | 1 | 网络栈 | 40.6 MB |
| utility / StorageService | 1 | localStorage、缓存、IndexedDB | 21.6 MB |
| crashpad-handler | 1 | 崩溃收集 | 14.3 MB |
| renderer | 2 | **每个窗口一个页面进程**：浮球 `/` + 面板 `/panel.html` | 56.5 + 66 MB |
| spike-floatball.exe（Go 主进程） | 1 | 应用逻辑 | 35–77 MB（启动初期偏高） |

合计（默认参数）：**工作集约 440–490 MB（随加载/缓存波动），私有内存约 238 MB**。两个口径都要看——`WorkingSet64` 会把共享 DLL / 共享内存页在每个进程里重复计入，逐个相加会高估真实物理占用；`PrivateMemorySize64` 更接近"这个应用额外占了多少"。

### 7.1 可用的占用优化（实测）

通过 `application.Options.Windows.AdditionalBrowserArgs` 传 Chromium 参数（Wails 文档注明：作用于该应用的全部窗口，WebView2 共享同一浏览器环境）。实测对比：

| 配置 | renderer 数 | 工作集 | 私有内存 |
|---|---|---|---|
| 默认（无参数） | 2 | 440–490 MB | 237.8 MB |
| `--process-per-site` | **1** | 448.5 MB | 219.2 MB |
| 再加 `--disable-features=msWebOOUI,msPdfOOUI,msSmartScreenProtection` | 1 | 441.8 MB | 226.4 MB（噪声内，无收益） |
| 再加 `--disable-gpu` | 1 | 380.5 MB | 161.5 MB |
| **最终采用：`--process-per-site` + `--disable-gpu`** | 1 | **365.2 MB** | **150.4 MB** |

- `--process-per-site`：两个页面同站（`wails.localhost`），把两个 renderer 合并为一个，省掉一个页面进程：相对默认私有内存 −18.6 MB（237.8→219.2），工作集在波动区间内看不出差异。代价：浮球与面板共享渲染进程（一端崩溃/卡顿会影响另一端），对这种"浮球+轻面板"可接受。
- `--disable-gpu`（叠加在 `--process-per-site` 之上）：GPU 合成降级为软件合成，工作集再降 68 MB（448.5→380.5）、私有内存再降 57.7 MB（219.2→161.5）。已实测：透明与圆形外观不变、拖拽仍 1:1（窗口位移 (130,-98) vs 光标 (130,-97)）、文件/文件夹拖放与面板链路正常。代价：重绘走 CPU（本 UI 面积极小，影响可忽略；若面板将来做成富 UI 需重新评估），且 WebView2 官方不承诺支持任意 Chromium 参数——**上线前需在目标机复验透明外观与拖放**。
- 累计效果：私有内存 237.8→150.4 MB（−87.4），工作集 440–490→365.2 MB。
- 微软文档推荐的嵌入式特性裁剪（`msWebOOUI/msPdfOOUI/msSmartScreenProtection`）在本场景无实测收益，未采用。

其他方向（未在本 spike 实现，供正式重构评估）：
- **面板延迟创建**：当前面板窗口在启动时创建（隐藏但已装载页面）。若不加 `--process-per-site`，延迟到首次拖入再创建可在空闲时省一个 renderer；加了之后 renderer 已共享，收益很小。
- **浮球不用 WebView2 渲染**：可去掉整套 WebView2 基线（browser/gpu/network/storage 约 290 MB 工作集），但 Wails v3 无"非 WebView 窗口"形态，需要引入原生绘制方案，偏离 v3 技术栈，本 spike 不覆盖。
- 用 `EmptyWorkingSet` 之类的"工作集修剪"只改变任务管理器数字，缺页会回来，不算真实优化，不推荐。

结论修正（相对早期判断）：
- 即使只有浮球一个窗口，browser + gpu + network + storage + crashpad 这套固定开销也在，单个 renderer 只占 ~60 MB。所以"拆成单窗口内嵌面板"本身省得有限，**真正有效的杠杆是浏览器参数（本次实测 −88 MB 私有）与是否继续用 WebView2 渲染浮球**。
- 参考：现有 shareme（Wails v2 + React 单窗口）同为 WebView2 进程族，量级相当（约 300–400 MB），浮球形态本身不带来额外负担，也不带来显著节省。

## 8. 其他实测坑位（迁移时必读）

1. **DPI 清单**：见 §2。裸 `go build` 必须自带 PerMonitorV2 清单，否则 150% 缩放下视觉/命中全错。
2. **窗口尺寸钳制**：请求 72x72，实际为 135x72（逻辑）。透明无边框窗口的最小宽度被系统/框架抬高，浮球如需更小需另测 `WindowMask` 或自定义窗口方案。
3. **命中区为矩形**：透明区域仍拦截点击（§2）。
4. **面板必须置顶**：见 §5。
5. **v3 API 差异**（迁移成本）：`application.New`/`app.Window.NewWithOptions`；事件 `app.Event.On/Emit`；托盘 `app.SystemTray`；菜单 `application.NewMenu`；JS 侧窗口操作走 `window.wails.Window.*`（v2 的 `runtime.WindowSetPosition` 等不存在）。
6. **文件拖入的 App 层开关缺失**：见 §4.2。
7. **透明窗口走 composition hosting**（`CreateCoreWebView2CompositionController`），与普通 HWND 托管路径不同；若极端环境下外部拖入异常，优先怀疑此路径。

## 9. go/no-go 建议

**GO（有条件）。** 浮球形态的核心技术点已在 Wails v3.0.0 全部跑通：透明无边框置顶窗口、拖拽移动、文件/文件夹拖放取真实路径、双窗口目标面板、托盘退出。迁移的主要成本与风险不在可行性，而在以下工程约束：

1. **必须处理 DPI 清单**（构建链或自带清单），否则高分屏下不可用。
2. **内存**：默认约 440–490 MB 工作集 / 238 MB 私有；已采用 `--process-per-site` + `--disable-gpu` 压到 **365 MB 工作集 / 150 MB 私有**（§7.1，透明外观与拖放/面板链路已复验）。注意 `--disable-gpu` 是 WebView2 未官方承诺的 Chromium 参数，上线前需在目标机复验透明外观与拖放；进一步轻量需要"浮球不用 WebView2 渲染"级别的方案变更。
3. **命中区为矩形**：透明区不可穿透点击；对"浮球"这种小目标通常可接受，若要求穿透需 WindowMask（本次未验证其在 150% 下的表现）。
4. **外部拖入依赖 WebView2 默认策略**：App 层无 `AllowExternalDrag` 开关，需固定 WebView2 版本/策略基线，并在发布前做一次真实 Explorer 拖拽回归。
5. 迁移工作量集中在 v2→v3 API 重写（窗口、事件、托盘、菜单），现有 React 前端可整体保留（`wails.localhost` 资源服务方式不变）。

若不接受 #3 的矩形命中，可考虑 `WindowMask` 圆形命中（或接受矩形）；若对内存敏感，单窗口内嵌面板只能小幅改善（≈60 MB），需要动的是"浮球是否用 WebView2 渲染"这一层方案，再评估是否值得整体迁移。

## 10. 证据文件

截图均拍摄于 AC 验证阶段（早于 §7.1 的内存参数调整）。参数调整后已复验透明外观、拖拽 1:1、拖放与面板链路，UI 表现一致，未重拍。

| 文件 | 说明 |
|---|---|
| `shot-desktop.png` | 失败态：DPI-unaware 导致的灰底/矩形形态 |
| `shot-mask.png` | WindowMask 实验：DPI 缩放下的裁剪/渗色 |
| `shot-aware.png` | 最终配置全屏截图（DPI-aware，2160x1440） |
| `shot-crop.png` | 最终配置浮球特写（圆形居中、无灰边） |
| `shot-clean.png` | 选择 mock 设备之后：面板关闭、浮球显示 `ok` |
| `shot-panel.png` | 拖入 file-a.txt 之后：浮球显示 `1`、右侧弹出目标面板（路径 + 3 个 mock 设备） |
| `shot-tray-menu.png` | 托盘菜单触发后的桌面截图（弹窗未在帧内绘制，仅作过程记录） |
| `app.manifest` / `rsrc.syso` | PerMonitorV2 DPI 清单及其编译产物 |

## 11. 交互增强（动效 / 点击反馈 / 右键菜单）

> 范围：在 §2~§5 已跑通的窗口/拖放/面板链路上补充交互表现，不改窗口装配与既有 mock 流程。

### 11.1 动效

实现于 `assets/index.html`，全部为 CSS transition/keyframes，无新依赖：

| 状态 | 表现 | 实现 |
|---|---|---|
| 悬停 | 放大 1.06、提亮、阴影增强 | `:hover` + transform/filter/box-shadow 过渡（140–180ms） |
| 按下 | 缩小到 0.92 | `.pressed`（pointerdown 添加，80ms） |
| 拖拽 | 放大 1.08、`grabbing` 光标、禁用过渡 | `.dragging`（位移 >3px 后进入拖拽） |
| 拖入 | 弹跳一次（1→1.1→1）并更新计数徽标 | `.receiving` + `drop-bump` keyframes |
| 发送完成 | 文本 `ok` + 标签 pop | `.label.pop` + `label-pop` keyframes |
| 空闲 | 球内高光呼吸（不越界） | `.halo` opacity 动画 4.2s |

`prefers-reduced-motion: reduce` 时关闭循环/弹跳动画与过渡。动画均限制在球内（`overflow: hidden`），窗口可见区域不扩大（拖拽中最大 1.08×64≈69px，窗口高 72px）。

### 11.2 点击反馈与提示气泡

- 点击判定：`pointerdown` 仅接受左键；`pointermove` 位移 >3px 进入拖拽；`pointerup` 未进入拖拽且位移 <4px 视为点击。
- 点击表现：`.pulse`（回弹）+ `.feedback`（球内涟漪），并 `Events.Emit('ball-clicked')`。
- 提示气泡：Go 侧新建 `toast` 透明无边框置顶窗（240×56，`/toast.html`），定位优先在浮球左侧（空间不足切右侧），2.2s 后 `Hide()`；重复点击重置计时。文案固定“拖入文件或右键操作”。

### 11.3 原生右键菜单

浮球窗口仅 72×72（实际 135×72），HTML 菜单会被窗口裁切，因此使用 Wails 原生 `ContextMenu`。链路：`#ball { --custom-contextmenu: ball-menu }` → 运行时 `contextmenu` 事件 → `Window.OpenContextMenu` → Win32 `TrackPopupMenuEx`。

| 菜单项 | 行为 |
|---|---|
| 发送文件… | `app.Dialog.OpenFile()` 多选（文件/文件夹）→ 选中后 `openTargetPanel(files)`；取消不弹面板 |
| 置顶（checkbox） | `ball.SetAlwaysOnTop(ctx.IsChecked())`，勾选状态随菜单重建保持 |
| 关于 | `app.Dialog.Info()` 信息对话框 |
| 退出 | `app.Quit()` |

`WindowFilesDropped` 与菜单共用抽取出的 `openTargetPanel(files)`（定位 +8、显示、发事件），避免两条入口重复。

### 11.4 验证记录（2026-11-19，本机）

验证构建临时追加 `--remote-debugging-port=9222`，通过 CDP 注入点击/拖放，Win32 枚举窗口与键盘选择菜单项；交付构建不含该参数。

| 项 | 结果 | 证据 |
|---|---|---|
| AC-001 动效 | pass（结构 + 目测） | CSS 规则齐全；点击后 `#ball` class 实测 `pulse feedback`；拖拽/拖入 class 切换实测 |
| AC-002 点击反馈 | pass | 点击后 `shareme-toast` 窗口 `visible=true`（240×56，位于浮球左侧），约 2.2s 后 `visible=false`；拖拽结束未触发 toast |
| AC-003 右键菜单 | pass | 右键后 `#32768` 菜单窗口出现；键盘选择“置顶”两次实测 WS_EX_TOPMOST `true→false→true`；“关于”出现 `#32770` 对话框；“发送文件…”出现文件选择对话框，取消后日志 `cancelled by user`、无面板、进程存活；“退出”后进程结束（选中文件后的面板弹出见 §11.5） |
| AC-004 回归 | pass | 拖拽：窗口位移 (-60,-30) 与光标位移一致；拖入：日志 `dropped files: [...]`、浮球显示 `1`、面板左缘 = 浮球右缘 +8；选择 Mock-PC-A 后面板隐藏、浮球显示 `ok` |

### 11.5 残留风险与未覆盖项

- 动效流畅度只在 `--disable-gpu`（软件合成）下目测；未做帧率测量。若面板将来变成富 UI，需重新评估。
- 提示气泡是第三个 WebView2 窗口；在 `--process-per-site` 下与浮球/面板共享 renderer，内存增量小但未单独测量。
- 原生菜单弹窗截图未捕获（与 §6 托盘菜单相同的截帧限制），以窗口存在性 + 菜单命令效果作为证据。
- “发送文件…”的**选中文件**动作未自动化：已验证对话框打开与取消路径，选中后的面板弹出复用拖放已验证的 `openTargetPanel(files)`；发布前需人工在对话框里点选一次文件确认。
- OS 级资源管理器拖拽仍未实测（§4.2 的缺口保持不变）。

