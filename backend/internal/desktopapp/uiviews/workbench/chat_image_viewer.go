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

// imageViewerDialog 对齐 v3 .ms-image-viewer：全屏强遮罩、48 内边居中原图
// （8 圆角 + strong 阴影），右上角 40×40 圆形关闭钮。
func imageViewerDialog() {
	ui.DialogBase(imageViewerOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(overlayStrongBg))
		panel.Style(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Padding(48),
			s.Align(s.Center), s.Justify(s.Center),
		)
		ui.Column().
			Style(s.Gap(10), s.Align(s.Center)).
			Children(func() {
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
							Style(s.Width(width*scale), s.Height(height*scale), s.Radius(radiusControl), shadowStrongAttr())
					}
				}
				ui.Text(func() string {
					return imageViewerName.Get()
				}).Style(s.FontSize(12), s.TextColor(overlayText))
			})
		ui.ButtonBase().
			Label("关闭图片").
			OnClick(closeImageViewer).
			Style(
				s.Attach(s.AnchorTopRight, s.AnchorTopRight),
				s.Top(18), s.Right(18),
				s.Width(40), s.Height(40),
				s.Radius(999),
				s.Background(overlayChipBg),
				s.Hover(s.Background(overlayChipHoverBg)),
				s.Align(s.Center), s.Justify(s.Center),
			).
			Children(func() {
				ui.Text("×").Style(s.FontSize(20), s.TextColor(overlayText))
			})
	})
}
