package workbench

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

var (
	composerDraft   = ui.NewSignal("")
	composerError   = ui.NewSignal("")
	composerSending = ui.NewSignal(false)
	// chatCommandError 是删除等聊天命令的错误行（成功/重试时清空）。
	chatCommandError = ui.NewSignal("")
	// attachMenuOpen 控制「+」发送方式菜单；fileSendBusy 覆盖普通文件
	// 选择、极速选择与拖放三条路径的互斥；pendingLocalFile 是极速入口
	// 选定后等待确认发送的本地文件（LocalFileID 为空表示无）。
	attachMenuOpen   = ui.NewSignal(false)
	fileSendBusy     = ui.NewSignal(false)
	pendingLocalFile = ui.NewSignal(appruntime.LocalFileSnapshot{})
	// chatTailMessageID 是「回到底部」新消息计数的基线：列表贴底时记录
	// 最后一条消息的 ID；离开底部后其后的消息才算新消息（加载更早历史
	// 不计入，对齐 v3 尾消息索引语义）。
	chatTailMessageID = ui.NewSignal("")
	// chatJumpRev 在每次点击搜索命中时自增，令高亮滚动 Watch 在重复点击
	// 同一命中时仍重新居中。
	chatJumpRev = ui.NewSignal(0)
)

// chatListEl 指向最近一次构建的消息列表，供回底按钮与高亮滚动使用。
var chatListEl *ui.ListElement[ChatMessage, string]

// copyTipDuration 对齐 v3 「已复制」提示 1.8s；过期判定发生在 Version tick
// （工作台 3s 同步刷新）驱动的重渲染，等价简化为 ≤3s 内消失。
const copyTipDuration = 1800 * time.Millisecond

func SetComposerDraft(text string) { composerDraft.Set(text) }

func ComposerDraftSignal() *ui.Signal[string] { return composerDraft }

func ComposerErrorSignal() *ui.Signal[string] { return composerError }

func ComposerSendingSignal() *ui.Signal[bool] { return composerSending }

func ChatCommandErrorSignal() *ui.Signal[string] { return chatCommandError }

// NotifyDeleteResult 更新删除结果行：仅发起会话仍为当前窗口时生效，
// 失败显示「删除消息失败」，成功清空（对齐 NotifySendResult 的会话门控）。
func NotifyDeleteResult(conversationID string, err error) {
	if selectedConversationID.Get() != conversationID {
		return
	}
	if err != nil {
		chatCommandError.Set("删除消息失败")
		return
	}
	chatCommandError.Set("")
}

// NotifyBulkDeleteResult 批量删除结果：仅当前会话显示失败行。
func NotifyBulkDeleteResult(conversationID string, err error) {
	if selectedConversationID.Get() != conversationID {
		return
	}
	if err != nil {
		chatCommandError.Set("批量删除消息失败")
		return
	}
	chatCommandError.Set("")
}

// NotifySendResult 处理发送结果：仅在发起会话仍处于选中态时清空草稿/
// 显示错误，避免串会话结果污染当前输入区；发送中状态无论何会话结果都解除。
func NotifySendResult(conversationID string, ok bool, errMsg string) {
	composerSending.Set(false)
	if selectedConversationID.Get() != conversationID {
		return
	}
	if ok {
		composerDraft.Set("")
		composerError.Set("")
		return
	}
	composerError.Set(errMsg)
}

// chatPanel 绘制聊天主区：头部、状态行、消息列表（FollowEnd）、加载更早、
// 输入框与发送按钮。数据来自 store（快照 + 聊天窗口）。
func chatPanel() {
	st := store.Default()
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bgColor)).
		Children(func() {
			chatHeader(st)
			ui.Show(searchOpen, chatSearchPanel)
			ui.Text(func() string {
				st.Version().Get()
				window := st.ChatWindow()
				return chatListStatus(window.HasMore, window.Loading, window.Error, len(BuildChatMessages(st.Snapshot(), window.ConversationID, window.OlderMessages)))
			}).Style(s.FontSize(10), s.TextColor(mutedColor))
			ui.Show(func() bool {
				st.Version().Get()
				window := st.ChatWindow()
				return window.HasMore && !window.Loading
			}, func() {
				ui.ButtonBase().
					Style(s.Width(s.Fill), s.PaddingY(6), s.Radius(8), s.Background(navActiveBg), s.Align(s.Center)).
					OnClick(func() {
						if viewHooks.OnLoadOlder != nil {
							viewHooks.OnLoadOlder()
						}
					}).
					Children(func() {
						ui.Text("加载更早消息").Style(s.FontSize(11), s.TextColor(secondaryColor))
					})
			})
			listEl := ui.List(chatItemsSource(st), func(message ChatMessage) string {
				if message.Highlighted {
					return message.MessageID + "#highlight"
				}
				return message.MessageID
			}, func(message ChatMessage, _ ui.ListRow) { chatRow(message) }).
				FollowEnd()
			listEl.Style(s.Grow(1), s.Width(s.Fill), s.PaddingX(20), s.PaddingY(16))
			listEl.ScrollbarStyle(workbenchScrollbarStyle())
			chatListEl = listEl
			ui.Show(func() bool {
				st.Version().Get()
				return st.ChatWindow().Anchored || !listEl.AtEnd()
			}, func() {
				jumpToBottomRow(st)
			})
			ui.Show(func() bool {
				st.Version().Get()
				window := st.ChatWindow()
				return !window.Loading && window.Error == "" && len(BuildChatMessages(st.Snapshot(), window.ConversationID, window.OlderMessages)) == 0
			}, func() {
				ui.Box().
					Style(s.PaddingX(20), s.PaddingY(8)).
					Children(func() {
						emptyCard(func() string { return "还没有消息，先发一条试试看。" })
					})
			})
			ui.Show(func() bool { return selectionMode.Get() }, func() {
				selectionToolbar(st)
			})
			ui.Text(func() string {
				return composerError.Get()
			}).Style(s.FontSize(11), s.TextColor(errorColor), s.PaddingX(20))
			chatComposer()
		})
	installChatNavWatches(st)
	deleteSelectedConfirm()
	imageViewerDialog()
}

