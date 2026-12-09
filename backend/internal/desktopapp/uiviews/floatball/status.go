package floatball

import (
	"math"

	appruntime "shareme/backend/internal/app"
)

const (
	ModeIdle     = "idle"
	ModeOnline   = "online"
	ModeUnread   = "unread"
	ModeTransfer = "transfer"
)

// Status 是浮球的状态与计数，语义对齐 frontend/public/floatball-status.js。
type Status struct {
	Mode        string
	Percent     int
	UnreadCount int
	OnlineCount int
}

// ResolveStatus 按 transfer > unread > online > idle 的优先级推导浮球状态。
func ResolveStatus(sn appruntime.BootstrapSnapshot) Status {
	status := Status{Mode: ModeIdle}
	for _, peer := range sn.Peers {
		if peer.Online {
			status.OnlineCount++
		}
	}
	for _, conversation := range sn.Conversations {
		if conversation.UnreadCount > 0 {
			status.UnreadCount += conversation.UnreadCount
		}
	}

	percent := 0.0
	hasActiveTransfer := false
	for _, transfer := range sn.Transfers {
		if !transfer.Active {
			continue
		}
		hasActiveTransfer = true
		if current := transferPercent(transfer); current > percent {
			percent = current
		}
	}
	if hasActiveTransfer {
		status.Mode = ModeTransfer
		status.Percent = int(math.Min(99, math.Round(percent)))
		return status
	}
	if status.UnreadCount > 0 {
		status.Mode = ModeUnread
		return status
	}
	if status.OnlineCount > 0 {
		status.Mode = ModeOnline
	}
	return status
}

func transferPercent(transfer appruntime.TransferSnapshot) float64 {
	if !math.IsNaN(transfer.ProgressPercent) && !math.IsInf(transfer.ProgressPercent, 0) {
		return transfer.ProgressPercent
	}
	if transfer.FileSize > 0 {
		return float64(transfer.BytesTransferred) / float64(transfer.FileSize) * 100
	}
	return 0
}
