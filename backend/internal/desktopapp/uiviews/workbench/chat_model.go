package workbench

import (
	"math"
	"sort"
	"strconv"
	"strings"

	appruntime "shareme/backend/internal/app"
)

// ChatMessage 是聊天列表的渲染模型，对齐 v3 ConversationMessage（含 transfer 卡片数据）。
type ChatMessage struct {
	MessageID      string
	ConversationID string
	Direction      string
	Kind           string
	Body           string
	Status         string
	CreatedAt      string
	FilePath       string
	FileExists     bool
	Transfer       *appruntime.TransferSnapshot
	// Highlighted 标记搜索命中跳转后的目标消息（视图描边高亮）。
	Highlighted bool
}

// BuildChatMessages 对齐 v3 buildConversationMessages：older 窗口与实时快照
// 按 messageID 去重（快照胜出），按（解析时间升序，同刻 messageID 升序）排序；
// 传输快照按 messageID 挂到消息（文件卡片用）。
func BuildChatMessages(sn appruntime.BootstrapSnapshot, conversationID string, older []appruntime.MessageSnapshot) []ChatMessage {
	if conversationID == "" {
		return nil
	}
	transfers := transfersByMessageID(sn.Transfers)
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
			FileExists:     message.FileExists,
			Transfer:       transfers[message.MessageID],
		}
	}
	return out
}

// transfersByMessageID 建立传输快照索引（一条消息至多一条传输）。
func transfersByMessageID(transfers []appruntime.TransferSnapshot) map[string]*appruntime.TransferSnapshot {
	if len(transfers) == 0 {
		return nil
	}
	byID := make(map[string]*appruntime.TransferSnapshot, len(transfers))
	for i := range transfers {
		transfer := transfers[i]
		byID[transfer.MessageID] = &transfer
	}
	return byID
}

// findUnreadDividerIndex 返回未读分隔线锚点：boundary 之后首条 incoming
// 消息的索引；boundary 为空或非法返回 -1。对齐 v3 未读分隔线语义。
func findUnreadDividerIndex(messages []ChatMessage, boundary string) int {
	if boundary == "" {
		return -1
	}
	boundaryAt, ok := parseTimestamp(boundary)
	if !ok {
		return -1
	}
	for i, message := range messages {
		if message.Direction != "incoming" {
			continue
		}
		createdAt, ok := parseTimestamp(message.CreatedAt)
		if !ok {
			continue
		}
		if createdAt.After(boundaryAt) {
			return i
		}
	}
	return -1
}

// newMessageCount 计算基线消息之后新增的消息数（基线为贴底时最后一条
// 消息在完整列表中的索引）。越界或异常输入按 0 处理。
func newMessageCount(total, tailIndex int) int {
	if total <= 0 || tailIndex < 0 || tailIndex >= total {
		return 0
	}
	return total - tailIndex - 1
}

// chatListRowIndex 把消息索引换算为列表行索引：未读分隔线伪行插在某条
// 消息之前时，其后的行整体下移一行。
func chatListRowIndex(messageIdx, dividerIdx int) int {
	if messageIdx < 0 {
		return -1
	}
	if dividerIdx >= 0 && messageIdx >= dividerIdx {
		return messageIdx + 1
	}
	return messageIdx
}

// searchHitDirectionLabel 对齐 v3 MessageSearchPanel：我发出/收到。
func searchHitDirectionLabel(direction string) string {
	if direction == "outgoing" {
		return "我发出"
	}
	return "收到"
}

