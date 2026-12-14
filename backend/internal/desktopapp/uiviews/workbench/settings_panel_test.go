package workbench

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
	"shareme/backend/internal/updater"
)

func settingsSystemSnapshot() appruntime.BootstrapSnapshot {
	return appruntime.BootstrapSnapshot{
		LocalDeviceName: "my-pc",
		Health:          map[string]any{"status": "ok"},
	}
}

func defaultSettings() appruntime.SettingsSnapshot {
	return appruntime.SettingsSnapshot{
		DeviceName:          "my-pc",
		DownloadDir:         `D:\shareme\downloads`,
		MaxAutoAcceptFileMB: 200,
	}
}

func idleUpdateStatus() updater.Status {
	return updater.Status{Phase: "idle", CurrentVersion: "1.0.0"}
}

func setupSettingsView(t *testing.T, sn appruntime.BootstrapSnapshot) *ui.Tester {
	t.Helper()
	resetWorkbench(t, sn)
	resetSettingsAssistState()
	tester := ui.NewTester(func() {
		settingsPanel(store.Default())
		applyInstallDialog()
	}, 900, 1000)
	t.Cleanup(tester.Close)
	return tester
}

func setupSettingsSidebar(t *testing.T, sn appruntime.BootstrapSnapshot) *ui.Tester {
	t.Helper()
	resetWorkbench(t, sn)
	resetSettingsAssistState()
	tester := ui.NewTester(func() { settingsSidebarPanel(store.Default()) }, 280, 600)
	t.Cleanup(tester.Close)
	return tester
}

func loadDefaultSettings(t *testing.T, tester *ui.Tester) {
	t.Helper()
	NotifySettingsLoaded(defaultSettings(), nil)
	NotifyAppInfo("1.0.0")
	NotifyUpdateStatus(idleUpdateStatus())
	tester.Frame()
}

func TestSettingsPanelPrefillAndVersion(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	loadDefaultSettings(t, tester)

	if settingsNameDraft.Get() != "my-pc" {
		t.Fatalf("name draft = %q, want my-pc", settingsNameDraft.Get())
	}
	if settingsDirDraft.Get() != `D:\shareme\downloads` {
		t.Fatalf("dir draft = %q", settingsDirDraft.Get())
	}
	if settingsLimitDraft.Get() != "200" {
		t.Fatalf("limit draft = %q, want 200", settingsLimitDraft.Get())
	}
	if settingsApplied.Get() != defaultSettings() {
		t.Fatalf("applied = %+v", settingsApplied.Get())
	}
	for _, text := range []string{"设置", "常规设置", "保存设置", "软件更新", "当前版本：1.0.0", "自动检查会在应用启动后运行，也可以立即检查。", "检查更新", "本机设备名称", "自动接收文件上限（MB）"} {
		if !tester.HasText(text) {
			t.Fatalf("settings text %q missing, texts=%q", text, tester.Texts())
		}
	}
	// 「下载目录」可见标签与输入框无障碍名同名：按节点计数区分
	// （删除可见标签后只剩无障碍名一个节点）。
	if got := countNodesContaining(tester, "下载目录"); got < 2 {
		t.Fatalf("visible 下载目录 label missing, nodes=%d", got)
	}
	if tester.HasText("尚未读取到本机设置") || tester.HasText("正在读取本机设置…") {
		t.Fatalf("loaded panel must hide load chip, texts=%q", tester.Texts())
	}
}

func TestSettingsSaveValidation(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	loadDefaultSettings(t, tester)
	called := 0
	SetHooks(Hooks{OnSaveSettings: func(appruntime.SettingsSnapshot) { called++ }})
	defer SetHooks(Hooks{})

	settingsNameDraft.Set("   ")
	tester.Frame()
	if err := tester.Click("保存设置"); err != nil {
		t.Fatalf("click save with blank name: %v", err)
	}
	tester.Frame()
	if !tester.HasText("请输入本机设备名称") {
		t.Fatalf("blank name error missing, texts=%q", tester.Texts())
	}

	settingsNameDraft.Set("my-pc")
	settingsDirDraft.Set(" ")
	tester.Frame()
	if err := tester.Click("保存设置"); err != nil {
		t.Fatalf("click save with blank dir: %v", err)
	}
	tester.Frame()
	if !tester.HasText("请输入下载目录") {
		t.Fatalf("blank dir error missing, texts=%q", tester.Texts())
	}

	settingsDirDraft.Set(`D:\shareme\downloads`)
	for _, limit := range []string{"0", "-1", "1.5", ""} {
		settingsLimitDraft.Set(limit)
		tester.Frame()
		if err := tester.Click("保存设置"); err != nil {
			t.Fatalf("click save with limit %q: %v", limit, err)
		}
		tester.Frame()
		if !tester.HasText("自动接收上限必须是大于 0 的整数 MB") {
			t.Fatalf("invalid limit %q error missing, texts=%q", limit, tester.Texts())
		}
	}
	if called != 0 {
		t.Fatalf("validation must not invoke save hook, called=%d", called)
	}
}