// chatHeader 单行状态栏（用户反馈：原 v3 两行大头部占位过宽）：
// 28px 软底头像 + 名称/徽标/设备名同行内联，设备名与会话名重复时省略；
// 右侧搜索/批量图标动作不变。
func chatHeader(st *store.Store) {
	ui.Row().
		Label("聊天头部").
		Style(
			s.Width(s.Fill), s.Gap(8), s.Align(s.Center),
			s.PaddingX(16), s.PaddingY(5),
			s.Background(fileCardBg),
			s.BorderColor(borderColor),
			s.BorderWidth(s.Edges{Bottom: 1}),
		).
		Children(func() {
			ui.Box().
				Label("会话头像").
				Style(
					s.Width(28), s.Height(28), s.Radius(radiusControl),
					s.Background(avatarSoftBg),
					s.Align(s.Center), s.Justify(s.Center),
				).
				Children(func() {
					ui.Text(func() string {
						st.Version().Get()
						return buildShortName(selectedSessionLabel(st.Snapshot()))
					}).Style(
						s.Width(28), s.MaxLines(1), s.TextAlign(s.Center),
						s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(tealStrong),
					)
					ui.Box().
						Style(
							s.Attach(s.AnchorBottomRight, s.AnchorBottomRight),
							s.Right(-2), s.Bottom(-2),
							s.Width(8), s.Height(8), s.Radius(4),
							s.BorderWidth(2), s.BorderColor(fileCardBg),
							s.Background(func() s.Color {
								st.Version().Get()
								return selectedSessionStatusColor(st.Snapshot())
							}),
						)
				})
			ui.Text(func() string {
				st.Version().Get()
				return selectedSessionLabel(st.Snapshot())
			}).Style(
				s.FontSize(15), s.TextColor(textColor), s.MaxLines(1),
				s.MaxWidth(s.Percent(40)),
			)
			peerBadge(func() bool {
				st.Version().Get()
				trusted, _, ok := selectedPeerBadgeInfo(st.Snapshot())
				return ok && trusted
			}, "已信任", badgeOK)
			peerBadge(func() bool {
				st.Version().Get()
				trusted, _, ok := selectedPeerBadgeInfo(st.Snapshot())
				return ok && !trusted
			}, "未信任", badgeWarn)
			peerBadge(func() bool {
				st.Version().Get()
				_, reachable, ok := selectedPeerBadgeInfo(st.Snapshot())
				return ok && reachable
			}, "可连接", badgeNeutral)
			peerBadge(func() bool {
				st.Version().Get()
				_, reachable, ok := selectedPeerBadgeInfo(st.Snapshot())
				return ok && !reachable
			}, "连接受限", badgeWarn)
			ui.Show(func() bool {
				st.Version().Get()
				subtitle := selectedPeerSubtitle(st.Snapshot())
				return subtitle != "" && subtitle != selectedSessionLabel(st.Snapshot())
			}, func() {
				ui.Text(func() string {
					st.Version().Get()
					return selectedPeerSubtitle(st.Snapshot())
				}).Style(s.FontSize(12), s.TextColor(mutedColor), s.MaxLines(1))
			})
			ui.Box().Style(s.Grow(1))
			ui.Row().
				Style(s.Gap(10), s.Align(s.Center)).
				Children(func() {
					chatIconButton(func() string {
						if searchOpen.Get() {
							return "关闭搜索"
						}
						return "搜索"
					}, searchOpen, func() { SetSearchOpen(!searchOpen.Get()) }, drawSearchIcon)
					ui.Show(func() bool {
						st.Version().Get()
						window := st.ChatWindow()
						return window.ConversationID != "" &&
							len(BuildChatMessages(st.Snapshot(), window.ConversationID, window.OlderMessages)) > 0
					}, func() {
						chatIconButton(func() string {
							if selectionMode.Get() {
								return "退出批量管理"
							}
							return "批量管理"
						}, selectionMode, toggleSelectionMode, drawBatchIcon)
					})
				})
		})
}

// selectedPeerSubtitle 头部副文案：对端设备名（无会话时留空）。
func selectedPeerSubtitle(sn appruntime.BootstrapSnapshot) string {
	id := selectedConversationID.Get()
	for _, conv := range sn.Conversations {
		if conv.ConversationID == id {
			return conv.PeerDeviceName
		}
	}
	return ""
}

// unreadDividerKind 是列表中的未读分隔线伪行；不参与消息模型。
const unreadDividerKind = "divider"

// chatItemsSource 组装聊天列表：快照消息 + 未读边界命中时插入分隔线伪行，
// 伪行参与列表 identity，边界清除后随之消失。
func chatItemsSource(st *store.Store) func() []ChatMessage {
	return func() []ChatMessage {
		st.Version().Get()
		window := st.ChatWindow()
		messages := BuildChatMessages(st.Snapshot(), window.ConversationID, window.OlderMessages)
		if window.HighlightMessageID != "" {
			if idx := findChatMessageIndex(messages, window.HighlightMessageID); idx >= 0 {
				messages[idx].Highlighted = true
			}
		}
		boundary := st.UnreadBoundary()
		if boundary.ConversationID != window.ConversationID {
			return messages
		}
		idx := findUnreadDividerIndex(messages, boundary.LastReadAt)
		if idx < 0 {
			return messages
		}
		out := make([]ChatMessage, 0, len(messages)+1)
		out = append(out, messages[:idx]...)
		out = append(out, ChatMessage{
			MessageID: "unread-divider:" + messages[idx].MessageID,
			Kind:      unreadDividerKind,
		})
		out = append(out, messages[idx:]...)
		return out
	}
}

