package workbench

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

var selectedConversationID = ui.NewSignal("")

func SetSelectedConversationID(id string) { selectedConversationID.Set(id) }

func SelectedConversationIDSignal() *ui.Signal[string] { return selectedConversationID }

// selectSessionByID 置选中信号并交给壳（壳负责异步标记已读）；
// 切换会话时清空上一个会话残留的发送/命令错误提示。
func selectSessionByID(id string) {
	if selectedConversationID.Get() != id {
		ResetChatSessionOnSwitch()
	}
	selectedConversationID.Set(id)
	composerError.Set("")
	chatCommandError.Set("")
	if viewHooks.OnSelectConversation != nil {
		viewHooks.OnSelectConversation(id)
	}
}

var avatarBg = s.RGB(15, 118, 110)

// sessionsPanel 绘制会话侧栏：表头计数、刷新错误提示、会话列表、
// 空态；列表用 ScrollView 作为唯一增长元素（G-6 渲染约束）。
func sessionsPanel() {
	st := store.Default()
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(8)).
		Children(func() {
			ui.Row().
				Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).
				Children(func() {
					ui.Text("会话").
						Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(textColor))
					ui.Text(func() string {
						st.Version().Get()
						return fmt.Sprintf("共 %d 个会话", len(st.Snapshot().Conversations))
					}).Style(s.FontSize(11), s.TextColor(mutedColor))
				})
			ui.Text(func() string {
				st.Version().Get()
				return st.SyncError()
			}).Style(s.FontSize(11), s.TextColor(s.RGB(180, 35, 24)))
			ui.ScrollView().
				Style(s.Grow(1), s.Width(s.Fill)).
				Children(func() {
					ui.Column().
						Style(s.Width(s.Fill), s.Gap(4)).
						Children(func() {
							ui.For(sessionItemsSource(st), func(item SessionItem) string {
								return item.ConversationID
							}, sessionRow)
							ui.Show(func() bool {
								return len(sessionItemsSource(st)()) == 0
							}, func() {
								ui.Text("还没有会话，选择已配对设备新建一个。").
									Style(s.FontSize(11), s.TextColor(mutedColor), s.Padding(8))
							})
						})
				})
		})
}

func sessionItemsSource(st *store.Store) func() []SessionItem {
	return func() []SessionItem {
		st.Version().Get()
		return BuildSessionItems(st.Snapshot())
	}
}

func sessionRow(item SessionItem) {
	ui.ButtonBase().
		Style(
			s.Width(s.Fill),
			s.PaddingX(8),
			s.PaddingY(6),
			s.Radius(10),
			s.Gap(8),
			s.Align(s.Center),
			s.Background(func() s.Color {
				if selectedConversationID.Get() == item.ConversationID {
					return navActiveBg
				}
				return s.RGBA(0, 0, 0, 0)
			}),
		).
		OnClick(func() { selectSessionByID(item.ConversationID) }).
		Children(func() {
			sessionAvatar(item)
			ui.Column().
				Style(s.Grow(1), s.Gap(2)).
				Children(func() {
					sessionTopLine(item)
					sessionBottomLine(item)
				})
		})
}

func sessionAvatar(item SessionItem) {
	ui.Box().
		Style(
			s.Width(36), s.Height(36), s.Radius(10),
			s.Background(avatarBg),
			s.Align(s.Center), s.Justify(s.Center),
		).
		Children(func() {
			ui.Text(buildShortName(SessionLabel(item))).
				Style(
					s.Width(36),
					s.MaxLines(1),
					s.TextAlign(s.Center),
					s.FontSize(12),
					s.FontWeight(s.Bold),
					s.TextColor(onAccent),
				)
		})
}

func sessionTopLine(item SessionItem) {
	ui.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).
		Children(func() {
			ui.Box().
				Style(
					s.Width(8), s.Height(8), s.Radius(4),
					s.Background(serviceStatusColor(SessionStatusTone(item.Peer))),
				)
			ui.Text(SessionLabel(item)).
				Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(textColor), s.MaxLines(1))
			if item.Peer != nil && item.Peer.Pinned {
				ui.Text("置顶").Style(s.FontSize(9), s.TextColor(tealColor))
			}
			ui.Box().Style(s.Grow(1))
			ui.Text(sessionTimeText(item)).
				Style(s.FontSize(9), s.TextColor(mutedColor))
		})
}

func sessionBottomLine(item SessionItem) {
	ui.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).
		Children(func() {
			ui.Text(SessionPreview(item)).
				Style(s.FontSize(10), s.TextColor(mutedColor), s.MaxLines(1))
			ui.Box().Style(s.Grow(1))
			if item.UnreadCount > 0 {
				ui.Box().
					Style(s.Radius(7), s.PaddingX(4), s.Background(badgeBg)).
					Children(func() {
						ui.Text(formatCount(item.UnreadCount)).
							Style(s.FontSize(8), s.FontWeight(s.Bold), s.TextColor(onAccent))
					})
			}
		})
}

func sessionTimeText(item SessionItem) string {
	value := item.LastMessageAt
	if value == "" {
		value = item.UpdatedAt
	}
	return FormatSessionTime(value, time.Now())
}

// selectedSessionLabel 返回当前选中会话的展示名（无选中返回空）。
func selectedSessionLabel(sn appruntime.BootstrapSnapshot) string {
	id := selectedConversationID.Get()
	if id == "" {
		return ""
	}
	for _, item := range BuildSessionItems(sn) {
		if item.ConversationID == id {
			return SessionLabel(item)
		}
	}
	return ""
}
