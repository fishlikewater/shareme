package workbench

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
	"shareme/backend/internal/updater"
)

// TestCaptureEvidence 仅在 CWF_CAPTURE_EVIDENCE=1 时运行，把当前壳布局渲染为 PNG
// 供任务证据归档（CWF_CAPTURE_DIR 指定输出目录）。
func TestCaptureEvidence(t *testing.T) {
	if os.Getenv("CWF_CAPTURE_EVIDENCE") != "1" {
		t.Skip("evidence capture disabled")
	}
	dir := os.Getenv("CWF_CAPTURE_DIR")
	if dir == "" {
		t.Fatal("CWF_CAPTURE_DIR not set")
	}
	captureWith := func(name string, sn appruntime.BootstrapSnapshot, dark bool, prepare func(st *store.Store), after func(tester *ui.Tester)) {
		st := resetWorkbench(t, sn)
		if prepare != nil {
			prepare(st)
		}
		tester := ui.NewTesterWith(View, 1280, 800, ui.TesterOptions{Dark: dark})
		defer tester.Close()
		tester.Frame()
		if after != nil {
			after(tester)
		}
		// 推进时间让浮层淡入与悬停态走完，截图才反映稳定态。
		tester.Advance(400 * time.Millisecond)
		tester.Frame()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, tester.Image()); err != nil {
			t.Fatalf("encode %s: %v", name, err)
		}
	}
	capture := func(name string, sn appruntime.BootstrapSnapshot, prepare func(st *store.Store)) {
		captureWith(name, sn, false, prepare, nil)
	}
	click := func(label string) func(tester *ui.Tester) {
		return func(tester *ui.Tester) {
			if err := tester.Click(label); err != nil {
				t.Fatalf("open %q: %v", label, err)
			}
		}
	}
	capture("shell_expanded.png", snapshotWithUnread(0), nil)
	capture("shell_unread.png", snapshotWithUnread(120), nil)
	capture("shell_empty.png", appruntime.BootstrapSnapshot{}, nil)
	// 深色截图走应用主题偏好（v3 语义：偏好覆盖系统外观）。
	captureWith("shell_dark.png", snapshotWithUnread(3), false, func(*store.Store) {
		SetThemePreference(true)
	}, nil)
	captureWith("sessions_context_menu.png", snapshotWithUnread(3), false, nil, click("小鱼的工作站 操作"))
	captureWith("devices_context_menu.png", deviceSnapshot(), false, func(*store.Store) {
		SetActiveView(ViewDevices)
	}, click("老板 操作"))
	capture("devices_view.png", deviceSnapshot(), func(*store.Store) {
		SetActiveView(ViewDevices)
		activeDeviceID.Set("peer-1")
	})
	capture("add_view.png", deviceSnapshot(), func(*store.Store) {
		SetActiveView(ViewAdd)
	})
	capture("settings_view.png", chatSnapshot(), func(*store.Store) {
		SetActiveView(ViewSettings)
		NotifySettingsLoaded(defaultSettings(), nil)
		NotifyAppInfo("1.0.0")
		NotifyUpdateStatus(idleUpdateStatus())
	})
	captureWith("settings_theme_dark.png", chatSnapshot(), false, func(*store.Store) {
		SetActiveView(ViewSettings)
		NotifySettingsLoaded(defaultSettings(), nil)
		NotifyAppInfo("1.0.0")
		NotifyUpdateStatus(idleUpdateStatus())
	}, click("深色主题"))
	openChat := func(st *store.Store) {
		SetSelectedConversationID("conv-a")
		openChatWindow(st, "conv-a", false)
	}
	capture("chat_header.png", chatSnapshot(), openChat)
	captureWith("chat_attach_popover.png", chatSnapshot(), false, func(st *store.Store) {
		openChat(st)
	}, click("更多发送方式"))
	captureWith("chat_bubble_actions_hover.png", chatSnapshot(), false, func(st *store.Store) {
		openChat(st)
	}, func(tester *ui.Tester) {
		if err := tester.Hover("消息正文 m1"); err != nil {
			t.Fatalf("hover bubble: %v", err)
		}
	})
	capture("chat_pending_file.png", chatSnapshot(), func(st *store.Store) {
		openChat(st)
		pendingLocalFile.Set(appruntime.LocalFileSnapshot{
			LocalFileID: "lf-1", DisplayName: "演示安装包.zip", Size: 64 << 20, AcceleratedEligible: true,
		})
	})
	capture("dialog_rename_session.png", chatSnapshot(), func(st *store.Store) {
		openChat(st)
		openRenameDialogForID(st, "conv-a")
	})
	capture("dialog_delete_session.png", chatSnapshot(), func(st *store.Store) {
		openChat(st)
		openDeleteConversationConfirm(st, "conv-a")
	})
	capture("dialog_unpair_device.png", deviceSnapshot(), func(*store.Store) {
		SetActiveView(ViewDevices)
		openDeletePeerForDevice("peer-1")
	})
	capture("dialog_install_update.png", chatSnapshot(), func(*store.Store) {
		SetActiveView(ViewSettings)
		NotifyUpdateStatus(updater.Status{Phase: "ready", LatestVersion: "0.3.0", CurrentVersion: "1.0.0"})
		openApplyConfirm()
	})
	capture("workbench_toast.png", snapshotWithUnread(0), func(*store.Store) {
		chatCommandError.Set("发送文件失败")
	})
	pngDir := t.TempDir()
	pngPath := filepath.Join(pngDir, "图片红块.png")
	writeTestPNG(t, pngPath)
	capture("chat_image_viewer.png", imageChatSnapshot(pngPath, "图片红块.png", true), func(st *store.Store) {
		openChat(st)
		messages := BuildChatMessages(st.Snapshot(), "conv-a", nil)
		if len(messages) == 0 {
			t.Fatalf("viewer capture: no messages built")
		}
		openImageViewer(messages[0])
	})
}
