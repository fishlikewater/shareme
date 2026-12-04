package desktopapp

import (
	"fmt"
	"sort"
	"strings"
	"time"

	appruntime "shareme/backend/internal/app"
)

type quickSendTarget struct {
	ConversationID string
	Label          string
}

// buildQuickSendTargets 把最近的会话整理成快速发送菜单项：设备置顶优先，
// 其余按会话更新时间降序，并截断到 limit 条。
func buildQuickSendTargets(snapshot appruntime.BootstrapSnapshot, limit int) []quickSendTarget {
	if limit <= 0 {
		return nil
	}

	pinned := make(map[string]bool, len(snapshot.Peers))
	for _, peer := range snapshot.Peers {
		pinned[peer.DeviceID] = peer.Pinned
	}

	conversations := make([]appruntime.ConversationSnapshot, 0, len(snapshot.Conversations))
	for _, conversation := range snapshot.Conversations {
		if conversation.ConversationID == "" {
			continue
		}
		conversations = append(conversations, conversation)
	}

	sort.SliceStable(conversations, func(i, j int) bool {
		pinnedI := pinned[conversations[i].PeerDeviceID]
		pinnedJ := pinned[conversations[j].PeerDeviceID]
		if pinnedI != pinnedJ {
			return pinnedI
		}
		return quickSendUpdatedAt(conversations[i].UpdatedAt).After(quickSendUpdatedAt(conversations[j].UpdatedAt))
	})

	if len(conversations) > limit {
		conversations = conversations[:limit]
	}

	targets := make([]quickSendTarget, 0, len(conversations))
	for _, conversation := range conversations {
		targets = append(targets, quickSendTarget{
			ConversationID: conversation.ConversationID,
			Label:          quickSendLabel(conversation),
		})
	}
	return targets
}

func quickSendLabel(conversation appruntime.ConversationSnapshot) string {
	name := strings.TrimSpace(conversation.Name)
	peerName := strings.TrimSpace(conversation.PeerDeviceName)
	if name == "" {
		return peerName
	}
	if peerName != "" && peerName != name {
		return fmt.Sprintf("%s（%s）", name, peerName)
	}
	return name
}

func quickSendUpdatedAt(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(value))
	if err != nil {
		return time.Time{}
	}
	return parsed
}
