package workbench

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
	"shareme/backend/internal/updater"
)

var (
	settingsLoading    = ui.NewSignal(false)
	settingsLoaded     = ui.NewSignal(false)
	settingsApplied    = ui.NewSignal(appruntime.SettingsSnapshot{})
	settingsNameDraft  = ui.NewSignal("")
	settingsDirDraft   = ui.NewSignal("")
	settingsLimitDraft = ui.NewSignal("")

	settingsBusy         = ui.NewSignal(false)
	settingsError        = ui.NewSignal("")
	settingsNotice       = ui.NewSignal("")
	settingsCommandError = ui.NewSignal("")

	// updateState 承载设置页更新卡的全部派生展示（单信号整体替换，
	// 与 v3 updateStatus 对象语义对齐）。
	updateState = ui.NewSignal(updateViewModel{})

	applyConfirmOpen = ui.NewSignal(false)
	applyBusy        = ui.NewSignal(false)
)

const settingsAutoCheckHint = "自动检查会在应用启动后运行，也可以立即检查。"

type updateViewModel struct {
	Loaded         bool
	AppVersion     string
	Phase          string
	CurrentVersion string
	LatestVersion  string
	ReleaseNotes   string
	ReleaseURL     string
	Progress       float64
	Error          string
}

// resetSettingsAssistState 复位设置与更新全部辅助状态（测试隔离用）。
func resetSettingsAssistState() {
	settingsLoading.Set(false)
	settingsLoaded.Set(false)
	settingsApplied.Set(appruntime.SettingsSnapshot{})
	settingsNameDraft.Set("")
	settingsDirDraft.Set("")
	settingsLimitDraft.Set("")
	settingsBusy.Set(false)
	settingsError.Set("")
	settingsNotice.Set("")
	settingsCommandError.Set("")
	updateState.Set(updateViewModel{})
	applyConfirmOpen.Set(false)
	applyBusy.Set(false)
}

// BeginSettingsLoad 标记设置加载中（壳发起 GetSettings 前调用）。
func BeginSettingsLoad() {
	settingsLoading.Set(true)
}

// NotifySettingsLoaded 应用设置加载结果：失败在命令错误行提示并保持
// 未加载态（输入与保存被禁，对齐 v3 chip 语义）。
func NotifySettingsLoaded(settings appruntime.SettingsSnapshot, err error) {
	settingsLoading.Set(false)
	if err != nil {
		settingsCommandError.Set("读取本机设置失败")
		return
	}
	settingsLoaded.Set(true)
	settingsApplied.Set(settings)
	settingsNameDraft.Set(settings.DeviceName)
	settingsDirDraft.Set(settings.DownloadDir)
	settingsLimitDraft.Set(strconv.FormatInt(settings.MaxAutoAcceptFileMB, 10))
}

// NotifySaveSettingsResult 应用设置保存结果：成功回填快照并同步导航/设置
// 侧栏的本机名，失败在表单错误行显示服务端细节。
func NotifySaveSettingsResult(updated appruntime.SettingsSnapshot, err error) {
	settingsBusy.Set(false)
	if err != nil {
		settingsError.Set(err.Error())
		return
	}
	settingsError.Set("")
	settingsApplied.Set(updated)
	settingsNameDraft.Set(updated.DeviceName)
	settingsDirDraft.Set(updated.DownloadDir)
	settingsLimitDraft.Set(strconv.FormatInt(updated.MaxAutoAcceptFileMB, 10))
	settingsNotice.Set("设置已保存")
	store.Default().SetLocalDeviceName(updated.DeviceName)
}

func NotifyAppInfo(version string) {
	state := updateState.Get()
	state.AppVersion = version
	updateState.Set(state)
}

// NotifyUpdateStatus 覆盖更新状态（自动检查、手动检查、下载轮询共用）。
func NotifyUpdateStatus(status updater.Status) {
	state := updateState.Get()
	updateState.Set(updateViewModel{
		Loaded:         true,
		AppVersion:     state.AppVersion,
		Phase:          status.Phase,
		CurrentVersion: status.CurrentVersion,
		LatestVersion:  status.LatestVersion,
		ReleaseNotes:   status.ReleaseNotes,
		ReleaseURL:     status.ReleaseURL,
		Progress:       status.Progress,
		Error:          status.Error,
	})
}

