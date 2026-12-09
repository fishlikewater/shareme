package workbench

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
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
	capture := func(name string, sn appruntime.BootstrapSnapshot) {
		resetWorkbench(t, sn)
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
	capture("shell_expanded.png", snapshotWithUnread(0))
	capture("shell_unread.png", snapshotWithUnread(120))
}