// chatMessageTotal 返回当前窗口的渲染消息数（不含分隔线伪行）。
func chatMessageTotal(st *store.Store) int {
	window := st.ChatWindow()
	return len(BuildChatMessages(st.Snapshot(), window.ConversationID, window.OlderMessages))
}

// chatNewMessageCount 计算离开底部后的新消息数：以贴底时最后一条消息
// 的 ID 为基线，只统计其后到达的消息。
func chatNewMessageCount(st *store.Store) int {
	tailID := chatTailMessageID.Get()
	if tailID == "" {
		return 0
	}
	window := st.ChatWindow()
	messages := BuildChatMessages(st.Snapshot(), window.ConversationID, window.OlderMessages)
	idx := findChatMessageIndex(messages, tailID)
	if idx < 0 {
		return 0
	}
	return newMessageCount(len(messages), idx)
}

// jumpToBottomRow 绘制「回到底部」按钮行（列表贴底且未锚定时隐藏）。
func jumpToBottomRow(st *store.Store) {
	ui.Row().
		Style(s.Width(s.Fill), s.Justify(s.Center)).
		Children(func() {
			ui.ButtonBase().
				OnClick(func() { jumpChatToBottom(st) }).
				Style(s.PaddingX(12), s.PaddingY(5), s.Radius(999), s.Background(navActiveBg)).
				Children(func() {
					ui.Text(func() string {
						st.Version().Get()
						if st.ChatWindow().Anchored {
							return "回到底部"
						}
						count := chatNewMessageCount(st)
						if count > 0 {
							return "回到底部，" + strconv.Itoa(count) + " 条新消息"
						}
						return "回到底部"
					}).Style(s.FontSize(10), s.TextColor(secondaryColor))
				})
		})
}

// chatReturnPending 标记「锚定态点了回到底部」：壳重载最新页完成后，
// 列表需要主动滚到尾部（重载替换窗口但列表不会自动跟随）。
var chatReturnPending bool

// jumpChatToBottom 锚定时回最新页（壳重载），否则把列表滚到尾部恢复跟随。
func jumpChatToBottom(st *store.Store) {
	if st.ChatWindow().Anchored {
		if viewHooks.OnJumpLatest == nil {
			chatReturnPending = false
			if chatListEl != nil {
				chatListEl.ScrollToEnd()
			}
			return
		}
		chatReturnPending = true
		startChatReturnLoop(st)
		viewHooks.OnJumpLatest()
		return
	}
	if chatListEl != nil {
		chatListEl.ScrollToEnd()
	}
}

// chatReturnSuperseded 报告回底等待是否已被后发的搜索跳转取代
// （跳转已落定：锚定+高亮且不在加载中）。
func chatReturnSuperseded(window store.ChatWindow) bool {
	return window.Anchored && !window.Loading && window.HighlightMessageID != ""
}

// startChatReturnLoop 在点击回底后的逐帧检查：重载完成前保持等待，
// 完成后再把列表滚到尾部并重试到真的到达底部（重载当帧行数可能未重建）。
// chatReturnLoopActive 报告回底帧循环是否仍在运行（测试可观测）。
var chatReturnLoopActive bool

func startChatReturnLoop(st *store.Store) {
	tries := 0
	chatReturnLoopActive = true
	ui.OnFrame(func(ui.Frame) bool {
		if !chatReturnPending {
			chatReturnLoopActive = false
			return false
		}
		window := st.ChatWindow()
		if chatReturnSuperseded(window) {
			// 搜索跳转取代了回底意图，停止等待。
			chatReturnPending = false
			chatReturnLoopActive = false
			return false
		}
		if window.Loading || window.Anchored || window.HighlightMessageID != "" {
			return true
		}
		if chatListEl != nil && !chatListEl.AtEnd() && tries < 8 {
			chatListEl.ScrollToEnd()
			tries++
			return true
		}
		chatReturnPending = false
		chatReturnLoopActive = false
		return false
	})
}

// installChatNavWatches 在面板构建时注册回底计数基线与高亮居中滚动。
// 与本次构建的列表元素同生命周期，元素换代后自动跟随新元素。
func installChatNavWatches(st *store.Store) {
	ui.Watch(func() string {
		st.Version().Get()
		if chatListEl == nil || !chatListEl.AtEnd() {
			return "away"
		}
		window := st.ChatWindow()
		messages := BuildChatMessages(st.Snapshot(), window.ConversationID, window.OlderMessages)
		if len(messages) == 0 {
			return "empty"
		}
		return messages[len(messages)-1].MessageID
	}, func(v, _ string) {
		if v == "away" {
			return
		}
		if v == "empty" {
			chatTailMessageID.Set("")
			return
		}
		chatTailMessageID.Set(v)
	})
	ui.Watch(func() string {
		st.Version().Get()
		window := st.ChatWindow()
		if window.HighlightMessageID == "" {
			return ""
		}
		return window.HighlightMessageID + "#" + strconv.Itoa(chatMessageTotal(st)) + "#" + strconv.Itoa(chatJumpRev.Get())
	}, func(v, _ string) {
		if v == "" || chatListEl == nil {
			return
		}
		window := st.ChatWindow()
		if window.HighlightMessageID == "" {
			return
		}
		messages := BuildChatMessages(st.Snapshot(), window.ConversationID, window.OlderMessages)
		idx := findChatMessageIndex(messages, window.HighlightMessageID)
		if idx < 0 {
			return
		}
		dividerIdx := -1
		boundary := st.UnreadBoundary()
		if boundary.ConversationID == window.ConversationID {
			dividerIdx = findUnreadDividerIndex(messages, boundary.LastReadAt)
		}
		chatListEl.ScrollTo(chatListRowIndex(idx, dividerIdx), s.Center)
	})
}