// NotifyUpdateCommandError 显示更新命令级错误（状态刷新不可用时的回退）。
func NotifyUpdateCommandError(msg string) {
	settingsCommandError.Set(msg)
}

// NotifyApplyUpdateResult 应用安装启动结果：失败关闭确认框并显示错误行；
// 成功路径由桌面壳退出进程完成。
func NotifyApplyUpdateResult(err error) {
	applyBusy.Set(false)
	if err != nil {
		applyConfirmOpen.Set(false)
		settingsCommandError.Set(err.Error())
	}
}

func settingsInputDisabled() bool {
	return settingsBusy.Get() || settingsLoading.Get() || !settingsLoaded.Get()
}

// submitSettings 校验并提交设置：顺序与文案对齐 v3（名称→目录→上限），
// 提交前 trim 名称与目录。
func submitSettings() {
	if settingsInputDisabled() {
		return
	}
	name := strings.TrimSpace(settingsNameDraft.Get())
	dir := strings.TrimSpace(settingsDirDraft.Get())
	if name == "" {
		settingsError.Set("请输入本机设备名称")
		settingsNotice.Set("")
		return
	}
	if dir == "" {
		settingsError.Set("请输入下载目录")
		settingsNotice.Set("")
		return
	}
	limit, err := strconv.ParseInt(strings.TrimSpace(settingsLimitDraft.Get()), 10, 64)
	if err != nil || limit <= 0 {
		settingsError.Set("自动接收上限必须是大于 0 的整数 MB")
		settingsNotice.Set("")
		return
	}
	if viewHooks.OnSaveSettings == nil {
		return
	}
	settingsBusy.Set(true)
	settingsError.Set("")
	settingsNotice.Set("")
	settingsCommandError.Set("")
	viewHooks.OnSaveSettings(appruntime.SettingsSnapshot{
		DeviceName:          name,
		DownloadDir:         dir,
		MaxAutoAcceptFileMB: limit,
	})
}

// checkUpdate 先置乐观检查态（清空命令错误）再回调壳异步请求。
func checkUpdate() {
	if updateState.Get().Phase == "checking" || viewHooks.OnCheckUpdate == nil {
		return
	}
	state := updateState.Get()
	state.Loaded = true
	state.Phase = "checking"
	state.Progress = 0
	state.Error = ""
	updateState.Set(state)
	settingsCommandError.Set("")
	viewHooks.OnCheckUpdate()
}

// downloadUpdate 先置乐观下载态（0%），进度由壳轮询刷新。
func downloadUpdate() {
	if updateState.Get().Phase == "downloading" || viewHooks.OnDownloadUpdate == nil {
		return
	}
	state := updateState.Get()
	state.Loaded = true
	state.Phase = "downloading"
	state.Progress = 0
	state.Error = ""
	updateState.Set(state)
	settingsCommandError.Set("")
	viewHooks.OnDownloadUpdate()
}

func cancelDownload() {
	if viewHooks.OnCancelUpdate == nil {
		return
	}
	viewHooks.OnCancelUpdate()
}

func openReleasePage() {
	if viewHooks.OnOpenReleasePage == nil {
		return
	}
	viewHooks.OnOpenReleasePage()
}

func openApplyConfirm() {
	if applyBusy.Get() {
		return
	}
	applyConfirmOpen.Set(true)
}

func confirmApplyUpdate() {
	if applyBusy.Get() || viewHooks.OnApplyUpdate == nil {
		return
	}
	applyBusy.Set(true)
	settingsCommandError.Set("")
	viewHooks.OnApplyUpdate()
}