func TestSettingsSaveSuccessSyncsLocalName(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	loadDefaultSettings(t, tester)

	var got []appruntime.SettingsSnapshot
	SetHooks(Hooks{OnSaveSettings: func(settings appruntime.SettingsSnapshot) {
		got = append(got, settings)
	}})
	defer SetHooks(Hooks{})

	settingsNameDraft.Set("  小鱼的工作站  ")
	settingsDirDraft.Set(` E:\inbox `)
	settingsLimitDraft.Set("512")
	tester.Frame()
	if err := tester.Click("保存设置"); err != nil {
		t.Fatalf("click save: %v", err)
	}
	tester.Frame()
	want := appruntime.SettingsSnapshot{DeviceName: "小鱼的工作站", DownloadDir: `E:\inbox`, MaxAutoAcceptFileMB: 512}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("saved = %+v, want %+v", got, want)
	}
	if !settingsBusy.Get() || !tester.HasText("保存中…") {
		t.Fatalf("save must be busy, texts=%q", tester.Texts())
	}
	// busy 期间重复点击不重复提交。
	if err := tester.Click("保存中…"); err != nil {
		t.Fatalf("click save while busy: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("busy must guard duplicate save, got %d", len(got))
	}

	NotifySaveSettingsResult(want, nil)
	tester.Frame()
	if settingsBusy.Get() {
		t.Fatalf("busy must clear after save result")
	}
	if !tester.HasText("设置已保存") {
		t.Fatalf("saved notice missing, texts=%q", tester.Texts())
	}
	if settingsApplied.Get() != want {
		t.Fatalf("applied = %+v, want %+v", settingsApplied.Get(), want)
	}
	if settingsNameDraft.Get() != "小鱼的工作站" || settingsLimitDraft.Get() != "512" {
		t.Fatalf("drafts not synced: (%q,%q)", settingsNameDraft.Get(), settingsLimitDraft.Get())
	}
	if got := store.Default().Snapshot().LocalDeviceName; got != "小鱼的工作站" {
		t.Fatalf("local device name = %q, want 小鱼的工作站", got)
	}
}

func TestSettingsEnterSubmits(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	loadDefaultSettings(t, tester)
	var got []appruntime.SettingsSnapshot
	SetHooks(Hooks{OnSaveSettings: func(settings appruntime.SettingsSnapshot) {
		got = append(got, settings)
	}})
	defer SetHooks(Hooks{})

	if err := tester.Focus("自动接收上限（MB）"); err != nil {
		t.Fatalf("focus limit input: %v", err)
	}
	settingsLimitDraft.Set("300")
	tester.Frame()
	if err := tester.Focus("自动接收上限（MB）"); err != nil {
		t.Fatalf("refocus limit input: %v", err)
	}
	tester.Key(0, ui.KeyEnter)
	if len(got) != 1 || got[0].MaxAutoAcceptFileMB != 300 {
		t.Fatalf("enter submit = %+v", got)
	}
}

func TestSettingsSaveFailureShowsServerError(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	loadDefaultSettings(t, tester)
	SetHooks(Hooks{OnSaveSettings: func(appruntime.SettingsSnapshot) {}})
	defer SetHooks(Hooks{})

	if err := tester.Click("保存设置"); err != nil {
		t.Fatalf("click save: %v", err)
	}
	NotifySaveSettingsResult(appruntime.SettingsSnapshot{}, errors.New("磁盘不可写"))
	tester.Frame()
	if !tester.HasText("磁盘不可写") {
		t.Fatalf("server error missing, texts=%q", tester.Texts())
	}
	if tester.HasText("设置已保存") {
		t.Fatalf("failure must not show saved notice, texts=%q", tester.Texts())
	}
	if settingsBusy.Get() {
		t.Fatalf("busy must clear after failure")
	}
	if settingsApplied.Get() != defaultSettings() {
		t.Fatalf("applied must keep previous settings on failure, got %+v", settingsApplied.Get())
	}
}