// resetChatAssistState 复位搜索与回底辅助状态（测试隔离用）。
func resetChatAssistState() {
	searchOpen.Set(false)
	resetChatSearch()
	chatTailMessageID.Set("")
	chatJumpRev.Set(0)
	chatReturnPending = false
	exitSelectionMode()
	renameOpen.Set(false)
	renameTargetID.Set("")
	renameBusy.Set(false)
	renameError.Set("")
	renameDraft.Set("")
	attachMenuOpen.Set(false)
	fileSendBusy.Set(false)
	pendingLocalFile.Set(appruntime.LocalFileSnapshot{})
	closeImageViewer()
}

// selectedSessionStatusColor 返回选中会话对端的头部状态点颜色（与会话行同源）。
func selectedSessionStatusColor(sn appruntime.BootstrapSnapshot) s.Color {
	id := selectedConversationID.Get()
	for _, item := range BuildSessionItems(sn) {
		if item.ConversationID == id {
			return serviceStatusColor(SessionStatusTone(item.Peer))
		}
	}
	return serviceStatusColor(SessionStatusTone(nil))
}

// NotifyPickLocalFileResult 应用极速入口的文件选择结果：成功在发起会话
// 仍选中时展示待发送条，失败写错误行；取消由壳单独通知；忙碌态总解除。
func NotifyPickLocalFileResult(conversationID string, file appruntime.LocalFileSnapshot, err error) {
	fileSendBusy.Set(false)
	if selectedConversationID.Get() != conversationID {
		return
	}
	if err != nil {
		chatCommandError.Set("选择文件失败")
		return
	}
	chatCommandError.Set("")
	pendingLocalFile.Set(file)
}

// NotifyPickFileCancelled 解除文件选择忙碌态：用户取消系统对话框，不写错误。
func NotifyPickFileCancelled() {
	fileSendBusy.Set(false)
}

// NotifyFileSendResult 应用文件发送结果：成功清空待发送条与错误行，失败
// 在当前会话写「发送文件失败」；切换会话后的结果不污染新会话。
func NotifyFileSendResult(conversationID string, ok bool) {
	fileSendBusy.Set(false)
	if selectedConversationID.Get() != conversationID {
		return
	}
	if ok {
		chatCommandError.Set("")
		pendingLocalFile.Set(appruntime.LocalFileSnapshot{})
		return
	}
	chatCommandError.Set("发送文件失败")
}

func chatComposer() {
	ui.Column().
		Style(
			s.Width(s.Fill), s.Gap(8),
			s.PaddingX(16), s.PaddingY(10),
			s.Background(fileCardBg),
			s.BorderColor(borderColor),
			s.BorderWidth(s.Edges{Top: 1}),
		).
		Children(func() {
			ui.Show(func() bool { return pendingLocalFile.Get().LocalFileID != "" }, pendingFileCard)
			ui.Row().
				Style(s.Width(s.Fill), s.Align(s.End), s.Gap(8)).
				OnFileDrop(handleComposerFileDrop).
				Children(func() {
					attachToggle()
					ui.TextInput(composerDraft).
						Placeholder("输入消息，Enter 发送").
						OnSubmit(submitChat).
						ReadOnly(composerSending).
						Style(
							s.Grow(1), s.Height(inputHeight), s.Radius(radiusRow),
							s.FontSize(14),
							s.BorderWidth(1), s.BorderColor(borderStrong),
							s.Background(bgColor),
							s.Hover(s.BorderColor(tealColor)),
							focusRingAttr(),
						)
					ui.ButtonBase().
						AccessDisabled(composerSending).
						Style(append(controlButtonAttrs(tonePrimary), s.MinHeight(inputHeight), s.PaddingX(18))...).
						OnClick(submitChat).
						Children(func() {
							ui.Text(func() string {
								if composerSending.Get() {
									return "发送中…"
								}
								return "发送"
							}).Style(buttonLabelAttrs(tonePrimary)...)
						})
				})
		})
}

// attachToggle 绘制「+」发送方式入口，a11y 名对齐 v3 更多发送方式；
// 36×36 圆形、strong 边框、悬停底色，点击弹出「+」上方的浮层菜单
// （v3 .ms-chat-composer__attach + .ms-attach-menu）。
func attachToggle() {
	ui.ButtonBase().
		Label("更多发送方式").
		Disabled(fileSendBusy).
		Style(
			s.Width(inputHeight), s.Height(inputHeight), s.Radius(999),
			s.BorderWidth(1), s.BorderColor(borderStrong),
			s.Background(func() s.Color {
				if attachMenuOpen.Get() {
					return navActiveBg
				}
				return s.RGBA(0, 0, 0, 0)
			}),
			rowHoverAttr(),
			s.Align(s.Center), s.Justify(s.Center),
		).
		PopoverMenuButton(buildAttachMenu, ui.PopoverMenuButtonOptions{
			Placement: ui.Placement{Side: ui.SideTop, Offset: 4},
			Open:      attachMenuOpen,
			Panel:     s.Of(menuPanelAttrs()...),
			Item:      s.Of(menuItemAttrs()...),
		}).
		Children(func() {
			ui.Text("+").Style(s.FontSize(16), s.TextColor(secondaryColor))
		})
}