// findChatMessageIndex 返回消息在渲染列表中的索引，未找到为 -1。
func findChatMessageIndex(messages []ChatMessage, messageID string) int {
	for i, message := range messages {
		if message.MessageID == messageID {
			return i
		}
	}
	return -1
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

// fileDirectionLabel 对齐 v3 formatDirectionLabel：接收/发送。
func fileDirectionLabel(direction string) string {
	switch direction {
	case "incoming":
		return "接收"
	case "outgoing":
		return "发送"
	}
	return "文件"
}

// transferStateLabel 对齐 v3 formatTransferState 中文文案。
func transferStateLabel(state string) string {
	switch state {
	case "preparing":
		return "准备极速传输"
	case "fallback_pending":
		return "准备回退普通传输"
	case "fallback_transferring":
		return "已回退普通传输"
	case "receiving":
		return "接收中"
	case "received":
		return "已接收"
	case "done":
		return "已完成"
	case "sending":
		return "传输中"
	case "sent":
		return "已发送"
	case "failed":
		return "传输失败"
	}
	return state
}

// inferTransferState 对齐 v3 inferMessageTransferState：优先 transfer 状态，
// 无 transfer 时入站 sent 视为已接收。
func inferTransferState(message ChatMessage) string {
	if message.Transfer != nil {
		return message.Transfer.State
	}
	if message.Kind == "file" && message.Direction == "incoming" && message.Status == "sent" {
		return "received"
	}
	return message.Status
}

// hasTransferTelemetry 对齐 v3 hasTransferTelemetry：终止/回退态视为有遥测；
// 进行态要求已有字节/百分比/速率数据（不伪造零点）。
func hasTransferTelemetry(transfer *appruntime.TransferSnapshot, state string) bool {
	if transfer == nil {
		return false
	}
	switch state {
	case "done", "received", "sent", "failed", "fallback_pending", "fallback_transferring":
		return true
	}
	return transfer.BytesTransferred > 0 || transfer.ProgressPercent > 0 || transfer.RateBytesPerSec > 0
}

// fileRawPercent 对齐 v3：优先 ProgressPercent，否则按 字节/大小 回退；clamp 0–100。
func fileRawPercent(transfer *appruntime.TransferSnapshot) float64 {
	if transfer == nil {
		return 0
	}
	value := transfer.ProgressPercent
	if value <= 0 {
		if transfer.BytesTransferred > 0 && transfer.FileSize > 0 {
			value = float64(transfer.BytesTransferred) / float64(transfer.FileSize) * 100
		}
	}
	if !math.IsNaN(value) && !math.IsInf(value, 0) {
		return math.Max(0, math.Min(100, value))
	}
	return 0
}

// displayPercent 对齐 v3：done→100，进行中四舍五入并封顶 99。
func displayPercent(raw float64, state string) int {
	if state == "done" {
		return 100
	}
	rounded := int(math.Round(raw))
	if rounded > 99 {
		return 99
	}
	return rounded
}

// formatFileSize 对齐 v3：B/KB/MB/GB，KB 起按四舍五入且最小 1。
func formatFileSize(fileSize int64) string {
	switch {
	case fileSize >= 1024*1024*1024:
		return strconv.FormatFloat(math.Max(1, math.Round(float64(fileSize)/(1024*1024*1024)*10)/10), 'f', -1, 64) + " GB"
	case fileSize >= 1024*1024:
		return strconv.Itoa(max(1, int(math.Round(float64(fileSize)/(1024*1024))))) + " MB"
	case fileSize >= 1024:
		return strconv.Itoa(max(1, int(math.Round(float64(fileSize)/1024)))) + " KB"
	}
	return strconv.FormatInt(fileSize, 10) + " B"
}

// formatRate 对齐 v3：MB/s、KB/s 四舍五入且最小 1；B/s 原样输出浮点值。
func formatRate(bytesPerSec float64) string {
	switch {
	case bytesPerSec >= 1024*1024:
		return strconv.Itoa(max(1, int(math.Round(bytesPerSec/(1024*1024))))) + " MB/s"
	case bytesPerSec >= 1024:
		return strconv.Itoa(max(1, int(math.Round(bytesPerSec/1024)))) + " KB/s"
	}
	return strconv.FormatFloat(bytesPerSec, 'f', -1, 64) + " B/s"
}

// formatEta 对齐 v3：终止/回退/完成态不展示；秒与分秒组合。
func formatEta(seconds *int64, state string) string {
	switch state {
	case "done", "failed", "received", "sent", "fallback_pending", "fallback_transferring":
		return ""
	}
	if seconds == nil || *seconds <= 0 {
		return ""
	}
	rounded := max(1, int(math.Round(float64(*seconds))))
	minutes := rounded / 60
	remainder := rounded % 60
	if minutes == 0 {
		return "预计 " + strconv.Itoa(rounded) + " 秒"
	}
	if remainder == 0 {
		return "预计 " + strconv.Itoa(minutes) + " 分钟"
	}
	return "预计 " + strconv.Itoa(minutes) + " 分 " + strconv.Itoa(remainder) + " 秒"
}