func TestSettingsSaveClearsCommandError(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	loadDefaultSettings(t, tester)
	SetHooks(Hooks{OnSaveSettings: func(appruntime.SettingsSnapshot) {}})
	defer SetHooks(Hooks{})

	NotifyUpdateCommandError("检查更新失败：网络不可达")
	tester.Frame()
	if !tester.HasText("检查更新失败：网络不可达") {
		t.Fatalf("command error row missing, texts=%q", tester.Texts())
	}

	if err := tester.Click("保存设置"); err != nil {
		t.Fatalf("click save: %v", err)
	}
	tester.Frame()
	if tester.HasText("检查更新失败：网络不可达") {
		t.Fatalf("save start must clear stale command error, texts=%q", tester.Texts())
	}
}

func TestSettingsSidebarNameSyncAfterSave(t *testing.T) {
	tester := setupSettingsSidebar(t, settingsSystemSnapshot())
	if !tester.HasText("my-pc") {
		t.Fatalf("initial sidebar name missing, texts=%q", tester.Texts())
	}

	updated := defaultSettings()
	updated.DeviceName = "小鱼的工作站"
	NotifySaveSettingsResult(updated, nil)
	tester.Frame()
	if !tester.HasText("小鱼的工作站") || tester.HasText("my-pc") {
		t.Fatalf("sidebar must follow saved device name, texts=%q", tester.Texts())
	}
}

func TestSettingsLoadFailureBlocksSave(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	NotifySettingsLoaded(appruntime.SettingsSnapshot{}, errors.New("load failed"))
	tester.Frame()
	if !tester.HasText("读取本机设置失败") || !tester.HasText("尚未读取到本机设置") {
		t.Fatalf("load failure copy missing, texts=%q", tester.Texts())
	}
	called := 0
	SetHooks(Hooks{OnSaveSettings: func(appruntime.SettingsSnapshot) { called++ }})
	defer SetHooks(Hooks{})
	settingsNameDraft.Set("my-pc")
	settingsDirDraft.Set(`D:\x`)
	settingsLimitDraft.Set("10")
	tester.Frame()
	if err := tester.Click("保存设置"); err != nil {
		t.Fatalf("click save while unloaded: %v", err)
	}
	if called != 0 {
		t.Fatalf("unloaded panel must not save, called=%d", called)
	}
}

func TestSettingsSidebarServiceStatus(t *testing.T) {
	cases := []struct {
		name   string
		health map[string]any
		want   string
	}{
		{"ok", map[string]any{"status": "ok"}, "本机服务已就绪"},
		{"degraded", map[string]any{"status": "degraded"}, "网络状态需要关注"},
		{"error", map[string]any{"status": "error"}, "传输服务异常"},
		{"empty", nil, "正在同步局域网状态"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sn := appruntime.BootstrapSnapshot{LocalDeviceName: "my-pc", Health: c.health}
			tester := setupSettingsSidebar(t, sn)
			for _, text := range []string{"本机设备", "my-pc", c.want} {
				if !tester.HasText(text) {
					t.Fatalf("sidebar text %q missing, texts=%q", text, tester.Texts())
				}
			}
		})
	}
}

func TestSettingsIssuesCard(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		LocalDeviceName: "my-pc",
		Health:          map[string]any{"status": "ok", "issues": []string{"广播端口被占用", "发现服务降级"}},
	}
	tester := setupSettingsView(t, sn)
	for _, text := range []string{"网络提示", "广播端口被占用", "发现服务降级"} {
		if !tester.HasText(text) {
			t.Fatalf("issues text %q missing, texts=%q", text, tester.Texts())
		}
	}

	clean := setupSettingsView(t, settingsSystemSnapshot())
	if clean.HasText("网络提示") {
		t.Fatalf("no issues must hide card, texts=%q", clean.Texts())
	}

	anyIssue := setupSettingsView(t, appruntime.BootstrapSnapshot{
		LocalDeviceName: "my-pc",
		Health:          map[string]any{"status": "ok", "issues": []any{"发现服务降级"}},
	})
	if !anyIssue.HasText("发现服务降级") {
		t.Fatalf("[]any issues must render, texts=%q", anyIssue.Texts())
	}
}

