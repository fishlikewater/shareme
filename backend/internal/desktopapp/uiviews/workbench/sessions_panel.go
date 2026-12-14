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

var (
	// sessionMenuOpenID 是展开了「···」操作的会话 ID（同时最多一个）。
	sessionMenuOpenID   = ui.NewSignal("")
	sessionCommandError = ui.NewSignal("")
)

// resetSessionAssistState 复位会话行菜单、命令错误行与删除确认框（测试辅助）。
func resetSessionAssistState() {
	sessionMenuOpenID.Set("")
	sessionCommandError.Set("")
	deleteConversationConfirmOpen.Set(false)
	deleteConversationTargetID.Set("")
	deleteConversationBusy.Set(false)
}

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
						Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(secondaryColor), s.LetterSpacing(0.24))
					ui.Text(func() string {
						st.Version().Get()
						return fmt.Sprintf("共 %d 个会话", len(st.Snapshot().Conversations))
					}).Style(s.FontSize(11), s.TextColor(mutedColor))
				})
			ui.Text(func() string {
				st.Version().Get()
				return st.SyncError()
			}).Style(s.FontSize(11), s.TextColor(errorColor))
			ui.Text(func() string {
				return sessionCommandError.Get()
			}).Style(s.FontSize(11), s.TextColor(errorColor))
			ui.ScrollView().ScrollbarStyle(workbenchScrollbarStyle()).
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
								emptyCard(func() string { return "还没有会话，选择已配对设备新建一个。" })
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
	menuOpen := func() bool { return sessionMenuOpenID.Get() == item.ConversationID }
	ui.Column().
		Style(s.Width(s.Fill), s.Gap(2)).
		ContextMenu(func(*ui.Menu) {
			// 对齐 v3：右键行直接展开行内操作菜单（空菜单不弹原生层）。
			openSessionMenu(item.ConversationID)
		}).
		Children(func() {
			ui.Row().
				Style(s.Width(s.Fill), s.Gap(2), s.Align(s.Center)).
				Children(func() {
					ui.ButtonBase().
						Style(
							s.Grow(1),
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
							rowHoverAttr(),
						).
						OnClick(func() {
							sessionMenuOpenID.Set("")
							selectSessionByID(item.ConversationID)
						}).
						Children(func() {
							sessionAvatar(item)
							ui.Column().
								Style(s.Grow(1), s.Gap(2)).
								Children(func() {
									sessionTopLine(item)
									sessionBottomLine(item)
								})
						})
					sessionMenuToggle(item, menuOpen)
				})
			ui.Show(menuOpen, func() {
				ui.Row().
					Style(s.Width(s.Fill), s.Gap(6), s.PaddingX(8)).
					Children(func() {
						sessionMenuButton("重命名会话", secondaryColor, func() {
							sessionMenuOpenID.Set("")
							openRenameDialogForID(store.Default(), item.ConversationID)
						})
						sessionMenuButton("删除会话", errorColor, func() {
							sessionMenuOpenID.Set("")
							openDeleteConversationConfirm(store.Default(), item.ConversationID)
						})
					})
			})
		})
}

// openSessionMenu 展开指定会话的行内操作菜单（右键与「···」共用入口）。
func openSessionMenu(conversationID string) {
	sessionMenuOpenID.Set(conversationID)
}

// sessionMenuToggle 绘制行尾「···」按钮，a11y 名对齐 v3「{会话名} 操作」。
func sessionMenuToggle(item SessionItem, menuOpen func() bool) {
	ui.ButtonBase().
		Label(SessionLabel(item)+" 操作").
		Style(
			s.PaddingX(4), s.PaddingY(4), s.Radius(8),
			s.Background(func() s.Color {
				if menuOpen() {
					return navActiveBg
				}
				return s.RGBA(0, 0, 0, 0)
			}),
		).
		OnClick(func() {
			if menuOpen() {
				sessionMenuOpenID.Set("")
				return
			}
			sessionMenuOpenID.Set(item.ConversationID)
		}).
		Children(func() {
			ui.Text("···").Style(s.FontSize(12), s.TextColor(secondaryColor))
		})
}

// sessionMenuButton 绘制行内操作项（重命名会话/删除会话）。
func sessionMenuButton(label string, color s.Color, onClick func()) {
	ui.ButtonBase().
		Style(s.PaddingX(8), s.PaddingY(4), s.Radius(6), s.Background(navActiveBg)).
		OnClick(onClick).
		Children(func() {
			ui.Text(label).Style(s.FontSize(10), s.TextColor(color))
		})
}

func sessionAvatar(item SessionItem) {
	ui.Box().
		Style(
			s.Width(40), s.Height(40), s.Radius(radiusRow),
			s.Background(avatarSoftBg),
			s.Align(s.Center), s.Justify(s.Center),
		).
		Children(func() {
			ui.Text(buildShortName(SessionLabel(item))).
				Style(
					s.Width(40),
					s.MaxLines(1),
					s.TextAlign(s.Center),
					s.FontSize(13),
					s.FontWeight(s.Semibold),
					s.TextColor(tealStrong),
				)
			// 对齐 v3：可达状态点叠加头像右下，2px 侧栏底色描边。
			ui.Box().
				Style(
					s.Attach(s.AnchorBottomRight, s.AnchorBottomRight),
					s.Right(-2), s.Bottom(-2),
					s.Width(8), s.Height(8), s.Radius(4),
					s.BorderWidth(2), s.BorderColor(railBg),
					s.Background(serviceStatusColor(SessionStatusTone(item.Peer))),
				)
		})
}

func sessionTopLine(item SessionItem) {
	ui.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).
		Children(func() {
			ui.Text(SessionLabel(item)).
				Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(textColor), s.MaxLines(1))
			if item.Peer != nil && item.Peer.Pinned {
				ui.Text("置顶").Style(append(badgeAttrs(badgeOK), s.FontSize(10))...)
			}
			ui.Box().Style(s.Grow(1))
			ui.Text(sessionTimeText(item)).
				Style(s.FontSize(11), s.TextColor(mutedColor))
		})
}

func sessionBottomLine(item SessionItem) {
	ui.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).
		Children(func() {
			ui.Text(SessionPreview(item)).
				Style(s.FontSize(12), s.TextColor(mutedColor), s.MaxLines(1))
			ui.Box().Style(s.Grow(1))
			if item.UnreadCount > 0 {
				ui.Box().
					Style(
						s.MinWidth(18), s.Height(18), s.Radius(999), s.PaddingX(5),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(badgeBg),
					).
					Children(func() {
						ui.Text(formatCount(item.UnreadCount)).
							Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(onAccent))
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