// buildAttachMenu 填充附件浮层菜单：选择文件（普通）与极速发送大文件，
// 发送忙碌期两项禁用（对齐 v3 attachBusy）。
func buildAttachMenu(m *ui.Menu) {
	m.Style(menuPanelAttrs()...)
	m.ItemStyle(menuItemAttrs()...)
	busy := fileSendBusy.Peek()
	m.Item("选择文件").Disabled(busy).OnClick(pickFileToSend)
	m.Item("极速发送大文件").Disabled(busy).OnClick(pickAcceleratedFile)
}

// pendingFileCard 对齐 v3 待发送附件条：文件名、大小、极速条件与发送/取消。
func pendingFileCard() {
	file := pendingLocalFile.Get()
	eligibility, eligibilityColor := "不满足极速条件", warnText
	if file.AcceleratedEligible {
		eligibility, eligibilityColor = "满足极速条件", statusOK
	}
	sendLabel := "发送已选文件"
	if file.AcceleratedEligible {
		sendLabel = "发送已选大文件"
	}
	if fileSendBusy.Get() {
		sendLabel = "发送中..."
	}
	ui.Row().
		Style(
			s.Width(s.Fill), s.Gap(10), s.Align(s.Center),
			s.PaddingX(14), s.PaddingY(10), s.Radius(radiusRow),
			s.Background(fileCardBg),
			s.BorderWidth(1), s.BorderColor(borderColor),
			shadowSoftAttr(),
		).
		Children(func() {
			ui.Column().
				Style(s.Grow(1), s.Gap(2)).
				Children(func() {
					ui.Text("已选本地文件").Style(s.FontSize(11), s.TextColor(mutedColor))
					ui.Text(file.DisplayName).
						Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(textColor))
					ui.Row().
						Style(s.Gap(8), s.Align(s.Center)).
						Children(func() {
							ui.Text(eligibility).Style(s.FontSize(11), s.TextColor(eligibilityColor))
							ui.Text(formatFileSize(file.Size)).Style(s.FontSize(11), s.TextColor(mutedColor))
						})
				})
			ui.Row().
				Style(s.Gap(6), s.Align(s.Center)).
				Children(func() {
					ui.ButtonBase().
						AccessDisabled(fileSendBusy).
						Style(controlButtonAttrs(tonePrimary)...).
						OnClick(sendPendingFile).
						Children(func() {
							ui.Text(sendLabel).Style(buttonLabelAttrs(tonePrimary)...)
						})
					ui.ButtonBase().
						Label("取消已选文件").
						AccessDisabled(fileSendBusy).
						Style(controlButtonAttrs(toneSecondary)...).
						OnClick(clearPendingFile).
						Children(func() {
							ui.Text("取消").Style(buttonLabelAttrs(toneSecondary)...)
						})
				})
		})
}

// pickFileToSend 走普通文件入口：壳内打开系统文件框并直接发送。
func pickFileToSend() {
	attachMenuOpen.Set(false)
	conversationID := selectedConversationID.Get()
	if fileSendBusy.Get() || conversationID == "" || viewHooks.OnSendFile == nil {
		return
	}
	fileSendBusy.Set(true)
	chatCommandError.Set("")
	viewHooks.OnSendFile(conversationID)
}

// pickAcceleratedFile 走极速入口：壳内选择本地文件后回填待发送条。
func pickAcceleratedFile() {
	attachMenuOpen.Set(false)
	conversationID := selectedConversationID.Get()
	if fileSendBusy.Get() || conversationID == "" || viewHooks.OnPickLocalFile == nil {
		return
	}
	fileSendBusy.Set(true)
	chatCommandError.Set("")
	viewHooks.OnPickLocalFile(conversationID)
}

// sendPendingFile 确认发送极速入口选定的本地文件。
func sendPendingFile() {
	file := pendingLocalFile.Get()
	conversationID := selectedConversationID.Get()
	if fileSendBusy.Get() || file.LocalFileID == "" || conversationID == "" || viewHooks.OnSendAcceleratedFile == nil {
		return
	}
	fileSendBusy.Set(true)
	chatCommandError.Set("")
	viewHooks.OnSendAcceleratedFile(conversationID, file.LocalFileID)
}

func clearPendingFile() {
	if fileSendBusy.Get() {
		return
	}
	pendingLocalFile.Set(appruntime.LocalFileSnapshot{})
}

// selectedPeerBadgeInfo 取当前会话对端的信任/可达状态；对端缺失时 ok=false。
func selectedPeerBadgeInfo(sn appruntime.BootstrapSnapshot) (trusted, reachable, ok bool) {
	id := selectedConversationID.Get()
	for _, conv := range sn.Conversations {
		if conv.ConversationID != id {
			continue
		}
		for _, peer := range sn.Peers {
			if peer.DeviceID == conv.PeerDeviceID {
				return peer.Trusted, peer.Reachable, true
			}
		}
		return false, false, false
	}
	return false, false, false
}

// peerBadge 绘制头部对端状态徽标（已信任/未信任、可连接/连接受限），
// 显隐由独立条件驱动，避免同一 Show 内换文案导致状态变化不刷新。
func peerBadge(visible func() bool, text string, tone badgeTone) {
	ui.Show(visible, func() {
		ui.Box().
			Style(badgeAttrs(tone)...).
			Children(func() {
				ui.Text(text).Style(s.FontSize(11), s.TextColor(badgeLabelColor(tone)))
			})
	})
}