func TestSettingsIssuesCardReactive(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	if tester.HasText("网络提示") {
		t.Fatalf("issues card must start hidden, texts=%q", tester.Texts())
	}

	st := store.Default()
	st.Apply(api.Event{EventSeq: 1, Payload: map[string]any{"status": "ok", "issues": []string{"广播端口被占用"}}})
	tester.Frame()
	if !tester.HasText("网络提示") || !tester.HasText("广播端口被占用") {
		t.Fatalf("issues card must appear on health update, texts=%q", tester.Texts())
	}

	st.Apply(api.Event{EventSeq: 2, Payload: map[string]any{"status": "ok", "issues": []string{"发现服务降级"}}})
	tester.Frame()
	if tester.HasText("广播端口被占用") || !tester.HasText("发现服务降级") {
		t.Fatalf("issues card must replace content, texts=%q", tester.Texts())
	}

	st.Apply(api.Event{EventSeq: 3, Payload: map[string]any{"status": "ok", "issues": []string{}}})
	tester.Frame()
	if tester.HasText("网络提示") {
		t.Fatalf("issues card must hide when cleared, texts=%q", tester.Texts())
	}
}

func TestUpdatePanelInitialAndIdle(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	if !tester.HasText("正在读取更新状态…") || !tester.HasText("当前版本：正在读取版本…") {
		t.Fatalf("initial update copy missing, texts=%q", tester.Texts())
	}

	NotifyAppInfo("1.0.0")
	tester.Frame()
	if !tester.HasText("当前版本：1.0.0") {
		t.Fatalf("app version line missing, texts=%q", tester.Texts())
	}

	NotifyUpdateStatus(idleUpdateStatus())
	tester.Frame()
	if !tester.HasText("自动检查会在应用启动后运行，也可以立即检查。") || !tester.HasText("检查更新") {
		t.Fatalf("idle copy missing, texts=%q", tester.Texts())
	}
}

func TestUpdateCheckOptimisticAndGuarded(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	loadDefaultSettings(t, tester)
	checks := 0
	SetHooks(Hooks{OnCheckUpdate: func() { checks++ }})
	defer SetHooks(Hooks{})

	if err := tester.Click("检查更新"); err != nil {
		t.Fatalf("click check: %v", err)
	}
	tester.Frame()
	if checks != 1 {
		t.Fatalf("check hook = %d, want 1", checks)
	}
	if !tester.HasText("正在检查更新…") || !tester.HasText("检查中…") {
		t.Fatalf("optimistic checking copy missing, texts=%q", tester.Texts())
	}
	if err := tester.Click("检查中…"); err != nil {
		t.Fatalf("click disabled check: %v", err)
	}
	if checks != 1 {
		t.Fatalf("checking must guard duplicate, got %d", checks)
	}

	NotifyUpdateStatus(updater.Status{Phase: "up-to-date", CurrentVersion: "1.0.0", LatestVersion: "1.0.0"})
	tester.Frame()
	if !tester.HasText("已是最新版本。") || tester.HasText("正在检查更新…") {
		t.Fatalf("up-to-date copy wrong, texts=%q", tester.Texts())
	}
	if !tester.HasText("检查更新") {
		t.Fatalf("check button must restore, texts=%q", tester.Texts())
	}
}

func availableStatus() updater.Status {
	return updater.Status{
		Phase:          "available",
		CurrentVersion: "1.0.0",
		LatestVersion:  "1.2.0",
		ReleaseNotes:   "修复若干问题",
		ReleaseURL:     "https://github.com/fishlikewater/shareme/releases/tag/v1.2.0",
	}
}