// settingsPanel 绘制设置主区：常规设置、软件更新与网络提示卡片。
func settingsPanel(st *store.Store) {
	ui.ScrollView().ScrollbarStyle(workbenchScrollbarStyle()).
		Style(s.Grow(1), s.Height(s.Fill), s.Background(bgColor)).
		Children(func() {
			ui.Column().
				Style(s.Width(s.Fill), s.Padding(24), s.Gap(12)).
				Children(func() {
					ui.Text("设置").Style(s.FontSize(11), s.TextColor(mutedColor))
					ui.Text("设置").
						Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(textColor))
					ui.Text(func() string {
						return settingsCommandError.Get()
					}).Style(s.FontSize(11), s.TextColor(errorColor))
					generalSettingsCard()
					themeCard()
					updateCard()
					issuesCard(st)
				})
		})
}

func generalSettingsCard() {
	ui.Column().
		Label("常规设置卡片").
		Style(append(cardAttrs(), s.Width(s.Fill), s.Gap(10), s.Padding(18))...).
		Children(func() {
			ui.Text("常规设置").
				Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(secondaryColor))
			ui.Text("本机设备名称").
				Style(s.FontSize(12), s.TextColor(secondaryColor))
			ui.TextInput(settingsNameDraft).
				Placeholder("例如：小鱼的工作站").
				MaxLength(32).
				ReadOnly(settingsInputDisabled).
				OnSubmit(func() { submitSettings() }).
				Style(append(inputAttrs(), s.Width(s.Fill))...).
				Label("设备名称")
			ui.Text("下载目录").
				Style(s.FontSize(12), s.TextColor(secondaryColor))
			ui.TextInput(settingsDirDraft).
				Placeholder("接收文件的保存目录").
				ReadOnly(settingsInputDisabled).
				OnSubmit(func() { submitSettings() }).
				Style(append(inputAttrs(), s.Width(s.Fill))...).
				Label("下载目录")
			ui.Text("自动接收文件上限（MB）").
				Style(s.FontSize(12), s.TextColor(secondaryColor))
			ui.TextInput(settingsLimitDraft).
				Placeholder("例如：200").
				ReadOnly(settingsInputDisabled).
				OnSubmit(func() { submitSettings() }).
				Style(append(inputAttrs(), s.Width(s.Fill))...).
				Label("自动接收上限（MB）")
			ui.Row().
				Style(s.Align(s.Center), s.Gap(8)).
				Children(func() {
					ui.ButtonBase().
						AccessDisabled(settingsInputDisabled).
						OnClick(func() { submitSettings() }).
						Style(controlButtonAttrs(tonePrimary)...).
						Children(func() {
							ui.Text(func() string {
								if settingsBusy.Get() {
									return "保存中…"
								}
								return "保存设置"
							}).Style(buttonLabelAttrs(tonePrimary)...)
						})
					ui.Show(func() bool { return !settingsLoaded.Get() }, func() {
						ui.Text(func() string {
							if settingsLoading.Get() {
								return "正在读取本机设置…"
							}
							return "尚未读取到本机设置"
						}).Style(append(badgeAttrs(badgeNeutral), s.TextColor(mutedColor))...)
					})
				})
			ui.Text(func() string {
				return settingsNotice.Get()
			}).Style(s.FontSize(10), s.TextColor(tealColor))
			ui.Text(func() string {
				return settingsError.Get()
			}).Style(s.FontSize(10), s.TextColor(errorColor))
		})
}

// themeCard 对齐 v3 外观设置卡：浅色/深色两个带预览色块的选项，
// 切换立即生效并交给壳持久化。
func themeCard() {
	ui.Column().
		Label("外观设置卡片").
		Style(append(cardAttrs(), s.Width(s.Fill), s.Gap(10), s.Padding(18))...).
		Children(func() {
			ui.Text("外观").
				Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(secondaryColor))
			ui.Text("选择浅色或深色主题，切换后立即生效并记住偏好。").
				Style(s.FontSize(12), s.TextColor(mutedColor))
			ui.Row().
				Style(s.Gap(12)).
				Children(func() {
					themeOption(false, "浅色")
					themeOption(true, "深色")
				})
		})
}