// chatIconButton 绘制头部紧凑图标按钮：30×30、圆角、1px 边框、激活底色，
// 悬停时淡底色反馈。
func chatIconButton(label func() string, active *ui.Signal[bool], action func(), draw func()) {
	ui.ButtonBase().
		Label(label).
		Style(
			s.Width(30), s.Height(30), s.Radius(8),
			s.BorderWidth(1), s.BorderColor(borderColor),
			s.Background(func() s.Color {
				if active.Get() {
					return navActiveBg
				}
				return s.RGBA(0, 0, 0, 0)
			}),
			s.Hover(s.Background(hoverBg)),
			s.Align(s.Center), s.Justify(s.Center),
		).
		OnClick(action).
		Children(draw)
}

// drawSearchIcon 自绘放大镜：9px 圆环 + 45° 短柄（对齐 v3 svg 图标语义）。
func drawSearchIcon() {
	ui.Box().
		Style(s.Width(16), s.Height(16)).
		Children(func() {
			ui.Box().
				Style(
					s.Attach(s.AnchorTopLeft, s.AnchorTopLeft),
					s.Left(1), s.Top(1),
					s.Width(9), s.Height(9), s.Radius(5),
					s.BorderWidth(1.5), s.BorderColor(secondaryColor),
				)
			ui.Box().
				Style(
					s.Attach(s.AnchorBottomRight, s.AnchorBottomRight),
					s.Right(2), s.Bottom(1),
					s.Width(2), s.Height(5), s.Radius(1),
					s.Background(secondaryColor),
					s.Rotate(-45),
				)
		})
}

// drawBatchIcon 自绘批量清单：两行圆点 + 短横线（对齐 v3 svg 图标语义）。
func drawBatchIcon() {
	mkRow := func() {
		ui.Row().
			Style(s.Gap(3), s.Align(s.Center)).
			Children(func() {
				ui.Box().Style(s.Width(3), s.Height(3), s.Radius(1), s.Background(secondaryColor))
				ui.Box().Style(s.Width(8), s.Height(2), s.Radius(1), s.Background(secondaryColor))
			})
	}
	ui.Column().
		Style(s.Gap(3)).
		Children(func() {
			mkRow()
			mkRow()
		})
}

// handleComposerFileDrop 对齐 v3 拖放语义：发送首个文件，发送期间忽略。
func handleComposerFileDrop(paths []string) {
	conversationID := selectedConversationID.Get()
	if len(paths) == 0 || fileSendBusy.Get() || conversationID == "" || viewHooks.OnSendDroppedFile == nil {
		return
	}
	fileSendBusy.Set(true)
	chatCommandError.Set("")
	viewHooks.OnSendDroppedFile(conversationID, paths[0])
}

func submitChat() {
	if composerSending.Get() {
		return
	}
	body := strings.TrimSpace(composerDraft.Get())
	conversationID := selectedConversationID.Get()
	if body == "" || conversationID == "" {
		return
	}
	if viewHooks.OnSendText == nil {
		return
	}
	composerSending.Set(true)
	viewHooks.OnSendText(conversationID, body)
}

// chatRow 按行类型分发：分隔线伪行、文件卡片、文本气泡。
func chatRow(message ChatMessage) {
	switch message.Kind {
	case unreadDividerKind:
		unreadDividerRow()
		return
	case "file":
		fileMessageCard(message)
		return
	}
	chatBubbleRow(message)
}

// unreadDividerRow 渲染「以下为新消息」分隔线（细线 + 文案 + 细线）。
func unreadDividerRow() {
	ui.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.PaddingY(4)).
		Children(func() {
			ui.Box().Style(s.Grow(1), s.Height(1), s.Background(progressTrackBg))
			ui.Text("以下为新消息").Style(s.FontSize(9), s.TextColor(mutedColor))
			ui.Box().Style(s.Grow(1), s.Height(1), s.Background(progressTrackBg))
		})
}

// copyMessageBody 把消息正文写入系统剪贴板并记录提示时间（对齐 v3 复制）。
func copyMessageBody(message ChatMessage) {
	if strings.TrimSpace(message.Body) == "" {
		return
	}
	ui.Current().Clipboard().SetText(message.Body)
	store.Default().SetCopiedMessage(message.MessageID, time.Now())
}

// deleteMessage 发起删除：清空旧错误行并交给壳的异步协调器。
func deleteMessage(message ChatMessage) {
	chatCommandError.Set("")
	if viewHooks.OnDeleteMessage != nil {
		viewHooks.OnDeleteMessage(message.ConversationID, message.MessageID)
	}
}

// copiedTipVisible 报告「已复制」提示是否仍在时间窗内。
func copiedTipVisible(messageID string) bool {
	id, at := store.Default().CopiedMessage()
	if id == "" || id != messageID || at.IsZero() {
		return false
	}
	return time.Since(at) < copyTipDuration
}

// highlightBorderWidth 搜索命中跳转目标的描边宽度（未命中不描边）。
func highlightBorderWidth(highlighted bool) float32 {
	if highlighted {
		return 2
	}
	return 0
}

// highlightBorderColor 描边色：入站气泡白底用主青色，出站气泡青底用深青，
// 保证两种方向的目标消息都能看出描边。
func highlightBorderColor(outgoing bool) s.Color {
	if outgoing {
		return bubbleOutgoingBorder
	}
	return tealColor
}

// bubbleActionColor 操作按钮文字色：出站气泡底色深用浅色，入站用次要灰。
func bubbleActionColor(outgoing bool) s.Color {
	if outgoing {
		return bubbleOutgoingMeta
	}
	return secondaryColor
}