func TestUpdateAvailableDownloadFlow(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	loadDefaultSettings(t, tester)

	NotifyUpdateStatus(availableStatus())
	tester.Frame()
	for _, text := range []string{"发现新版本 1.2.0。", "修复若干问题", "下载更新", "打开发布页面"} {
		if !tester.HasText(text) {
			t.Fatalf("available text %q missing, texts=%q", text, tester.Texts())
		}
	}

	// 无 ReleaseURL 时隐藏发布页链接。
	noURL := availableStatus()
	noURL.ReleaseURL = ""
	NotifyUpdateStatus(noURL)
	tester.Frame()
	if tester.HasText("打开发布页面") {
		t.Fatalf("release link must hide without url, texts=%q", tester.Texts())
	}
	NotifyUpdateStatus(availableStatus())
	tester.Frame()

	downloads, cancels := 0, 0
	SetHooks(Hooks{
		OnDownloadUpdate: func() { downloads++ },
		OnCancelUpdate:   func() { cancels++ },
	})
	defer SetHooks(Hooks{})

	if err := tester.Click("下载更新"); err != nil {
		t.Fatalf("click download: %v", err)
	}
	tester.Frame()
	if downloads != 1 || !tester.HasText("正在下载 1.2.0：0%") {
		t.Fatalf("optimistic download state wrong, downloads=%d texts=%q", downloads, tester.Texts())
	}

	downloading := availableStatus()
	downloading.Phase = "downloading"
	downloading.Progress = 42
	NotifyUpdateStatus(downloading)
	tester.Frame()
	if !tester.HasText("正在下载 1.2.0：42%") || !tester.HasText("取消下载") {
		t.Fatalf("downloading copy missing, texts=%q", tester.Texts())
	}
	if tester.HasText("检查更新") || tester.HasText("下载更新") {
		t.Fatalf("downloading must hide other actions, texts=%q", tester.Texts())
	}

	if err := tester.Click("取消下载"); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	if cancels != 1 {
		t.Fatalf("cancel hook = %d, want 1", cancels)
	}
}

func TestUpdateReadyApplyConfirmFlow(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	loadDefaultSettings(t, tester)

	ready := availableStatus()
	ready.Phase = "ready"
	ready.Progress = 100
	NotifyUpdateStatus(ready)
	tester.Frame()
	if !tester.HasText("新版本 1.2.0 已下载并校验完成，重启后完成安装。") || !tester.HasText("立即重启安装") {
		t.Fatalf("ready copy missing, texts=%q", tester.Texts())
	}

	applies := 0
	SetHooks(Hooks{OnApplyUpdate: func() { applies++ }})
	defer SetHooks(Hooks{})

	if err := tester.Click("立即重启安装"); err != nil {
		t.Fatalf("click apply: %v", err)
	}
	tester.Frame()
	if !tester.HasText("安装更新") || !tester.HasText("shareme 将退出，由更新助手替换为 1.2.0 并重新启动。") || !tester.HasText("退出并安装") {
		t.Fatalf("apply dialog copy missing, texts=%q", tester.Texts())
	}

	if err := tester.Click("退出并安装"); err != nil {
		t.Fatalf("confirm apply: %v", err)
	}
	tester.Frame()
	if applies != 1 {
		t.Fatalf("apply hook = %d, want 1", applies)
	}
	if !applyBusy.Get() || !tester.HasText("处理中…") {
		t.Fatalf("apply must be busy, texts=%q", tester.Texts())
	}
	// busy 期间取消不关闭对话框。
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("click cancel while busy: %v", err)
	}
	tester.Frame()
	if !tester.HasText("处理中…") {
		t.Fatalf("busy cancel must keep dialog, texts=%q", tester.Texts())
	}

	// 对话框仍在时失败：必须关闭对话框并显示错误行。
	NotifyApplyUpdateResult(errors.New("启动更新助手失败: exit"))
	tester.Frame()
	if applyBusy.Get() {
		t.Fatalf("apply busy must clear after failure")
	}
	if tester.HasText("安装更新") {
		t.Fatalf("failure must close dialog, texts=%q", tester.Texts())
	}
	if !tester.HasText("启动更新助手失败: exit") {
		t.Fatalf("apply failure error missing, texts=%q", tester.Texts())
	}

	// Escape/背板在 busy 期间可关闭对话框（mygo ui.Dialog 引擎语义，3.4 G-6c
	// 已接受的等价简化）：关闭后安装失败仍须经错误行浮现。
	if err := tester.Click("立即重启安装"); err != nil {
		t.Fatalf("reopen apply dialog: %v", err)
	}
	tester.Frame()
	if err := tester.Click("退出并安装"); err != nil {
		t.Fatalf("reconfirm apply: %v", err)
	}
	tester.Frame()
	if applies != 2 {
		t.Fatalf("second apply hook = %d, want 2", applies)
	}
	applyConfirmOpen.Set(false)
	tester.Frame()
	if tester.HasText("安装更新") {
		t.Fatalf("dialog should be dismissed before failure, texts=%q", tester.Texts())
	}
	NotifyApplyUpdateResult(errors.New("安装程序被占用"))
	tester.Frame()
	if !tester.HasText("安装程序被占用") {
		t.Fatalf("failure after dismiss must surface error row, texts=%q", tester.Texts())
	}
}

