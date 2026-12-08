package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	multiLineText  = ui.NewSignal("中文输入测试：你好，mygo 🙂 第二行 second line")
	singleLineText = ui.NewSignal("")
	pickedPath     = ui.NewSignal("")
	droppedFiles   = ui.NewSignal("")
)

var listRows = func() []int {
	rows := make([]int, 100000)
	for i := range rows {
		rows[i] = i
	}
	return rows
}()

func workbenchView() {
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(10)).
		Children(func() {
			ui.Text("shareme-poc · mygo 原生 UI PoC").Style(s.FontSize(18), s.FontWeight(s.Bold))

			ui.Text("IME 测试：多行输入框（组字/候选框/撤销/粘贴）")
			ui.TextArea(multiLineText).Style(s.Width(s.Fill), s.Height(90))

			ui.Text("单行输入框")
			ui.TextInput(singleLineText).Style(s.Width(360))

			ui.Row().Style(s.Gap(12)).Children(func() {
				ui.Button("选择文件…").OnClick(func() {
					c := ui.Current()
					go pickFile(c)
				})
				ui.Text(func() string {
					if v := pickedPath.Get(); v != "" {
						return "已选择：" + v
					}
					return "未选择文件"
				})
			})

			ui.Text("拖放区：把文件从资源管理器拖到本窗口")
			ui.Text(func() string {
				if v := droppedFiles.Get(); v != "" {
					return "拖入：" + v
				}
				return "（尚未拖入文件）"
			})

			ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Text("10 万行虚拟列表：")
				if bmp, err := ui.DecodeBitmap(trayIconPNG()); err == nil {
					ui.Image(bmp).Style(s.Width(24), s.Height(24))
				}
			})

			ui.List(listRows, func(i int) int { return i }, func(i int, _ ui.ListRow) {
				ui.Row().Style(s.Gap(12)).Children(func() {
					ui.Textf("#%d", i).Style(s.Width(96))
					ui.Text(fmt.Sprintf("消息行 %d：mygo 原生列表内容占位", i))
					ui.Text("已送达").Style(s.Width(80))
				})
			}).Style(s.Grow(1), s.Width(s.Fill))
		})
}

func joinPaths(paths []string) string {
	if len(paths) > 3 {
		return strings.Join(paths[:3], " | ") + fmt.Sprintf(" 等 %d 项", len(paths))
	}
	return strings.Join(paths, " | ")
}
