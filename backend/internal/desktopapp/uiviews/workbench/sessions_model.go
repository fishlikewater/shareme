package workbench

import (
	"sort"
	"strings"
	"time"

	appruntime "shareme/backend/internal/app"
)

// SessionItem 是会话列表的渲染模型：会话快照 + 关联设备 + 最新消息摘要。
// 语义对齐 v3 snapshot-store::ConversationListItem/buildConversationSummaries。
type SessionItem struct {
	ConversationID     string
	PeerDeviceID       string
	PeerDeviceName     string
	Name               string
	UpdatedAt          string
	UnreadCount        int
	Peer               *appruntime.PeerSnapshot
	LastMessageAt      string
	LastMessagePreview string
}

// BuildSessionItems 组装并按 v3 规则排序会话：置顶设备优先，其次
// lastMessageAt 降序、updatedAt 降序、conversationId 升序。
func BuildSessionItems(sn appruntime.BootstrapSnapshot) []SessionItem {
	latest := latestMessageByConversation(sn.Messages)
	peersByID := make(map[string]*appruntime.PeerSnapshot, len(sn.Peers))
	for i := range sn.Peers {
		peersByID[sn.Peers[i].DeviceID] = &sn.Peers[i]
	}

	items := make([]SessionItem, 0, len(sn.Conversations))
	for _, conversation := range sn.Conversations {
		item := SessionItem{
			ConversationID: conversation.ConversationID,
			PeerDeviceID:   conversation.PeerDeviceID,
			PeerDeviceName: conversation.PeerDeviceName,
			Name:           conversation.Name,
			UpdatedAt:      conversation.UpdatedAt,
			UnreadCount:    conversation.UnreadCount,
			Peer:           peersByID[conversation.PeerDeviceID],
		}
		if message, ok := latest[conversation.ConversationID]; ok {
			item.LastMessageAt = message.CreatedAt
			item.LastMessagePreview = messagePreview(message)
		}
		items = append(items, item)
	}

	sort.SliceStable(items, func(i, j int) bool {
		left, right := items[i], items[j]
		leftPinned := left.Peer != nil && left.Peer.Pinned
		rightPinned := right.Peer != nil && right.Peer.Pinned
		if leftPinned != rightPinned {
			return leftPinned
		}
		if cmp := compareRecencyDesc(left.LastMessageAt, right.LastMessageAt); cmp != 0 {
			return cmp < 0
		}
		if cmp := compareRecencyDesc(left.UpdatedAt, right.UpdatedAt); cmp != 0 {
			return cmp < 0
		}
		return strings.Compare(left.ConversationID, right.ConversationID) < 0
	})
	return items
}

// SessionLabel 对齐 v3 resolveSessionLabel：会话名 > 备注名 > 设备名 > peerDeviceName。
func SessionLabel(item SessionItem) string {
	if name := strings.TrimSpace(item.Name); name != "" {
		return name
	}
	if item.Peer != nil {
		if remark := strings.TrimSpace(item.Peer.RemarkName); remark != "" {
			return remark
		}
		if item.Peer.DeviceName != "" {
			return item.Peer.DeviceName
		}
	}
	return item.PeerDeviceName
}

// SessionPreview 对齐 v3 `lastMessagePreview ?? describeSession(session)`。
func SessionPreview(item SessionItem) string {
	if item.LastMessagePreview != "" {
		return item.LastMessagePreview
	}
	if strings.TrimSpace(item.Name) != "" {
		return "与 " + item.PeerDeviceName + " 的会话"
	}
	if item.Peer == nil {
		return "会话"
	}
	if !item.Peer.Reachable {
		return "设备暂时无法直连"
	}
	if item.Peer.Online {
		return "已配对，可立即发送"
	}
	return "已配对，可继续直连"
}

// SessionStatusTone 对齐 v3 resolveStatusClass：已配对且可达→OK；
// 未配对但可达→Warn；其余（含 peer 缺失）→Muted。
func SessionStatusTone(peer *appruntime.PeerSnapshot) int {
	if peer == nil {
		return StatusToneNeutral
	}
	if peer.Trusted && peer.Reachable {
		return StatusToneOK
	}
	if !peer.Trusted && peer.Reachable {
		return StatusToneWarn
	}
	return StatusToneNeutral
}

// FormatSessionTime 对齐 v3 formatConversationTime：当天 HH:MM、跨天 MM-DD、非法值隐藏。
func FormatSessionTime(value string, now time.Time) string {
	parsed, ok := parseTimestamp(value)
	if !ok {
		return ""
	}
	local := parsed.In(now.Location())
	if local.Year() == now.Year() && local.YearDay() == now.YearDay() {
		return local.Format("15:04")
	}
	return local.Format("01-02")
}

func messagePreview(message appruntime.MessageSnapshot) string {
	if message.Kind == "file" {
		if message.Direction == "incoming" {
			return "收到一个文件"
		}
		return "发送了一个文件"
	}
	return message.Body
}

func latestMessageByConversation(messages []appruntime.MessageSnapshot) map[string]appruntime.MessageSnapshot {
	latest := make(map[string]appruntime.MessageSnapshot)
	for _, message := range messages {
		current, ok := latest[message.ConversationID]
		if !ok || compareConversationMessage(current, message) < 0 {
			latest[message.ConversationID] = message
		}
	}
	return latest
}

func compareConversationMessage(left, right appruntime.MessageSnapshot) int {
	if cmp := compareCreatedAt(left.CreatedAt, right.CreatedAt); cmp != 0 {
		return cmp
	}
	return strings.Compare(left.MessageID, right.MessageID)
}

// compareRecencyDesc 返回降序比较：两边均有值时较新者为负（排前）。
func compareRecencyDesc(left, right string) int {
	if left != "" && right != "" {
		return compareCreatedAt(right, left)
	}
	if left != "" {
		return -1
	}
	if right != "" {
		return 1
	}
	return 0
}

// compareCreatedAt 解析成功时按时间比较，任一非法回退字符串比较（对齐 v3）。
func compareCreatedAt(left, right string) int {
	leftTime, leftOK := parseTimestamp(left)
	rightTime, rightOK := parseTimestamp(right)
	if leftOK && rightOK {
		return leftTime.Compare(rightTime)
	}
	return strings.Compare(left, right)
}

func parseTimestamp(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}