func TestUpdateProgressClamped(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	loadDefaultSettings(t, tester)

	over := availableStatus()
	over.Phase = "downloading"
	over.Progress = 150
	NotifyUpdateStatus(over)
	tester.Frame()
	if !tester.HasText("正在下载 1.2.0：100%") {
		t.Fatalf("progress must clamp to 100%%, texts=%q", tester.Texts())
	}

	under := availableStatus()
	under.Phase = "downloading"
	under.Progress = -5
	NotifyUpdateStatus(under)
	tester.Frame()
	if !tester.HasText("正在下载 1.2.0：0%") {
		t.Fatalf("progress must clamp to 0%%, texts=%q", tester.Texts())
	}
}

func TestUpdateErrorFallbackAndCommandErrorClearing(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	loadDefaultSettings(t, tester)

	broken := availableStatus()
	broken.Phase = "error"
	broken.Error = "安装目录不可写：C:\\Program Files\\shareme"
	NotifyUpdateStatus(broken)
	tester.Frame()
	if !tester.HasText("安装目录不可写：C:\\Program Files\\shareme") {
		t.Fatalf("error detail missing, texts=%q", tester.Texts())
	}
	if !tester.HasText("打开发布页面") || !tester.HasText("检查更新") {
		t.Fatalf("error actions missing, texts=%q", tester.Texts())
	}

	blank := availableStatus()
	blank.Phase = "error"
	NotifyUpdateStatus(blank)
	tester.Frame()
	if !tester.HasText("更新操作失败，请稍后重试。") {
		t.Fatalf("error fallback copy missing, texts=%q", tester.Texts())
	}

	NotifyUpdateCommandError("检查更新失败：网络不可达")
	tester.Frame()
	if !tester.HasText("检查更新失败：网络不可达") {
		t.Fatalf("command error row missing, texts=%q", tester.Texts())
	}

	SetHooks(Hooks{OnCheckUpdate: func() {}})
	defer SetHooks(Hooks{})
	if err := tester.Click("检查更新"); err != nil {
		t.Fatalf("click check: %v", err)
	}
	tester.Frame()
	if tester.HasText("检查更新失败：网络不可达") {
		t.Fatalf("command error must clear on check start, texts=%q", tester.Texts())
	}
	if !tester.HasText("正在检查更新…") {
		t.Fatalf("optimistic checking copy missing, texts=%q", tester.Texts())
	}
}

func TestUpdateOpenReleaseHook(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	loadDefaultSettings(t, tester)
	NotifyUpdateStatus(availableStatus())
	tester.Frame()

	opened := 0
	SetHooks(Hooks{OnOpenReleasePage: func() { opened++ }})
	defer SetHooks(Hooks{})
	if err := tester.Click("打开发布页面"); err != nil {
		t.Fatalf("click open release: %v", err)
	}
	if opened != 1 {
		t.Fatalf("open release hook = %d, want 1", opened)
	}
}

// v3 设置卡片与表单：卡片铺满内容列（左右 24 内边对称）、1px 边框、输入框 36 高。
func TestSettingsCardsAndInputsV3Style(t *testing.T) {
	tester := setupSettingsView(t, chatSnapshot())
	loadDefaultSettings(t, tester)

	card, ok := tester.Find("常规设置卡片")
	if !ok {
		t.Fatalf("settings card missing, texts=%q", tester.Texts())
	}
	if card.X < 23 || card.X > 25 {
		t.Fatalf("settings card left = %v, want content padding 24", card.X)
	}
	if right := card.X + card.W; right < 875 || right > 877 {
		t.Fatalf("settings card right = %v, want 900-24", right)
	}
	near := func(got int, want uint8, tol int) bool {
		diff := got - int(want)
		if diff < 0 {
			diff = -diff
		}
		return diff <= tol
	}
	// 卡片左缘是 1px borderColor(229,230,232)，无边框时取到 245 页面底。
	r, g, b, _ := tester.Image().At(int(card.X), int(card.Y+card.H/2)).RGBA()
	if !near(int(r>>8), 229, 4) || !near(int(g>>8), 230, 4) || !near(int(b>>8), 232, 4) {
		t.Fatalf("settings card border = %d,%d,%d, want borderColor", r>>8, g>>8, b>>8)
	}

	var found bool
	for _, an := range tester.AccessAll() {
		if an.Role == ui.RoleTextField && an.Name == "设备名称" {
			found = true
			if an.Bounds.H < 35 || an.Bounds.H > 37 {
				t.Fatalf("settings input height = %v, want 36", an.Bounds.H)
			}
		}
	}
	if !found {
		t.Fatalf("settings name input not found in access tree")
	}
}

