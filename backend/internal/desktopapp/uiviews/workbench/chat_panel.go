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

var sendButtonBusyBg = s.RGB(148, 163, 184)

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
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bgColor), s.Padding(16), s.Gap(8)).
		Children(func() {
			ui.Row().
				Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).
				Children(func() {
					ui.Text("●").
						Style(s.FontSize(9), s.TextColor(func() s.Color {
							st.Version().Get()
							return selectedSessionStatusColor(st.Snapshot())
						}))
					ui.Text(func() string {
						st.Version().Get()
						return selectedSessionLabel(st.Snapshot())
					}).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(textColor))
					ui.Box().Style(s.Grow(1))
					ui.ButtonBase().
						OnClick(func() { SetSearchOpen(!searchOpen.Get()) }).
						Children(func() {
							ui.Text(func() string {
								if searchOpen.Get() {
									return "关闭搜索"
								}
								return "搜索"
							}).Style(s.FontSize(10), s.TextColor(secondaryColor))
						})
					ui.Show(func() bool {
						st.Version().Get()
						window := st.ChatWindow()
						return window.ConversationID != "" &&
							len(BuildChatMessages(st.Snapshot(), window.ConversationID, window.OlderMessages)) > 0
					}, func() {
						ui.ButtonBase().
							OnClick(toggleSelectionMode).
							Children(func() {
								ui.Text(func() string {
									if selectionMode.Get() {
										return "退出批量管理"
									}
									return "批量管理"
								}).Style(s.FontSize(10), s.TextColor(secondaryColor))
							})
					})
					ui.Show(func() bool {
						st.Version().Get()
						return st.ChatWindow().ConversationID != ""
					}, func() {
						ui.ButtonBase().
							OnClick(func() { openRenameDialog(st) }).
							Children(func() {
								ui.Text("重命名").Style(s.FontSize(10), s.TextColor(secondaryColor))
							})
					})
					ui.Text("聊天（文本/文件/搜索/管理/重命名）").
						Style(s.FontSize(10), s.TextColor(mutedColor))
				})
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
				FollowEnd().
				Style(s.Grow(1), s.Width(s.Fill))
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
				ui.Text("还没有消息，先发一条试试看。").
					Style(s.FontSize(11), s.TextColor(mutedColor), s.Padding(8))
			})
			ui.Show(func() bool { return selectionMode.Get() }, func() {
				selectionToolbar(st)
			})
			ui.Text(func() string {
				return composerError.Get()
			}).Style(s.FontSize(10), s.TextColor(s.RGB(180, 35, 24)))
			ui.Text(func() string {
				return chatCommandError.Get()
			}).Style(s.FontSize(10), s.TextColor(s.RGB(180, 35, 24)))
			chatComposer()
		})
	installChatNavWatches(st)
	deleteSelectedConfirm()
	renameDialog(st)
	imageViewerDialog()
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
	renameBusy.Set(false)
	renameError.Set("")
	renameDraft.Set("")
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

func chatComposer() {
	ui.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).
		Children(func() {
			ui.TextInput(composerDraft).
				Placeholder("输入消息，Enter 发送").
				OnSubmit(submitChat).
				ReadOnly(composerSending).
				Style(s.Grow(1))
			ui.ButtonBase().
				AccessDisabled(composerSending).
				Style(
					s.PaddingX(14), s.PaddingY(8), s.Radius(8),
					s.Background(func() s.Color {
						if composerSending.Get() {
							return sendButtonBusyBg
						}
						return tealColor
					}),
				).
				OnClick(submitChat).
				Children(func() {
					ui.Text("发送").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(onAccent))
				})
		})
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
		return s.RGB(8, 70, 66)
	}
	return tealColor
}

// bubbleActionColor 操作按钮文字色：出站气泡底色深用浅色，入站用次要灰。
func bubbleActionColor(outgoing bool) s.Color {
	if outgoing {
		return s.RGB(209, 245, 240)
	}
	return secondaryColor
}

var fileCardBg = s.RGB(255, 255, 255)
var progressTrackBg = s.RGB(226, 232, 240)
var progressBarBg = s.RGB(15, 118, 110)

// fileMessageCard 对齐 v3 FileMessageCard：方向+时间头、文件名、进度条
// （active+telemetry 且文件未缺失时）、比例/速率/ETA/状态 meta、缺失态。
func fileMessageCard(message ChatMessage) {
	outgoing := message.Direction == "outgoing"
	state := inferTransferState(message)
	// 对齐 v3 fileExists === false：仅入站文件带落地路径，存在性才可判定；
	// 出站消息无路径（FilePath 为空）不视为缺失。
	fileRemoved := message.Kind == "file" && message.FilePath != "" && !message.FileExists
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
			ui.Column().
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
								ui.ButtonBase().
									OnClick(func() { deleteMessage(message) }).
									Children(func() {
										label := "删除"
										if fileRemoved {
											label = "清除"
										}
										ui.Text(label).Style(s.FontSize(9), s.TextColor(secondaryColor))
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
							Style(s.FontSize(10), s.TextColor(s.RGB(180, 35, 24)))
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
										return s.RGB(180, 35, 24)
									}
									return mutedColor
								}))
						})
				})
		})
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
			ui.Column().
				Style(s.Gap(2),
					s.PaddingX(10), s.PaddingY(6), s.Radius(10),
					s.BorderWidth(highlightBorderWidth(message.Highlighted)),
					s.BorderColor(highlightBorderColor(outgoing)),
					s.Background(func() s.Color {
						if outgoing {
							return tealColor
						}
						return onAccent
					}),
				).
				Children(func() {
					ui.Text(chatMessageLabel(message)).
						Style(s.FontSize(12), s.TextColor(func() s.Color {
							if outgoing {
								return onAccent
							}
							return textColor
						}))
					ui.Text(func() string {
						meta := FormatChatTime(message.CreatedAt)
						if outgoing {
							if state := formatMessageState(message.Status); state != "" {
								meta = meta + " · " + state
							}
						}
						return meta
					}).Style(s.FontSize(9), s.TextColor(func() s.Color {
						if outgoing {
							return s.RGB(209, 245, 240)
						}
						return mutedColor
					}))
					ui.Show(func() bool { return !selectionMode.Get() }, func() {
						bubbleActions(message, outgoing)
					})
				})
		})
}

// bubbleActions 文本气泡脚部操作行：可选「已复制」提示 + 复制/删除。
func bubbleActions(message ChatMessage, outgoing bool) {
	ui.Row().
		Style(s.Align(s.Center), s.Gap(10)).
		Children(func() {
			ui.Show(func() bool {
				store.Default().Version().Get()
				return copiedTipVisible(message.MessageID)
			}, func() {
				ui.Text("已复制").Style(s.FontSize(9), s.TextColor(bubbleActionColor(outgoing)))
			})
			ui.ButtonBase().
				OnClick(func() { copyMessageBody(message) }).
				Children(func() {
					ui.Text("复制").Style(s.FontSize(9), s.TextColor(bubbleActionColor(outgoing)))
				})
			ui.ButtonBase().
				OnClick(func() { deleteMessage(message) }).
				Children(func() {
					ui.Text("删除").Style(s.FontSize(9), s.TextColor(bubbleActionColor(outgoing)))
				})
		})
}
