package workbench

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
)

func TestIsImageFileName(t *testing.T) {
	cases := []struct {
		name string
		want bool
	}{
		{"pic.png", true},
		{"PIC.JPG", true},
		{"photo.jpeg", true},
		{"anim.gif", true},
		{"shot.webp", true},
		{"raw.bmp", true},
		{"pic.png.txt", false},
		{"readme.md", false},
		{"", false},
	}
	for _, c := range cases {
		if got := isImageFileName(c.name); got != c.want {
			t.Fatalf("isImageFileName(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}

func writeTestPNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 6, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 6; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 30, B: 30, A: 255})
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
}

func imageChatSnapshot(filePath string, fileName string, exists bool) appruntime.BootstrapSnapshot {
	return appruntime.BootstrapSnapshot{
		LocalDeviceName: "本机",
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "conv-a", PeerDeviceID: "peer-1", PeerDeviceName: "办公室副机", Name: "项目 A"},
		},
		Messages: []appruntime.MessageSnapshot{
			{
				MessageID: "img1", ConversationID: "conv-a", Direction: "incoming", Kind: "file",
				Body: fileName, Status: "sent", FilePath: filePath, FileExists: exists,
				CreatedAt: time.Now().Add(-time.Minute).Format(time.RFC3339),
			},
		},
	}
}

func TestImageViewerOpensAndCloses(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "图片红块.png")
	writeTestPNG(t, pngPath)

	st := resetWorkbench(t, imageChatSnapshot(pngPath, "图片红块.png", true))
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", false)
	tester := newWorkbenchTester(t)

	if !tester.HasText("查看原图") {
		t.Fatalf("image card must offer viewer, texts=%q", tester.Texts())
	}
	if err := tester.Click("查看原图"); err != nil {
		t.Fatalf("open viewer: %v", err)
	}
	tester.Frame()
	if !tester.HasText("关闭图片") || !tester.HasText("图片红块.png") {
		t.Fatalf("viewer content missing, texts=%q", tester.Texts())
	}
	if imageViewerSource == nil {
		t.Fatalf("viewer source not decoded")
	}
	if err := tester.Click("关闭图片"); err != nil {
		t.Fatalf("close viewer: %v", err)
	}
	tester.Frame()
	if tester.HasText("关闭图片") {
		t.Fatalf("viewer must close, texts=%q", tester.Texts())
	}
}

func TestImageViewerUnreadableShowsError(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "缺失图片.png")

	st := resetWorkbench(t, imageChatSnapshot(missing, "缺失图片.png", true))
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", false)
	tester := newWorkbenchTester(t)

	if err := tester.Click("查看原图"); err != nil {
		t.Fatalf("open viewer: %v", err)
	}
	tester.Frame()
	if !tester.HasText("图片加载失败") {
		t.Fatalf("unreadable image must show error, texts=%q", tester.Texts())
	}
	if tester.HasText("关闭图片") {
		t.Fatalf("viewer must not open on read failure")
	}
}

func TestImageViewerSkipsNonImageAndRemovedFiles(t *testing.T) {
	dir := t.TempDir()
	txt := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(txt, []byte("hi"), 0o600); err != nil {
		t.Fatalf("write txt: %v", err)
	}
	st := resetWorkbench(t, imageChatSnapshot(txt, "notes.txt", true))
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", false)
	tester := newWorkbenchTester(t)
	if tester.HasText("查看原图") {
		t.Fatalf("non-image must not offer viewer, texts=%q", tester.Texts())
	}

	pngPath := filepath.Join(dir, "已删.png")
	writeTestPNG(t, pngPath)
	st = resetWorkbench(t, imageChatSnapshot(pngPath, "已删.png", false))
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", false)
	tester = newWorkbenchTester(t)
	if tester.HasText("查看原图") {
		t.Fatalf("removed file must not offer viewer, texts=%q", tester.Texts())
	}
}

func TestImageViewerClosesOnConversationSwitch(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "图片红块.png")
	writeTestPNG(t, pngPath)

	st := resetWorkbench(t, imageChatSnapshot(pngPath, "图片红块.png", true))
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", false)
	tester := newWorkbenchTester(t)

	if err := tester.Click("查看原图"); err != nil {
		t.Fatalf("open viewer: %v", err)
	}
	tester.Frame()
	if !tester.HasText("关闭图片") {
		t.Fatalf("viewer must open, texts=%q", tester.Texts())
	}

	selectSessionByID("conv-b")
	tester.Frame()
	if imageViewerOpen.Get() || imageViewerSource != nil || tester.HasText("关闭图片") {
		t.Fatalf("viewer must close on switch, open=%v texts=%q", imageViewerOpen.Get(), tester.Texts())
	}
}

func newWorkbenchTester(t *testing.T) *ui.Tester {
	t.Helper()
	tester := ui.NewTester(View, 1360, 900)
	t.Cleanup(tester.Close)
	return tester
}

// v3 .ms-image-viewer 全屏 overlay-strong（浅色 78% 深遮罩）：打开后窗口
// 背景像素必须显著变暗，关闭后恢复。
func TestImageViewerDimsWindow(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "图片红块.png")
	writeTestPNG(t, pngPath)

	st := resetWorkbench(t, imageChatSnapshot(pngPath, "图片红块.png", true))
	SetSelectedConversationID("conv-a")
	openChatWindow(st, "conv-a", false)
	tester := newWorkbenchTester(t)

	beforeR, _, _, _ := tester.Image().At(4, 500).RGBA()
	openImageViewer(BuildChatMessages(st.Snapshot(), "conv-a", nil)[0])
	tester.Frame()
	// 遮罩带淡入过渡：推进时间到稳定态再取样。
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	afterR, _, _, _ := tester.Image().At(4, 500).RGBA()
	if afterR>>8 >= beforeR>>8-60 {
		t.Fatalf("viewer overlay not dimming: before r=%d after r=%d", beforeR>>8, afterR>>8)
	}

	closeImageViewer()
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	restoredR, _, _, _ := tester.Image().At(4, 500).RGBA()
	if restoredR>>8 < beforeR>>8-20 {
		t.Fatalf("overlay not restored after close: before r=%d restored r=%d", beforeR>>8, restoredR>>8)
	}
}