// v3 外观卡：浅色/深色切换即时生效并回报壳持久化。
func TestThemeCardSwitchesTheme(t *testing.T) {
	tester := setupSettingsView(t, settingsSystemSnapshot())
	loadDefaultSettings(t, tester)

	var toggled []bool
	SetHooks(Hooks{OnThemeToggled: func(dark bool) { toggled = append(toggled, dark) }})
	defer SetHooks(Hooks{})

	if !tester.HasText("外观") || !tester.HasText("选择浅色或深色主题，切换后立即生效并记住偏好。") {
		t.Fatalf("theme card copy missing, texts=%q", tester.Texts())
	}
	if err := tester.Click("深色主题"); err != nil {
		t.Fatalf("click dark theme: %v", err)
	}
	tester.Frame()
	if !themeDark.Get() || len(toggled) != 1 || !toggled[0] {
		t.Fatalf("theme state = (%v, %v), want dark", themeDark.Get(), toggled)
	}
	r, _, _, _ := tester.Image().At(700, 320).RGBA()
	if r>>8 > 100 {
		t.Fatalf("dark theme background r = %d, want dark", r>>8)
	}

	if err := tester.Click("浅色主题"); err != nil {
		t.Fatalf("click light theme: %v", err)
	}
	tester.Frame()
	if themeDark.Get() || len(toggled) != 2 || toggled[1] {
		t.Fatalf("theme state = (%v, %v), want light", themeDark.Get(), toggled)
	}
	r, _, _, _ = tester.Image().At(700, 320).RGBA()
	if r>>8 < 200 {
		t.Fatalf("light theme background r = %d, want light", r>>8)
	}
}

// v3 安装确认框：420/22/14 面板 + 34 高按钮。旧规格（16 内边、24 高按钮）
// 会让宽度与高度断言失败。
func TestApplyInstallDialogV3Spec(t *testing.T) {
	tester := setupSettingsView(t, chatSnapshot())
	loadDefaultSettings(t, tester)

	NotifyUpdateStatus(updater.Status{Phase: "ready", LatestVersion: "0.3.0", CurrentVersion: "1.0.0"})
	openApplyConfirm()
	tester.Frame()

	panel, ok := tester.Find("安装更新确认框")
	if !ok {
		t.Fatalf("install dialog missing, texts=%q", tester.Texts())
	}
	// 22 内边 + 12 间距 + 34 按钮的 v3 面板高约 145；旧规格（16 内边、
	// 24 按钮、较窄间距）约 130。
	if panel.W < 419 || panel.W > 421 || panel.H < 141 {
		t.Fatalf("install dialog bounds = %v x %v, want 420 wide and v3 height", panel.W, panel.H)
	}
	for _, label := range []string{"取消", "退出并安装"} {
		button, ok := tester.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("install dialog button %q missing", label)
		}
		if button.Bounds.H < 33 {
			t.Fatalf("install dialog button %q height = %v, want 34", label, button.Bounds.H)
		}
	}
}

// 对话框必须是单一 420 宽面板：面板左侧 10px 处应是遮罩暗色（引擎默认
// dim），若仍存在引擎外层 chrome（~458 宽白底）则取到接近纯白。
func TestDialogHasNoOuterChrome(t *testing.T) {
	tester := setupSettingsView(t, chatSnapshot())
	loadDefaultSettings(t, tester)
	NotifyUpdateStatus(updater.Status{Phase: "ready", LatestVersion: "0.3.0", CurrentVersion: "1.0.0"})
	openApplyConfirm()
	tester.Frame()

	panel, ok := tester.Find("安装更新确认框")
	if !ok {
		t.Fatalf("install dialog missing, texts=%q", tester.Texts())
	}
	r, _, _, _ := tester.Image().At(int(panel.X)-10, int(panel.Y+panel.H/2)).RGBA()
	if r>>8 > 200 {
		t.Fatalf("dialog outer chrome present: pixel at panel.X-10 r=%d, want backdrop dim", r>>8)
	}
}
