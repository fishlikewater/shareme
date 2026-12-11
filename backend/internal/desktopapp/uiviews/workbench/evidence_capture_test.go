package workbench

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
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
	capture := func(name string, sn appruntime.BootstrapSnapshot, prepare func(st *store.Store)) {
		st := resetWorkbench(t, sn)
		if prepare != nil {
			prepare(st)
		}
		tester := ui.NewTester(View, 1280, 800)
		defer tester.Close()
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
	capture("shell_expanded.png", snapshotWithUnread(0), nil)
	capture("shell_unread.png", snapshotWithUnread(120), nil)
	capture("sessions_menu.png", snapshotWithUnread(3), func(*store.Store) {
		openSessionMenu("c1")
	})
	capture("devices_menu.png", deviceSnapshot(), func(*store.Store) {
		SetActiveView(ViewDevices)
		openDeviceMenu("peer-3")
	})
	openChat := func(st *store.Store) {
		SetSelectedConversationID("conv-a")
		openChatWindow(st, "conv-a", false)
	}
	capture("chat_header.png", chatSnapshot(), openChat)
	capture("chat_attach_menu.png", chatSnapshot(), func(st *store.Store) {
		openChat(st)
		attachMenuOpen.Set(true)
	})
	capture("chat_pending_file.png", chatSnapshot(), func(st *store.Store) {
		openChat(st)
		pendingLocalFile.Set(appruntime.LocalFileSnapshot{
			LocalFileID: "lf-1", DisplayName: "演示安装包.zip", Size: 64 << 20, AcceleratedEligible: true,
		})
	})
}
