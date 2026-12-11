package workbench

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

type WorkbenchView string

const (
	ViewSessions WorkbenchView = "sessions"
	ViewDevices  WorkbenchView = "devices"
	ViewAdd      WorkbenchView = "add"
	ViewSettings WorkbenchView = "settings"
)

type navItem struct {
	view  WorkbenchView
	label string
}

var navItems = []navItem{
	{ViewDevices, "设备"},
	{ViewSessions, "会话"},
	{ViewAdd, "添加"},
	{ViewSettings, "设置"},
}

const defaultView = ViewSessions

var activeView = ui.NewSignal(defaultView)

func SetActiveView(v WorkbenchView) { activeView.Set(v) }

func ActiveViewSignal() *ui.Signal[WorkbenchView] { return activeView }

const (
	StatusToneNeutral = iota
	StatusToneOK
	StatusToneWarn
	StatusToneError
)

// navRail 绘制 64px 导航栏：短名头像、设备名、四入口、折叠按钮与服务状态点。
// 折叠按钮按流向排在入口之后；状态点用绝对定位固定在左下（对齐 v3
// margin-top:auto），不参与列内流式布局，绕开 mygo v1.0.0-beta.6 在列内
// Grow 占位符之后不绘制兄弟节点的 GPU 限制（见计划 G-6）。
func navRail() {
	st := store.Default()
	ui.Column().
		Style(
			s.Width(64),
			s.Height(s.Fill),
			s.PaddingY(14),
			s.PaddingX(6),
			s.Gap(10),
			s.Align(s.Center),
			s.Background(railBg),
		).
		Children(func() {
			ui.Column().
				Style(s.Grow(1), s.Gap(10), s.Align(s.Center)).
				Children(func() {
					ui.Box().
						Style(
							s.Width(40), s.Height(40), s.Radius(12),
							s.Background(tealColor),
							s.Align(s.Center), s.Justify(s.Center),
						).
						Children(func() {
							ui.Text(func() string {
								st.Version().Get()
								return buildShortName(st.Snapshot().LocalDeviceName)
							}).Style(
								s.Width(40),
								s.MaxLines(1),
								s.TextAlign(s.Center),
								s.FontSize(13),
								s.FontWeight(s.Bold),
								s.TextColor(onAccent),
							)
						})
					ui.Text(func() string {
						st.Version().Get()
						return st.Snapshot().LocalDeviceName
					}).Style(
						s.Width(52),
						s.FontSize(10),
						s.TextColor(mutedColor),
						s.TextAlign(s.Center),
						s.MaxLines(1),
					)
					for _, item := range navItems {
						navButton(st, item)
					}
					collapseButton()
				})
			statusDot(st)
		})
}

func navButton(st *store.Store, item navItem) {
	ui.ButtonBase().
		Style(
			s.Width(52),
			s.PaddingY(8),
			s.PaddingX(4),
			s.Radius(10),
			s.Direction(s.Vertical),
			s.Align(s.Center),
			s.Gap(2),
			s.Background(func() s.Color {
				bg, _ := navButtonColors(activeView.Get() == item.view)
				return bg
			}),
		).
		OnClick(func() { SetActiveView(item.view) }).
		Children(func() {
			ui.Text(item.label).Style(
				s.FontSize(11),
				s.TextColor(func() s.Color {
					_, text := navButtonColors(activeView.Get() == item.view)
					return text
				}),
			)
			if item.view == ViewSessions {
				unreadBadge(st)
			}
		})
}

func unreadBadge(st *store.Store) {
	ui.Box().
		Style(
			s.Radius(7),
			s.PaddingX(4),
			s.Background(func() s.Color {
				if conversationUnreadTotal(st) == 0 {
					return s.RGBA(0, 0, 0, 0)
				}
				return badgeBg
			}),
		).
		Children(func() {
			ui.Text(func() string {
				total := conversationUnreadTotal(st)
				if total == 0 {
					return ""
				}
				return formatCount(total)
			}).Style(s.FontSize(8), s.FontWeight(s.Bold), s.TextColor(onAccent))
		})
}

func collapseButton() {
	ui.ButtonBase().
		Style(
			s.Width(52),
			s.Padding(8),
			s.Radius(10),
			s.Background(railBg),
		).
		OnClick(toggleSidebar).
		Children(func() {
			ui.Text(func() string {
				if collapsedNow() {
					return "»"
				}
				return "«"
			}).Style(s.FontSize(14), s.TextColor(mutedColor))
		})
}

func statusDot(st *store.Store) {
	ui.Text("•").
		Style(
			s.Attach(s.AnchorBottomLeft, s.AnchorBottomLeft),
			s.Bottom(12),
			s.Left(27),
			s.FontSize(10),
			s.TextColor(func() s.Color {
				st.Version().Get()
				return statusDotColor(st.Snapshot())
			}),
		)
}

// navButtonColors 入口按钮激活/未激活态的背景与文字色。
func navButtonColors(active bool) (bg, text s.Color) {
	if active {
		return navActiveBg, tealColor
	}
	return railBg, mutedColor
}

// statusDotColor 服务状态点颜色：Health.status → tone → 颜色。
func statusDotColor(sn appruntime.BootstrapSnapshot) s.Color {
	return serviceStatusColor(resolveServiceStatusTone(healthStatus(sn)))
}

// buildShortName 取设备名前两个字符作头像短名，语义对齐 v3 buildShortName。
func buildShortName(deviceName string) string {
	trimmed := []rune(strings.TrimSpace(deviceName))
	if len(trimmed) == 0 {
		return "?"
	}
	if len(trimmed) <= 2 {
		return string(trimmed)
	}
	return string(trimmed[:2])
}

func resolveServiceStatusText(status string) string {
	switch status {
	case "ok":
		return "本机服务已就绪"
	case "degraded":
		return "网络状态需要关注"
	case "error":
		return "传输服务异常"
	}
	return "正在同步局域网状态"
}

func resolveServiceStatusTone(status string) int {
	switch status {
	case "ok":
		return StatusToneOK
	case "degraded":
		return StatusToneWarn
	case "error":
		return StatusToneError
	}
	return StatusToneNeutral
}

func serviceStatusColor(tone int) s.Color {
	switch tone {
	case StatusToneOK:
		return statusOK
	case StatusToneWarn:
		return statusWarn
	case StatusToneError:
		return statusError
	}
	return statusMuted
}

func healthStatus(sn appruntime.BootstrapSnapshot) string {
	if status, ok := sn.Health["status"].(string); ok {
		return status
	}
	return ""
}

func conversationUnreadTotal(st *store.Store) int {
	st.Version().Get()
	total := 0
	for _, conversation := range st.Snapshot().Conversations {
		if conversation.UnreadCount > 0 {
			total += conversation.UnreadCount
		}
	}
	return total
}

// formatCount 与会话入口徽标一致：超过 99 显示 99+。
func formatCount(count int) string {
	if count > 99 {
		return "99+"
	}
	return strconv.Itoa(count)
}