// themeOption 绘制主题选项：激活态 teal 边 + teal-soft 底 + teal-strong 字，
// 悬停转 teal 边（v3 .ms-theme-option）。
func themeOption(dark bool, label string) {
	active := func() bool { return themeDark.Get() == dark }
	ui.ButtonBase().
		Label(label+"主题").
		OnClick(func() { selectTheme(dark) }).
		Style(
			s.PaddingX(14), s.PaddingY(10), s.Radius(10),
			s.Gap(10), s.Align(s.Center),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if active() {
					return tealColor
				}
				return borderStrong
			}),
			s.Background(func() s.Color {
				if active() {
					return tealSoftBg
				}
				return fileCardBg
			}),
			s.Hover(s.BorderColor(tealColor)),
		).
		Children(func() {
			themePreview(dark)
			ui.Text(label).Style(
				s.FontSize(13),
				s.TextColor(func() s.Color {
					if active() {
						return tealStrong
					}
					return textColor
				}),
			)
		})
}

// themePreview 绘制 34×24 主题预览块（两条横杠示意内容行）。
func themePreview(dark bool) {
	bg, bar := themePreviewLightBg, themePreviewLightBar
	if dark {
		bg, bar = themePreviewDarkBg, themePreviewDarkBar
	}
	ui.Column().
		Style(
			s.Width(34), s.Height(24), s.Padding(4), s.Radius(6),
			s.BorderWidth(1), s.BorderColor(borderStrong),
			s.Background(bg),
			s.Justify(s.SpaceBetween),
		).
		Children(func() {
			ui.Box().Style(s.Height(5), s.Radius(3), s.Background(bar))
			ui.Box().Style(s.Height(5), s.Radius(3), s.Background(bar))
		})
}

func currentVersionLine() string {
	state := updateState.Get()
	version := state.AppVersion
	if version == "" {
		version = state.CurrentVersion
	}
	if version == "" {
		return "当前版本：正在读取版本…"
	}
	return "当前版本：" + version
}

func updateStatusLine() string {
	state := updateState.Get()
	if !state.Loaded {
		return "正在读取更新状态…"
	}
	switch state.Phase {
	case "checking":
		return "正在检查更新…"
	case "up-to-date":
		return "已是最新版本。"
	case "available":
		return "发现新版本 " + state.LatestVersion + "。"
	case "downloading":
		return fmt.Sprintf("正在下载 %s：%d%%", state.LatestVersion, int(math.Round(clampProgress(state.Progress))))
	case "ready":
		return fmt.Sprintf("新版本 %s 已下载并校验完成，重启后完成安装。", state.LatestVersion)
	case "error":
		return ""
	}
	return settingsAutoCheckHint
}

func clampProgress(progress float64) float64 {
	return math.Min(100, math.Max(0, progress))
}

func updateErrorLine() string {
	state := updateState.Get()
	if state.Error != "" {
		return state.Error
	}
	return "更新操作失败，请稍后重试。"
}

func updateShowReleaseLink() bool {
	state := updateState.Get()
	if state.ReleaseURL == "" {
		return false
	}
	switch state.Phase {
	case "available", "ready", "error":
		return true
	}
	return false
}

