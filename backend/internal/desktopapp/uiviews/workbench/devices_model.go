package workbench

import (
	"fmt"
	"sort"
	"strings"
	"time"

	appruntime "shareme/backend/internal/app"
)

// DeviceItem 是设备列表行的派生视图模型（对齐 v3 buildPeerSummaries）。
type DeviceItem struct {
	DeviceID     string
	DisplayName  string
	ShortName    string
	SessionCount int
	Pinned       bool
	Trusted      bool
	Reachable    bool
	Online       bool
}

// BuildDeviceItems 派生设备列表：trustedOnly 过滤已配对设备；排序为
// 置顶降序 → 可信可达优先 → 名称 → DeviceID（对齐 v3 peerPriority）。
func BuildDeviceItems(sn appruntime.BootstrapSnapshot, trustedOnly bool) []DeviceItem {
	sessionCounts := make(map[string]int, len(sn.Conversations))
	for _, c := range sn.Conversations {
		sessionCounts[c.PeerDeviceID]++
	}
	items := make([]DeviceItem, 0, len(sn.Peers))
	for _, p := range sn.Peers {
		if trustedOnly && !p.Trusted {
			continue
		}
		name := strings.TrimSpace(p.DeviceName)
		if name == "" {
			name = p.DeviceID
		}
		items = append(items, DeviceItem{
			DeviceID:     p.DeviceID,
			DisplayName:  name,
			ShortName:    buildShortName(name),
			SessionCount: sessionCounts[p.DeviceID],
			Pinned:       p.Pinned,
			Trusted:      p.Trusted,
			Reachable:    p.Reachable,
			Online:       p.Online,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.Pinned != b.Pinned {
			return a.Pinned
		}
		if pa, pb := devicePriority(a), devicePriority(b); pa != pb {
			return pa < pb
		}
		if cmp := strings.Compare(a.DisplayName, b.DisplayName); cmp != 0 {
			return cmp < 0
		}
		return a.DeviceID < b.DeviceID
	})
	return items
}

// devicePriority 对齐 v3 peerPriority：可信可达 0、未可信可达 1、可信 2、其余 3。
func devicePriority(p DeviceItem) int {
	switch {
	case p.Trusted && p.Reachable:
		return 0
	case !p.Trusted && p.Reachable:
		return 1
	case p.Trusted:
		return 2
	default:
		return 3
	}
}

// pairingForPeer 取该设备最高优先级的配对记录（confirmed > pending >
// rejected > 其它），同级取更晚过期者，再按 PairingID 兜底（对齐 v3
// pairingPriority）。
func pairingForPeer(pairings []appruntime.PairingSnapshot, peerID string) (appruntime.PairingSnapshot, bool) {
	var best appruntime.PairingSnapshot
	found := false
	for _, p := range pairings {
		if p.PeerDeviceID != peerID {
			continue
		}
		if !found {
			best, found = p, true
			continue
		}
		switch {
		case pairingPriority(p) != pairingPriority(best):
			if pairingPriority(p) > pairingPriority(best) {
				best = p
			}
		case p.ExpiresAt != best.ExpiresAt:
			if p.ExpiresAt > best.ExpiresAt {
				best = p
			}
		case p.PairingID > best.PairingID:
			best = p
		}
	}
	return best, found
}

func pairingPriority(p appruntime.PairingSnapshot) int {
	switch p.Status {
	case "confirmed":
		return 3
	case "pending":
		return 2
	case "rejected":
		return 1
	default:
		return 0
	}
}

// formatPairingRemaining 把 RFC3339 到期时间格式化为 MM:SS 或「已过期」；
// 空串返回空（对齐 v3 formatPairingRemaining）。
func formatPairingRemaining(expiresAt string, now time.Time) string {
	if expiresAt == "" {
		return ""
	}
	expires, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		return "已过期"
	}
	remaining := int(expires.Sub(now) / time.Second)
	if remaining <= 0 {
		return "已过期"
	}
	return fmt.Sprintf("%02d:%02d", remaining/60, remaining%60)
}

// fingerprintPrefix 取指纹前 8 字符；空指纹显示占位「--------」。
func fingerprintPrefix(fingerprint string) string {
	trimmed := strings.TrimSpace(fingerprint)
	if trimmed == "" {
		return "--------"
	}
	runes := []rune(trimmed)
	if len(runes) > 8 {
		runes = runes[:8]
	}
	return string(runes)
}
