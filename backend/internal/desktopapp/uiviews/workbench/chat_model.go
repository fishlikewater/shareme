package workbench

import (
	"sort"
	"strings"

	appruntime "shareme/backend/internal/app"
)

// ChatMessage 是聊天列表的渲染模型，对齐 v3 ConversationMessage（不含 transfer，3.3b 扩展）。
type ChatMessage struct {
	MessageID      string
	ConversationID string
	Direction      string
	Kind           string
	Body           string
	Status         string
	CreatedAt      string
	FilePath       string
}

// BuildChatMessages 对齐 v3 buildConversationMessages：older 窗口与实时快照
// 按 messageID 去重（快照胜出），按（解析时间升序，同刻 messageID 升序）排序。
func BuildChatMessages(sn appruntime.BootstrapSnapshot, conversationID string, older []appruntime.MessageSnapshot) []ChatMessage {
	if conversationID == "" {
		return nil
	}
	byID := make(map[string]appruntime.MessageSnapshot, len(older)+len(sn.Messages))
	for _, message := range older {
		if message.ConversationID == conversationID {
			byID[message.MessageID] = message
		}
	}
	for _, message := range sn.Messages {
		if message.ConversationID == conversationID {
			byID[message.MessageID] = message
		}
	}

	messages := make([]appruntime.MessageSnapshot, 0, len(byID))
	for _, message := range byID {
		messages = append(messages, message)
	}
	sort.Slice(messages, func(i, j int) bool {
		return compareConversationMessage(messages[i], messages[j]) < 0
	})

	out := make([]ChatMessage, len(messages))
	for i, message := range messages {
		out[i] = ChatMessage{
			MessageID:      message.MessageID,
			ConversationID: message.ConversationID,
			Direction:      message.Direction,
			Kind:           message.Kind,
			Body:           message.Body,
			Status:         message.Status,
			CreatedAt:      message.CreatedAt,
			FilePath:       message.FilePath,
		}
	}
	return out
}

// chatListStatus 对齐 v3 ChatMessageList 顶部状态文案优先级。
func chatListStatus(hasMore, loading bool, errMsg string, count int) string {
	if loading {
		return "正在加载更早消息..."
	}
	if errMsg != "" {
		return errMsg
	}
	if hasMore {
		return "继续上滑可加载更早消息"
	}
	if count > 0 {
		return "已显示全部历史消息"
	}
	return ""
}

// FormatChatTime 对齐 v3 Intl zh-CN numeric month/day + 2-digit hour/minute；
// 本轮输出固定 `01-02 15:04`，非法值原样返回。
func FormatChatTime(createdAt string) string {
	parsed, ok := parseTimestamp(createdAt)
	if !ok {
		return createdAt
	}
	return parsed.Local().Format("01-02 15:04")
}

// formatMessageState 对齐 v3：sent→已发送、sending→发送中、其他原样。
func formatMessageState(status string) string {
	switch status {
	case "sent":
		return "已发送"
	case "sending":
		return "发送中"
	}
	return status
}

// chatMessageLabel 气泡展示正文：文件消息在 3.3b 渲染卡片，此处保留文本回退。
func chatMessageLabel(message ChatMessage) string {
	if message.Kind == "file" {
		if strings.TrimSpace(message.Body) == "" {
			return "[文件]"
		}
		return "[文件] " + message.Body
	}
	return message.Body
}