func updateCard() {
	ui.Column().
		Label("软件更新卡片").
		Style(append(cardAttrs(), s.Width(s.Fill), s.Gap(10), s.Padding(18))...).
		Children(func() {
			ui.Text("软件更新").
				Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(secondaryColor))
			ui.Text(func() string {
				return currentVersionLine()
			}).Style(s.FontSize(11), s.TextColor(mutedColor))
			ui.Show(func() bool {
				return updateState.Get().Loaded && updateState.Get().Phase == "error"
			}, func() {
				ui.Text(func() string {
					return updateErrorLine()
				}).Style(s.FontSize(11), s.TextColor(errorColor))
			})
			ui.Show(func() bool {
				return !(updateState.Get().Loaded && updateState.Get().Phase == "error")
			}, func() {
				ui.Text(func() string {
					return updateStatusLine()
				}).Style(s.FontSize(11), s.TextColor(secondaryColor))
			})
			ui.Show(func() bool {
				return updateState.Get().Loaded && updateState.Get().Phase == "downloading"
			}, downloadProgressBar)
			ui.Show(func() bool {
				state := updateState.Get()
				phase := state.Phase
				return (phase == "available" || phase == "ready") && state.ReleaseNotes != ""
			}, func() {
				ui.ScrollView().ScrollbarStyle(workbenchScrollbarStyle()).
					Style(s.MaxHeight(160), s.Width(s.Fill)).
					Children(func() {
						ui.Text(func() string {
							return updateState.Get().ReleaseNotes
						}).Style(s.FontSize(10), s.TextColor(mutedColor))
					})
			})
			ui.Row().
				Style(s.Align(s.Center), s.Gap(8)).
				Children(func() {
					ui.Show(func() bool {
						return updateState.Get().Phase == "downloading"
					}, func() {
						updateSecondaryButton("取消下载", func() bool { return false }, cancelDownload)
					})
					ui.Show(func() bool {
						return updateState.Get().Phase == "available"
					}, func() {
						updatePrimaryButton("下载更新", func() bool { return false }, downloadUpdate)
					})
					ui.Show(func() bool {
						return updateState.Get().Phase == "ready"
					}, func() {
						updatePrimaryButton("立即重启安装", func() bool { return false }, openApplyConfirm)
					})
					ui.Show(updateShowReleaseLink, func() {
						updateSecondaryButton("打开发布页面", func() bool { return false }, openReleasePage)
					})
					ui.Show(func() bool {
						return updateState.Get().Phase != "downloading"
					}, func() {
						updateSecondaryButton(func() string {
							if updateState.Get().Phase == "checking" {
								return "检查中…"
							}
							return "检查更新"
						}, func() bool {
							return updateState.Get().Phase == "checking"
						}, checkUpdate)
					})
				})
		})
}

func downloadProgressBar() {
	ui.Row().
		Style(s.Align(s.Center), s.Gap(8)).
		Children(func() {
			ui.Box().
				Style(s.Width(260), s.Height(6), s.Radius(3), s.Background(trackBg)).
				Children(func() {
					ui.Box().
						Style(
							s.Width(func() float32 {
								return 2.6 * float32(clampProgress(updateState.Get().Progress))
							}),
							s.Height(6), s.Radius(3), s.Background(progressBarBg),
						)
				})
			ui.Text(func() string {
				return fmt.Sprintf("%d%%", int(math.Round(clampProgress(updateState.Get().Progress))))
			}).Style(s.FontSize(10), s.TextColor(mutedColor))
		})
}

// updatePrimaryButton/updateSecondaryButton 绘制更新卡按钮；label 支持
// 静态文案或响应式文案（检查中…），disabled 同时作用于语义与点击。
func updatePrimaryButton(label any, disabled func() bool, onClick func()) {
	updateActionButton(label, disabled, tonePrimary, onClick)
}

func updateSecondaryButton(label any, disabled func() bool, onClick func()) {
	updateActionButton(label, disabled, toneSecondary, onClick)
}

func updateActionButton(label any, disabled func() bool, tone controlTone, onClick func()) {
	ui.ButtonBase().
		AccessDisabled(disabled).
		OnClick(func() {
			if disabled() {
				return
			}
			onClick()
		}).
		Style(controlButtonAttrs(tone)...).
		Children(func() {
			text := func() string {
				if fn, ok := label.(func() string); ok {
					return fn()
				}
				return label.(string)
			}
			ui.Text(func() string { return text() }).
				Style(buttonLabelAttrs(tone)...)
		})
}

// healthIssues 从健康快照提取网络提示列表；后端当前不下发 issues，
// 兼容 []string 与 []any 两种编码。
func healthIssues(sn appruntime.BootstrapSnapshot) []string {
	raw, ok := sn.Health["issues"]
	if !ok {
		return nil
	}
	switch value := raw.(type) {
	case []string:
		return value
	case []any:
		issues := make([]string, 0, len(value))
		for _, item := range value {
			if text, ok := item.(string); ok {
				issues = append(issues, text)
			}
		}
		return issues
	}
	return nil
}

// issuesCardModel 以 issues 合并串为 key，health 变化时 ui.For 以新 key
// 重建网络提示卡（Children 作用域不随版本帧重跑）。
type issuesCardModel struct {
	Key    string
	Issues []string
}

