package workbench

import (
	"os"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// imageExtensions 对齐 v3 FileMessageCard 的图片扩展名集合。
var imageExtensions = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".gif":  true,
	".webp": true,
	".bmp":  true,
}

// isImageFileName 判断文件名是否图片（大小写不敏感，对齐 v3 isImageFile）。
func isImageFileName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	for ext := range imageExtensions {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// imageViewerAvailable 报告文件消息是否可预览原图：图片扩展名、落地路径
// 存在且快照标记文件未移除（对齐 v3 isImage && filePath && !fileRemoved）。
func imageViewerAvailable(message ChatMessage) bool {
	return message.Kind == "file" &&
		isImageFileName(chatImageName(message)) &&
		strings.TrimSpace(message.FilePath) != "" &&
		message.FileExists
}

func chatImageName(message ChatMessage) string {
	return strings.TrimSpace(message.Body)
}

var (
	imageViewerOpen = ui.NewSignal(false)
	imageViewerName = ui.NewSignal("")
)

// imageViewerSource 存当前查看的原图解码结果，打开前设置，关闭后清空。
var imageViewerSource ui.ImageSource

// openImageViewer 读取本地文件并解码；失败统一显示「图片加载失败」。
func openImageViewer(message ChatMessage) {
	data, err := os.ReadFile(message.FilePath)
	if err != nil {
		chatCommandError.Set("图片加载失败")
		return
	}
	source, err := ui.DecodeImage(data)
	if err != nil {
		chatCommandError.Set("图片加载失败")
		return
	}
	imageViewerSource = source
	imageViewerName.Set(chatImageName(message))
	chatCommandError.Set("")
	imageViewerOpen.Set(true)
}

// closeImageViewer 关闭查看器并释放解码结果。
func closeImageViewer() {
	imageViewerOpen.Set(false)
	imageViewerSource = nil
}

// imageViewerDialog 绘制图片查看器：原图按 640×480 内等比缩放。
func imageViewerDialog() {
	ui.Dialog(imageViewerOpen, func(panel ui.Element) {
		ui.Column().
			Style(s.Gap(8), s.Align(s.Center), s.Padding(16), s.Radius(12), s.Background(fileCardBg)).
			Children(func() {
				ui.Text(func() string {
					return imageViewerName.Get()
				}).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(textColor))
				if imageViewerSource != nil {
					width, height := ui.ImageSize(imageViewerSource)
					scale := float32(1)
					if width > 640 {
						scale = 640 / width
					}
					if height*scale > 480 {
						scale = 480 / height
					}
					if scale > 1 {
						scale = 1
					}
					if width > 0 && height > 0 {
						ui.Image(func() ui.ImageSource { return imageViewerSource }).
							Style(s.Width(width*scale), s.Height(height*scale))
					}
				}
				ui.ButtonBase().
					OnClick(closeImageViewer).
					Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(navActiveBg)).
					Children(func() {
						ui.Text("关闭图片").Style(s.FontSize(10), s.TextColor(secondaryColor))
					})
			})
	})
}
