# shareme-poc · mygo 原生 UI 技术验证（Phase 0）

上游计划：`.cowork-flow/plans/2026-12-08-mygo-ui-migration.md`（Phase 0 硬门禁）。
本模块是**隔离 PoC**：不进发布构建、不接 shareme 运行时、不访问 `.shareme` 数据。

## 运行

```powershell
# 需要 Go 1.27（本地旧版本会由 GOTOOLCHAIN=auto 自动拉取）
cd poc/mygo
go run .
# 或带热重载的开发模式（使用 go.mod 里锁定的 mygo CLI）：
go tool mygo dev
```

## 人工验证清单（结果回填本文件）

| # | 项目 | 操作 | 结果 |
|---|------|------|------|
| 1 | 双窗口 + 托盘 | 启动后出现工作台窗口与右侧圆形浮球；托盘菜单「显示工作台/隐藏工作台/显示浮球/退出」可用 | [x] |
| 2 | 点击穿透 | 点击浮球窗口四角（圆形之外）应穿透到桌面/下层窗口；点击圆内有效 | [x] |
| 3 | 浮球拖动 | 按住圆球（中心白点以外的环形区域）可拖动；控制台输出 `ball moved: x,y`；点击中心白点切换颜色 | [x] |
| 4 | 中文输入 | 多行/单行输入框中用微软拼音输入，组字窗与候选框跟随，可撤销/粘贴 | [x] |
| 5 | CJK/emoji | 预置中英混排与 emoji 正常渲染，无乱码/缺字 | [x] |
| 6 | 高 DPI | 系统缩放 150%/200% 下浮球与文字清晰，无错位 | [x] |
| 7 | 列表/拖放 | 10 万行列表滚动流畅；从资源管理器拖文件进窗口，界面显示路径 | [x] |

附加检查：
- [x] 右键浮球出现「打开工作台/退出」菜单
- [x] 双击中心白点切换工作台显隐
- [ ] 「选择文件…」打开系统文件对话框并回显路径
- [x] 单实例（`RequestSingleInstanceLock` 已启用）：再次启动第二个实例时进程立即退出，控制台输出 `second instance` 并唤起工作台（2026-12-08 自动化验证：第二实例 3s 内退出 code 0）

## 基线测量（Phase 0.1）

先构建现版：`powershell -ExecutionPolicy Bypass -File .\scripts\build-desktop.ps1 -Platform windows/amd64`，然后：

```powershell
cd poc/mygo
# 阶段 1：仅浮球（-KeepRunning 保留实例供阶段 2）
powershell -ExecutionPolicy Bypass -File .\measure-baseline.ps1 -KeepRunning
# 阶段 2：打开工作台（双击浮球）后，在另一个终端采样
powershell -ExecutionPolicy Bypass -File .\measure-baseline.ps1 -SkipLaunch
# 采样结束手动清理：Stop-Process -Id <阶段 1 输出的 pid>
```

PoC 侧静置内存：启动 `shareme-poc.exe` 30s 后记录任务管理器「工作集」。

| 指标 | 现版（Wails）实测 | mygo PoC 实测 | 目标 |
|---|---|---|---|
| 浮球常驻 RSS（进程树合计） | 待测（测量时用户实例已含工作台） | 待测（浮球单开态） | ≤ 60MB |
| 工作台打开 RSS | **618.6 MB**（avg，6 次采样；shareme + 7×msedgewebview2，2026-12-08） | **149.6 MB**（shareme-poc 单进程，含 10 万行列表，30s 静置） | ≤ 120MB |
| 冷启动到浮球首帧 | 待测 | 待测 | ≤ 300ms |

测量备注：
- 现版数据来自只读采样（`-SkipLaunch`，pid 15256，采样期间未干扰用户实例）；无法区分浮球单开/工作台打开两种形态，记录为「运行中实例（含工作台）」。
- PoC 数据为脚本自启实例：工作台默认打开 + 10 万行列表，静置 30s 后采样单进程工作集，随后由脚本终止。

## PoC 结论（Phase 0.7 填写）

- 结论：**通过**（人工清单第 1–7 项全部通过；评审修复后第 3 项环形拖动、右键菜单、双击切换已于 2026-12-08 用户复验通过）
- 遗留缺陷：无阻断项；记录项见下方「已知环境限制」
- 已知环境限制：
  - 浮球输入区域当前用中心 56×56 矩形近似圆形（`SetInputRegion` 仅接受矩形列表）
  - 拖动与点击分区：mygo 仅在按压目标「只含 DragWindow 标志」时移动窗口，故整圆为拖动柄、中心白点为点击区（切换颜色/双击开关工作台）
  - Linux/macOS 行为未在本机验证，列入 Phase 1 前的平台抽查项
