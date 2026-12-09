package workbench

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

var (
	composerDraft   = ui.NewSignal("")
	composerError   = ui.NewSignal("")
	composerSending = ui.NewSignal(false)
)

var sendButtonBusyBg = s.RGB(148, 163, 184)

func SetComposerDraft(text string) { composerDraft.Set(text) }

func ComposerDraftSignal() *ui.Signal[string] { return composerDraft }

func ComposerErrorSignal() *ui.Signal[string] { return composerError }

func ComposerSendingSignal() *ui.Signal[bool] { return composerSending }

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
					ui.Text("文本消息（文件/搜索/管理 3.3b–c）").
						Style(s.FontSize(10), s.TextColor(mutedColor))
				})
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
			ui.List(chatItemsSource(st), func(message ChatMessage) string {
				return message.MessageID
			}, func(message ChatMessage, _ ui.ListRow) { chatRow(message) }).
				FollowEnd().
				Style(s.Grow(1), s.Width(s.Fill))
			ui.Show(func() bool {
				st.Version().Get()
				window := st.ChatWindow()
				return !window.Loading && window.Error == "" && len(BuildChatMessages(st.Snapshot(), window.ConversationID, window.OlderMessages)) == 0
			}, func() {
				ui.Text("还没有消息，先发一条试试看。").
					Style(s.FontSize(11), s.TextColor(mutedColor), s.Padding(8))
			})
			ui.Text(func() string {
				return composerError.Get()
			}).Style(s.FontSize(10), s.TextColor(s.RGB(180, 35, 24)))
			chatComposer()
		})
}

func chatItemsSource(st *store.Store) func() []ChatMessage {
	return func() []ChatMessage {
		st.Version().Get()
		window := st.ChatWindow()
		return BuildChatMessages(st.Snapshot(), window.ConversationID, window.OlderMessages)
	}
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

// chatRow 按消息类型分发：文件消息渲染卡片，文本走气泡。
func chatRow(message ChatMessage) {
	if message.Kind == "file" {
		fileMessageCard(message)
		return
	}
	chatBubbleRow(message)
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
			ui.Column().
				Style(s.Width(340), s.Gap(4),
					s.PaddingX(12), s.PaddingY(8), s.Radius(10),
					s.Background(fileCardBg),
				).
				Children(func() {
					ui.Row().
						Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).
						Children(func() {
							ui.Text(fileDirectionLabel(message.Direction)).
								Style(s.FontSize(9), s.TextColor(mutedColor))
							ui.Text(FormatChatTime(message.CreatedAt)).
								Style(s.FontSize(9), s.TextColor(mutedColor))
						})
					ui.Text(chatMessageLabelText(message)).
						Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(textColor))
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
			ui.Column().
				Style(s.Gap(2),
					s.PaddingX(10), s.PaddingY(6), s.Radius(10),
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
				})
		})
}
