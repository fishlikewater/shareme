package floatball

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/desktopapp/uiviews/store"
)

const (
	ModeBall = iota
	ModeVBar
	ModeHBar
)

// Hooks 由 mygo 壳注入：双击开合工作台、右键菜单构建、外部文件拖放。
type Hooks struct {
	OnToggleWorkbench func()
	BuildMenu         func(*ui.Menu)
	OnFileDragOver    func(over bool)
	OnFileDrop        func(files []string)
}

var (
	viewHooks  = Hooks{}
	modeSignal = ui.NewSignal(ModeBall)
)

func SetHooks(h Hooks) { viewHooks = h }

func SetMode(mode int) { modeSignal.Set(mode) }

func ModeSignal() *ui.Signal[int] { return modeSignal }

var (
	ballBase    = s.RGB(15, 118, 110)
	barIdle     = s.RGB(154, 164, 184)
	barOnline   = s.RGB(55, 214, 122)
	barUnread   = s.RGB(229, 72, 77)
	barTransfer = s.RGB(245, 166, 35)
	dotIdle     = s.RGB(157, 184, 255)
	badgeUnread = s.RGB(229, 72, 77)
	badgeText   = s.RGB(255, 255, 255)
	labelSub    = s.RGBA(255, 255, 255, 0.85)
)

// View 绘制浮球/细条：形态由 modeSignal 决定，颜色由 store 快照推导的状态决定。
// 所有随状态变化的部分都绑定到信号/函数属性，视图主体读取只用于构建一次。
func View() {
	st := store.Default()
	current := func() Status {
		st.Version().Get()
		return ResolveStatus(st.Snapshot())
	}
	badgeVisible := func() bool {
		return modeSignal.Get() == ModeBall && current().UnreadCount > 0
	}
	dotVisible := func() bool {
		return modeSignal.Get() == ModeBall && current().UnreadCount == 0
	}
	size := func(visible bool, px float32) float32 {
		if visible {
			return px
		}
		return 0
	}
	ui.Box().
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Radius(func() float32 {
				if modeSignal.Get() == ModeBall {
					return 36
				}
				return 6
			}),
			s.Background(func() s.Color {
				status := current()
				if modeSignal.Get() == ModeBall {
					return ballBase
				}
				switch status.Mode {
				case ModeOnline:
					return barOnline
				case ModeUnread:
					return barUnread
				case ModeTransfer:
					return barTransfer
				}
				return barIdle
			}),
			s.BorderWidth(func() float32 {
				if modeSignal.Get() == ModeBall && current().Mode == ModeTransfer {
					return 3
				}
				return 0
			}),
			s.BorderColor(barTransfer),
		).
		DragWindow().
		OnWindowDoubleClick(func() {
			if viewHooks.OnToggleWorkbench != nil {
				viewHooks.OnToggleWorkbench()
			}
		}).
		ContextMenu(func(m *ui.Menu) {
			if viewHooks.BuildMenu != nil {
				viewHooks.BuildMenu(m)
			}
		}).
		OnFileDragOver(func(over bool) {
			if viewHooks.OnFileDragOver != nil {
				viewHooks.OnFileDragOver(over)
			}
		}).
		OnFileDrop(func(files []string) {
			if viewHooks.OnFileDrop != nil {
				viewHooks.OnFileDrop(files)
			}
		}).
		Children(func() {
			ui.Box().
				Style(
					s.Width(func() float32 { return size(badgeVisible(), 20) }),
					s.Height(func() float32 { return size(badgeVisible(), 20) }),
					s.Radius(10),
					s.Background(badgeUnread),
					// 20×20 徽标整框须落在 72×72 圆形窗口区域内（v3 位置
					// top 12/right 10）：右上角最远点距圆心约 35.4 < 36。
					s.Attach(s.AnchorTopRight, s.AnchorTopRight),
					s.Top(12),
					s.Right(10),
					s.Align(s.Center),
					s.Justify(s.Center),
				).
				Children(func() {
					ui.Text(func() string {
						if !badgeVisible() {
							return ""
						}
						return formatCount(current().UnreadCount)
					}).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(badgeText))
				})
			ui.Box().
				Style(
					s.Width(func() float32 { return size(dotVisible(), 10) }),
					s.Height(func() float32 { return size(dotVisible(), 10) }),
					s.Radius(5),
					s.Background(func() s.Color {
						if current().Mode == ModeOnline {
							return barOnline
						}
						if current().Mode == ModeTransfer {
							return barTransfer
						}
						return dotIdle
					}),
					// 圆点同样收进圆内：10×10 于 top 11/right 11，
					// 最远角距圆心约 35.4 < 36（SetWindowRgn 会裁掉圆外像素）。
					s.Attach(s.AnchorTopRight, s.AnchorTopRight),
					s.Top(11),
					s.Right(11),
				)
			// 圆形态中央标签（对齐 v3 label-count/label-sub）：传输百分比、
			// 在线设备数、未读数或空闲；吸附加条模式不显示。
			ui.Show(func() bool { return modeSignal.Get() == ModeBall }, func() {
				ui.Column().
					Style(
						s.Attach(s.AnchorCenter, s.AnchorCenter),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Gap(1),
					).
					Children(func() {
						ui.Text(func() string {
							status := current()
							switch status.Mode {
							case ModeTransfer:
								return fmt.Sprintf("%d%%", status.Percent)
							case ModeUnread:
								return formatCount(status.UnreadCount)
							case ModeOnline:
								return formatCount(status.OnlineCount)
							}
							return "0"
						}).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(badgeText))
						ui.Text(func() string {
							switch current().Mode {
							case ModeTransfer:
								return "传输"
							case ModeUnread:
								return "未读"
							case ModeOnline:
								return "在线"
							}
							return "空闲"
						}).Style(s.FontSize(9), s.FontWeight(s.Medium), s.TextColor(labelSub))
					})
			})
		})
}

func formatCount(count int) string {
	if count > 99 {
		return "99+"
	}
	return fmt.Sprintf("%d", count)
}
