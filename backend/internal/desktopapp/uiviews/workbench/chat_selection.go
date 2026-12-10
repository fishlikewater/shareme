package workbench

import (
	"sort"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/desktopapp/uiviews/store"
)

var (
	selectionMode     = ui.NewSignal(false)
	selectionRev      = ui.NewSignal(0)
	deleteConfirmOpen = ui.NewSignal(false)
)

// selectionIDs 是选择模式下的已选消息集合；Signal 要求可比较值，
// 集合存于包级变量并以版本号驱动刷新（同 searchHits 模式）。
var selectionIDs = map[string]bool{}

func selectionContains(messageID string) bool {
	selectionRev.Get()
	return selectionIDs[messageID]
}

func selectionCount() int {
	selectionRev.Get()
	return len(selectionIDs)
}

func notifySelectionChanged() {
	selectionRev.Set(selectionRev.Get() + 1)
}

func toggleSelection(messageID string) {
	if messageID == "" {
		return
	}
	if selectionIDs[messageID] {
		delete(selectionIDs, messageID)
	} else {
		selectionIDs[messageID] = true
	}
	notifySelectionChanged()
}

func selectedIDsSorted() []string {
	selectionRev.Get()
	ids := make([]string, 0, len(selectionIDs))
	for id := range selectionIDs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func clearSelection() {
	selectionIDs = map[string]bool{}
	notifySelectionChanged()
}

func enterSelectionMode() {
	clearSelection()
	deleteConfirmOpen.Set(false)
	selectionMode.Set(true)
}

// exitSelectionMode 退出批量管理并清空选择与确认框（对齐 v3 exitSelectionMode）。
func exitSelectionMode() {
	selectionMode.Set(false)
	clearSelection()
	deleteConfirmOpen.Set(false)
}

func toggleSelectionMode() {
	if selectionMode.Get() {
		exitSelectionMode()
		return
	}
	enterSelectionMode()
}

// selectAllChatMessages 全选当前聊天窗口中的全部消息（不含分隔线伪行）。
func selectAllChatMessages(st *store.Store) {
	window := st.ChatWindow()
	messages := BuildChatMessages(st.Snapshot(), window.ConversationID, window.OlderMessages)
	next := make(map[string]bool, len(messages))
	for _, message := range messages {
		next[message.MessageID] = true
	}
	selectionIDs = next
	notifySelectionChanged()
}

// chatSelectToggle 是行内勾选按钮（v3 MessageSelectToggle 等价物）。
func chatSelectToggle(message ChatMessage) {
	ui.ButtonBase().
		Label("选择消息 "+message.MessageID).
		OnClick(func() { toggleSelection(message.MessageID) }).
		Style(
			s.Width(22), s.Height(22), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
			s.Background(func() s.Color {
				if selectionContains(message.MessageID) {
					return navActiveBg
				}
				return s.RGBA(0, 0, 0, 0)
			}),
		).
		Children(func() {
			ui.Text(func() string {
				if selectionContains(message.MessageID) {
					return "✓"
				}
				return "○"
			}).Style(s.FontSize(11), s.TextColor(func() s.Color {
				if selectionContains(message.MessageID) {
					return tealColor
				}
				return mutedColor
			}))
		})
}

// selectionToolbar 是列表下方、输入区上方的批量操作行（对齐 v3 MessageSelectionToolbar）。
func selectionToolbar(st *store.Store) {
	ui.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).
		Children(func() {
			ui.Text(func() string {
				return "已选 " + strconv.Itoa(selectionCount()) + " 条"
			}).Style(s.FontSize(10), s.TextColor(mutedColor))
			ui.ButtonBase().
				AccessDisabled(func() bool { return selectionCount() >= chatMessageTotal(st) }).
				OnClick(func() {
					if selectionCount() >= chatMessageTotal(st) {
						return
					}
					selectAllChatMessages(st)
				}).
				Style(s.PaddingX(10), s.PaddingY(4), s.Radius(6), s.Background(navActiveBg)).
				Children(func() {
					ui.Text("全选").Style(s.FontSize(10), s.TextColor(secondaryColor))
				})
			ui.ButtonBase().
				AccessDisabled(func() bool { return selectionCount() == 0 }).
				OnClick(func() {
					if selectionCount() == 0 {
						return
					}
					deleteConfirmOpen.Set(true)
				}).
				Style(s.PaddingX(10), s.PaddingY(4), s.Radius(6), s.Background(s.RGB(220, 80, 60))).
				Children(func() {
					ui.Text(func() string {
						return "删除所选(" + strconv.Itoa(selectionCount()) + ")"
					}).Style(s.FontSize(10), s.TextColor(onAccent))
				})
			ui.ButtonBase().
				OnClick(exitSelectionMode).
				Style(s.PaddingX(10), s.PaddingY(4), s.Radius(6)).
				Children(func() {
					ui.Text("取消").Style(s.FontSize(10), s.TextColor(secondaryColor))
				})
		})
}

// deleteSelectedConfirm 是批量删除确认对话框（对齐 v3 ConfirmDialog 文案）。
func deleteSelectedConfirm() {
	ui.Dialog(deleteConfirmOpen, func(panel ui.Element) {
		ui.Column().
			Style(s.Gap(10), s.Width(380), s.Padding(16), s.Radius(12), s.Background(fileCardBg)).
			Children(func() {
				ui.Text("删除所选消息").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(textColor))
				ui.Text(func() string {
					return "将删除选中的 " + strconv.Itoa(selectionCount()) + " 条消息，删除后无法恢复。"
				}).Style(s.FontSize(11), s.TextColor(secondaryColor))
				ui.Row().
					Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).
					Children(func() {
						ui.ButtonBase().
							OnClick(func() { deleteConfirmOpen.Set(false) }).
							Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(navActiveBg)).
							Children(func() {
								ui.Text("取消").Style(s.FontSize(10), s.TextColor(secondaryColor))
							})
						ui.ButtonBase().
							OnClick(confirmDeleteSelected).
							Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(s.RGB(220, 80, 60))).
							Children(func() {
								ui.Text("确认删除").Style(s.FontSize(10), s.TextColor(onAccent))
							})
					})
			})
	})
}

// confirmDeleteSelected 提交批量删除：先把 ids 交给壳异步执行，再退出选择模式。
func confirmDeleteSelected() {
	conversationID := store.Default().ChatWindow().ConversationID
	ids := selectedIDsSorted()
	deleteConfirmOpen.Set(false)
	exitSelectionMode()
	if conversationID == "" || len(ids) == 0 || viewHooks.OnDeleteMessages == nil {
		return
	}
	viewHooks.OnDeleteMessages(conversationID, ids)
}
