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
	// fileOver 是外部文件悬停状态，驱动 v3 file-drop-target-active 白环。
	fileOver = ui.NewSignal(false)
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

// v3 浮球为 radial-gradient(circle at 30% 30%, #34b3a6, #0f766e)；mygo 无渐变
// Paint，用三层同心半透明白圆向 30%/30% 方向偏移叠出高光衰减。
var (
	sheenHalo = s.RGBA(255, 255, 255, 0.10)
	sheenCore = s.RGBA(255, 255, 255, 0.16)
	sheenGlow = s.RGBA(255, 255, 255, 0.20)
	hoverRing = s.RGBA(255, 255, 255, 0.28)
	dropRing  = s.RGBA(255, 255, 255, 0.70)
	ringLit   = s.RGBA(255, 255, 255, 0.92)
	ringDim   = s.RGBA(255, 255, 255, 0.16)
	dotRing   = s.RGBA(22, 57, 148, 0.55)
	badgeRing = s.RGBA(15, 118, 110, 0.55)
)

// ringTickPositions 是传输进度环 12 个刻度的左上角坐标：以 (36,36) 为圆心、
// 半径 28 每 30° 一点，4×4 圆点整体落在浮球圆内（最远角距圆心约 30.1 < 36）。
var ringTickPositions = [...]struct{ left, top float32 }{
	{34, 6}, {48, 9.75}, {58.25, 20}, {62, 34},
	{58.25, 48}, {48, 58.25}, {34, 62}, {20, 58.25},
	{9.75, 48}, {6, 34}, {9.75, 20}, {20, 9.75},
}

// ringLitCount 把百分比映射为已点亮刻度数（四舍五入，v3 锥形渐变 0-100%。
func ringLitCount(percent int) int {
	lit := (percent*12 + 50) / 100
	if lit < 0 {
		return 0
	}
	if lit > 12 {
		return 12
	}
	return lit
}

// View 绘制浮球/细条：形态由 modeSignal 决定，颜色由 store 快照推导的状态决定。
// 所有随状态变化的部分都绑定到信号/函数属性，视图主体读取只用于构建一次。
func View() {
	st := store.Default()
	current := func() Status {
		st.Version().Get()
		return ResolveStatus(st.Snapshot())
	}
	ballMode := func() bool { return modeSignal.Get() == ModeBall }
	badgeVisible := func() bool { return ballMode() && current().UnreadCount > 0 }
	dotVisible := func() bool { return ballMode() && current().UnreadCount == 0 }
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
				if ballMode() {
					return 36
				}
				return 6
			}),
			s.Background(func() s.Color {
				status := current()
				if ballMode() {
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
			// v3：球体 hover 显 inset 0 0 0 2px 白环；拖入文件时换成 3px 亮白环。
			s.Hover(s.Shadow(s.BoxShadow{Spread: 2, Inset: true, Color: hoverRing})),
			s.BorderWidth(func() float32 {
				if ballMode() && fileOver.Get() {
					return 3
				}
				return 0
			}),
			s.BorderColor(func() s.Color {
				if fileOver.Get() {
					return dropRing
				}
				return s.RGBA(0, 0, 0, 0)
			}),
			// v3 .pressed：pointer down 时整体 scale(.92)。
			s.Pressed(s.Scale(0.92)),
			s.Cursor(s.CursorPointer),
		).
		Group().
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
			fileOver.Set(over)
			if viewHooks.OnFileDragOver != nil {
				viewHooks.OnFileDragOver(over)
			}
		}).
		OnFileDrop(func(files []string) {
			fileOver.Set(false)
			if viewHooks.OnFileDrop != nil {
				viewHooks.OnFileDrop(files)
			}
		}).
		Children(func() {
			// 高光叠层仅圆形态显示；group hover 时整体提亮（近似 v3
			// hover brightness(1.08) 与 halo 呼吸的静态基线）。
			ui.Show(ballMode, func() {
				ui.Box().
					Style(
						s.Attach(s.AnchorCenter, s.AnchorCenter),
						s.Width(52), s.Height(52),
						s.Radius(999),
						s.Background(sheenHalo),
						s.Opacity(0.8),
						s.GroupHover(s.Opacity(1)),
					)
				ui.Box().
					Style(
						s.Attach(s.AnchorTopLeft, s.AnchorTopLeft),
						s.Left(9), s.Top(8),
						s.Width(27), s.Height(27),
						s.Radius(999),
						s.Background(sheenCore),
						s.Opacity(0.8),
						s.GroupHover(s.Opacity(1)),
					)
				ui.Box().
					Style(
						s.Attach(s.AnchorTopLeft, s.AnchorTopLeft),
						s.Left(14), s.Top(12),
						s.Width(13), s.Height(13),
						s.Radius(999),
						s.Background(sheenGlow),
					)
			})
			// 传输进度环：v3 为 conic-gradient 白弧；mygo 无角度渐变，用 12 个
			// 刻度圆点近似已传输比例（亮白=已传，16% 白=未传），仅圆形态传输中显示。
			ui.Box().
				Style(
					s.Attach(s.AnchorTopLeft, s.AnchorTopLeft),
					s.Width(72), s.Height(72),
					s.Opacity(func() float32 {
						if ballMode() && current().Mode == ModeTransfer {
							return 1
						}
						return 0
					}),
				).
				Label("传输进度").
				Children(func() {
					for i, pos := range ringTickPositions {
						index := i
						ui.Box().
							Style(
								s.Attach(s.AnchorTopLeft, s.AnchorTopLeft),
								s.Left(pos.left), s.Top(pos.top),
								s.Width(4), s.Height(4),
								s.Radius(2),
								s.Background(func() s.Color {
									if index < ringLitCount(current().Percent) {
										return ringLit
									}
									return ringDim
								}),
							)
					}
				})
			ui.Box().
				Style(
					s.MinWidth(func() float32 { return size(badgeVisible(), 10) }),
					s.Height(func() float32 { return size(badgeVisible(), 16) }),
					s.PaddingX(4),
					s.Radius(999),
					s.Background(badgeUnread),
					// v3 角标外圈 2px teal ring（box-shadow 0 0 0 2px）。
					s.Shadow(s.BoxShadow{Spread: 2, Color: badgeRing}),
					// v3 位置 top 12/right 10；圆角药丸外圈仍落在圆形窗口裁剪区内。
					s.Attach(s.AnchorTopRight, s.AnchorTopRight),
					s.Top(12),
					s.Right(10),
					s.Align(s.Center),
					s.Justify(s.Center),
				).
				Label("未读角标").
				Children(func() {
					ui.Text(func() string {
						if !badgeVisible() {
							return ""
						}
						return formatCount(current().UnreadCount)
					}).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(badgeText))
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
					// v3 状态点外圈 2px 深蓝 ring；为让整点含 ring 留在
					// 圆形窗口裁剪区内，位置从 v3 的 6/6 内收到 12/12。
					s.Shadow(s.BoxShadow{Spread: 2, Color: dotRing}),
					s.Attach(s.AnchorTopRight, s.AnchorTopRight),
					s.Top(12),
					s.Right(12),
				).
				Label("连接状态")
			// 圆形态中央标签（对齐 v3 label-count/label-sub）：传输百分比、
			// 在线设备数、未读数或空闲；吸附加条模式不显示。
			ui.Show(ballMode, func() {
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