// fileMessageCard 对齐 v3 FileMessageCard：方向+时间头、文件名、进度条
// （active+telemetry 且文件未缺失时）、比例/速率/ETA/状态 meta、缺失态。
func fileMessageCard(message ChatMessage) {
	outgoing := message.Direction == "outgoing"
	state := inferTransferState(message)
	// 缺失态仅针对入站落地文件（出站消息的源文件被移动/删除不改变卡片状态）。
	fileRemoved := message.Kind == "file" && message.Direction == "incoming" && message.FilePath != "" && !message.FileExists
	hasTelemetry := hasTransferTelemetry(message.Transfer, state)
	showProgress := message.Transfer != nil && message.Transfer.Active && hasTelemetry && !fileRemoved
	percent := displayPercent(fileRawPercent(message.Transfer), state)

	ui.Row().
		Style(s.Width(s.Fill), s.Padding(4),
			s.Justify(func() s.Alignment {
				if outgoing {
					return s.End
				}
				return s.Start
			}()),
		).
		Children(func() {
			ui.Show(func() bool { return selectionMode.Get() }, func() {
				chatSelectToggle(message)
			})
			card := ui.Column().
				Group().
				Style(s.Width(340), s.Gap(4),
					s.PaddingX(12), s.PaddingY(8), s.Radius(10),
					s.BorderWidth(highlightBorderWidth(message.Highlighted)),
					s.BorderColor(highlightBorderColor(outgoing)),
					s.Background(fileCardBg),
				).
				Children(func() {
					ui.Row().
						Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).
						Children(func() {
							ui.Text(fileDirectionLabel(message.Direction)).
								Style(s.FontSize(9), s.TextColor(mutedColor))
							ui.Box().Style(s.Grow(1))
							ui.Show(func() bool { return !selectionMode.Get() }, func() {
								label := "删除文件消息"
								if fileRemoved {
									label = "清除缺失文件"
								}
								iconActionButton(label, func() { deleteMessage(message) }, func() {
									drawTrashIcon(mutedColor)
								})
							})
							ui.Text(FormatChatTime(message.CreatedAt)).
								Style(s.FontSize(9), s.TextColor(mutedColor))
						})
					ui.Text(chatMessageLabelText(message)).
						Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(textColor))
					ui.Show(func() bool { return imageViewerAvailable(message) }, func() {
						ui.ButtonBase().
							OnClick(func() { openImageViewer(message) }).
							Style(s.PaddingX(8), s.PaddingY(3), s.Radius(6), s.Background(navActiveBg)).
							Children(func() {
								ui.Text("查看原图").Style(s.FontSize(9), s.TextColor(secondaryColor))
							})
					})
					if fileRemoved {
						ui.Text("文件已移除").
							Style(s.FontSize(10), s.TextColor(errorColor))
					}
					if showProgress {
						ui.Row().
							Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).
							Children(func() {
								ui.Box().
									Style(s.Width(260), s.Height(6), s.Radius(3), s.Background(progressTrackBg)).
									Children(func() {
										ui.Box().
											Style(s.Width(2.6*float32(percent)), s.Height(6), s.Radius(3), s.Background(progressBarBg))
									})
								ui.Text(strconv.Itoa(percent)+"%").
									Style(s.FontSize(9), s.TextColor(mutedColor))
							})
					}
					ui.Row().
						Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).
						Children(func() {
							if message.Transfer != nil && hasTelemetry && !fileRemoved {
								ui.Text(formatFileSize(message.Transfer.BytesTransferred)+" / "+formatFileSize(message.Transfer.FileSize)).
									Style(s.FontSize(9), s.TextColor(mutedColor))
							}
							if message.Transfer != nil && message.Transfer.RateBytesPerSec > 0 {
								ui.Text("速率 "+formatRate(message.Transfer.RateBytesPerSec)).
									Style(s.FontSize(9), s.TextColor(mutedColor))
							}
							if message.Transfer != nil {
								if eta := formatEta(message.Transfer.EtaSeconds, state); eta != "" {
									ui.Text(eta).Style(s.FontSize(9), s.TextColor(mutedColor))
								}
							}
							ui.Text(transferStateLabel(state)).
								Style(s.FontSize(9), s.TextColor(func() s.Color {
									if state == "failed" {
										return errorColor
									}
									return mutedColor
								}))
						})
				})
			if fileMessageRevealable(message) {
				card.OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress && ev.Button == 1 {
						openContextMenuAt(contextMenuState{kind: "file", id: message.MessageID, path: message.FilePath}, ev.Window)
					}
				})
			}
		})
}

// fileMessageRevealable 报告文件消息是否可定位本地文件：入站为下载落地文件、
// 出站为发送时记录的源文件，均要求存在。
func fileMessageRevealable(message ChatMessage) bool {
	return message.Kind == "file" && message.FilePath != "" && message.FileExists
}

// chatMessageLabelText 文件卡片标题：空正文回退「[文件]」。
func chatMessageLabelText(message ChatMessage) string {
	if strings.TrimSpace(message.Body) == "" {
		return "[文件]"
	}
	return message.Body
}

func chatBubbleRow(message ChatMessage) {
	outgoing := message.Direction == "outgoing"
	ui.Row().
		Style(s.Width(s.Fill), s.PaddingY(5), s.PaddingX(4),
			s.Justify(func() s.Alignment {
				if outgoing {
					return s.End
				}
				return s.Start
			}()),
		).
		Children(func() {
			ui.Show(func() bool { return selectionMode.Get() }, func() {
				chatSelectToggle(message)
			})
			ui.Column().
				Label("消息气泡 "+message.MessageID).
				Group().
				Style(s.Gap(4), s.MaxWidth(s.Percent(68))).
				Children(func() {
					chatBubbleBody(message, outgoing)
					chatBubbleFoot(message, outgoing)
				})
		})
}