func issuesCard(st *store.Store) {
	ui.For(func() []issuesCardModel {
		st.Version().Get()
		issues := healthIssues(st.Snapshot())
		if len(issues) == 0 {
			return nil
		}
		return []issuesCardModel{{Key: strings.Join(issues, "\x1f"), Issues: issues}}
	}, func(model issuesCardModel) string {
		return model.Key
	}, func(model issuesCardModel) {
		ui.Column().
			Label("网络提示卡片").
			Style(append(cardAttrs(), s.Width(s.Fill), s.Gap(6), s.Padding(18))...).
			Children(func() {
				ui.Text("网络提示").
					Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(secondaryColor))
				for _, issue := range model.Issues {
					ui.Text(issue).Style(s.FontSize(12), s.TextColor(warnText))
				}
			})
	})
}

// settingsSidebarPanel 绘制设置侧栏：本机身份与服务状态。
func settingsSidebarPanel(st *store.Store) {
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(8)).
		Children(func() {
			ui.Text("本机").
				Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(textColor))
			ui.Row().
				Style(s.Width(s.Fill), s.Gap(10), s.Padding(12), s.Radius(10), s.Background(fileCardBg), s.Align(s.Center)).
				Children(func() {
					ui.Box().
						Style(s.Width(36), s.Height(36), s.Radius(10), s.Background(tealColor), s.Align(s.Center), s.Justify(s.Center)).
						Children(func() {
							ui.Text(func() string {
								st.Version().Get()
								return buildShortName(st.Snapshot().LocalDeviceName)
							}).Style(
								s.Width(36),
								s.MaxLines(1),
								s.TextAlign(s.Center),
								s.FontSize(12),
								s.FontWeight(s.Bold),
								s.TextColor(onAccent),
							)
						})
					ui.Column().
						Style(s.Grow(1), s.Gap(2)).
						Children(func() {
							ui.Text("本机设备").Style(s.FontSize(10), s.TextColor(mutedColor))
							ui.Text(func() string {
								st.Version().Get()
								return st.Snapshot().LocalDeviceName
							}).Style(s.MaxLines(1), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(textColor))
							ui.Text(func() string {
								st.Version().Get()
								return resolveServiceStatusText(healthStatus(st.Snapshot()))
							}).Style(s.FontSize(10), s.TextColor(func() s.Color {
								st.Version().Get()
								return serviceStatusColor(resolveServiceStatusTone(healthStatus(st.Snapshot())))
							}))
						})
				})
		})
}

// applyInstallDialog 安装更新确认框（v3 ConfirmDialog：420/22/14 + 34/8/13 按钮）。
func applyInstallDialog() {
	ui.Dialog(applyConfirmOpen, func(panel ui.Element) {
		panel.Label("安装更新确认框").Style(dialogPanelAttrs()...)
		ui.Text("安装更新").Style(dialogTitleAttrs()...)
		ui.Text(func() string {
			latest := updateState.Get().LatestVersion
			if latest != "" {
				return fmt.Sprintf("shareme 将退出，由更新助手替换为 %s 并重新启动。", latest)
			}
			return "shareme 将退出，由更新助手替换当前版本并重新启动。"
		}).Style(dialogBodyAttrs()...)
		ui.Row().
			Style(dialogActionsAttrs()...).
			Children(func() {
				ui.ButtonBase().
					AccessDisabled(func() bool { return applyBusy.Get() }).
					OnClick(func() {
						if applyBusy.Get() {
							return
						}
						applyConfirmOpen.Set(false)
					}).
					Style(controlButtonAttrs(toneSecondary)...).
					Children(func() {
						ui.Text("取消").Style(buttonLabelAttrs(toneSecondary)...)
					})
				ui.ButtonBase().
					AccessDisabled(func() bool { return applyBusy.Get() }).
					OnClick(func() { confirmApplyUpdate() }).
					Style(controlButtonAttrs(tonePrimary)...).
					Children(func() {
						ui.Text(func() string {
							if applyBusy.Get() {
								return "处理中…"
							}
							return "退出并安装"
						}).Style(buttonLabelAttrs(tonePrimary)...)
					})
			})
	})
}