// chatBubbleBody 绘制气泡本体（仅正文；时间与操作在气泡下方 foot 行）。
func chatBubbleBody(message ChatMessage, outgoing bool) {
	ui.Box().
		Label("气泡背景 "+message.MessageID).
		Style(
			s.PaddingX(13), s.PaddingY(9), s.Radius(radiusBubble),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if message.Highlighted {
					return highlightBorderColor(outgoing)
				}
				if outgoing {
					return s.RGBA(0, 0, 0, 0)
				}
				return borderColor
			}),
			s.Shadow(func() s.BoxShadow {
				if outgoing {
					return s.BoxShadow{}
				}
				return s.BoxShadow{Y: 1, Blur: 2, Color: shadowSoftColor}
			}),
			s.Background(func() s.Color {
				if outgoing {
					return bubbleOutgoingBg
				}
				return bubbleIncomingBg
			}),
		).
		Children(func() {
			ui.Text(chatMessageLabel(message)).
				Label("消息正文 "+message.MessageID).
				Style(s.FontSize(14), s.TextColor(func() s.Color {
					if outgoing {
						return bubbleOutgoingText
					}
					return textColor
				}))
		})
}

// chatBubbleFoot 绘制气泡下方 foot 行：时间/状态与操作组，出站反排
// （时间靠右、操作靠左，对齐 v3 .ms-message-foot）。
func chatBubbleFoot(message ChatMessage, outgoing bool) {
	ui.Row().
		Style(
			s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.PaddingX(2),
			s.Reverse(outgoing),
		).
		Children(func() {
			ui.Text(func() string {
				meta := FormatChatTime(message.CreatedAt)
				if outgoing {
					if state := formatMessageState(message.Status); state != "" {
						meta = meta + " · " + state
					}
				}
				return meta
			}).Style(s.FontSize(11), s.TextColor(func() s.Color {
				if outgoing {
					return bubbleOutgoingMeta
				}
				return mutedColor
			}))
			ui.Show(func() bool { return !selectionMode.Get() }, func() {
				bubbleActions(message, outgoing)
			})
		})
}

// bubbleActions 绘制气泡操作：常显「已复制」提示 + 悬停显示的复制/删除
// 图标按钮（v3 .ms-message-actions、.ms-icon-button）。
func bubbleActions(message ChatMessage, outgoing bool) {
	color := bubbleActionColor(outgoing)
	ui.Row().
		Style(s.Align(s.Center), s.Gap(2)).
		Children(func() {
			ui.Show(func() bool {
				store.Default().Version().Get()
				return copiedTipVisible(message.MessageID)
			}, func() {
				ui.Text("已复制").Style(s.FontSize(11), s.TextColor(color))
			})
			iconActionButton("复制消息文本", func() { copyMessageBody(message) }, func() {
				drawCopyIcon(color)
			})
			iconActionButton("删除消息", func() { deleteMessage(message) }, func() {
				drawTrashIcon(color)
			})
		})
}

// iconActionButton 绘制 28×28 图标操作按钮：默认隐形，悬停消息卡（Group）
// 时显示，按钮自身悬停有底色反馈。
func iconActionButton(label string, onClick func(), draw func()) {
	ui.ButtonBase().
		Label(label).
		OnClick(onClick).
		Style(
			s.Width(28), s.Height(28), s.Radius(6),
			s.Background(s.RGBA(0, 0, 0, 0)),
			s.Opacity(0),
			s.GroupHover(s.Opacity(1)),
			s.Hover(s.Background(hoverBg)),
			s.Align(s.Center), s.Justify(s.Center),
		).
		Children(draw)
}

// drawCopyIcon 自绘复制图标：两张错位圆角矩形描边（对齐 v3 svg）。
func drawCopyIcon(color s.Color) {
	ui.Box().
		Style(s.Width(16), s.Height(16)).
		Children(func() {
			ui.Box().
				Style(
					s.Attach(s.AnchorTopLeft, s.AnchorTopLeft),
					s.Left(6), s.Top(1),
					s.Width(8), s.Height(8), s.Radius(2),
					s.BorderWidth(1.4), s.BorderColor(color),
				)
			ui.Box().
				Style(
					s.Attach(s.AnchorTopLeft, s.AnchorTopLeft),
					s.Left(2), s.Top(5),
					s.Width(8), s.Height(8), s.Radius(2),
					s.BorderWidth(1.4), s.BorderColor(color),
				)
		})
}

// drawTrashIcon 自绘垃圾桶图标：盖线 + 提手 + 桶身（对齐 v3 svg）。
func drawTrashIcon(color s.Color) {
	ui.Box().
		Style(s.Width(16), s.Height(16)).
		Children(func() {
			ui.Box().
				Style(
					s.Attach(s.AnchorTopLeft, s.AnchorTopLeft),
					s.Left(2), s.Top(4),
					s.Width(12), s.Height(1.4), s.Radius(1),
					s.Background(color),
				)
			ui.Box().
				Style(
					s.Attach(s.AnchorTopLeft, s.AnchorTopLeft),
					s.Left(6), s.Top(2),
					s.Width(4), s.Height(3), s.Radius(1),
					s.BorderWidth(1.2), s.BorderColor(color),
				)
			ui.Box().
				Style(
					s.Attach(s.AnchorTopLeft, s.AnchorTopLeft),
					s.Left(3.5), s.Top(6),
					s.Width(9), s.Height(9), s.Radius(1.5),
					s.BorderWidth(1.2), s.BorderColor(color),
				)
		})
}
