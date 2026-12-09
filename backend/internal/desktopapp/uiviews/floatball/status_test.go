package floatball

import (
	"math"
	"testing"

	appruntime "shareme/backend/internal/app"
)

func TestTransferPriorityAndMaxPercent(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		Conversations: []appruntime.ConversationSnapshot{{ConversationID: "conv-1", UnreadCount: 3}},
		Transfers: []appruntime.TransferSnapshot{
			{TransferID: "t-1", Active: true, ProgressPercent: 41.6},
			{TransferID: "t-2", Active: true, ProgressPercent: 72.2},
			{TransferID: "t-3", Active: false, ProgressPercent: 100},
		},
	}
	got := ResolveStatus(sn)
	if got.Mode != ModeTransfer || got.Percent != 72 || got.UnreadCount != 3 || got.OnlineCount != 0 {
		t.Fatalf("status = %+v, want transfer/72/unread3/online0", got)
	}
}

func TestTransferKeepsUnreadAndOnlineCounts(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		Peers:         []appruntime.PeerSnapshot{{DeviceID: "peer-1", Online: true}},
		Conversations: []appruntime.ConversationSnapshot{{ConversationID: "conv-1", UnreadCount: 2}},
		Transfers:     []appruntime.TransferSnapshot{{TransferID: "t-1", Active: true, ProgressPercent: 50}},
	}
	got := ResolveStatus(sn)
	if got.Mode != ModeTransfer || got.Percent != 50 || got.UnreadCount != 2 || got.OnlineCount != 1 {
		t.Fatalf("status = %+v, want transfer/50/unread2/online1", got)
	}
}

func TestTransferPercentCapsAt99(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		Transfers: []appruntime.TransferSnapshot{{TransferID: "t-1", Active: true, ProgressPercent: 100}},
	}
	if got := ResolveStatus(sn); got.Mode != ModeTransfer || got.Percent != 99 {
		t.Fatalf("status = %+v, want transfer/99", got)
	}
}

func TestTransferPercentFallsBackToBytes(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		Transfers: []appruntime.TransferSnapshot{{
			TransferID: "t-1", Active: true, FileSize: 1000, BytesTransferred: 400,
			ProgressPercent: math.NaN(),
		}},
	}
	if got := ResolveStatus(sn); got.Mode != ModeTransfer || got.Percent != 40 {
		t.Fatalf("status = %+v, want transfer/40", got)
	}
}

func TestUnreadOutranksOnline(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		Peers:         []appruntime.PeerSnapshot{{DeviceID: "peer-1", Online: true}},
		Conversations: []appruntime.ConversationSnapshot{{ConversationID: "conv-1", UnreadCount: 3}},
	}
	got := ResolveStatus(sn)
	if got.Mode != ModeUnread || got.UnreadCount != 3 || got.OnlineCount != 1 {
		t.Fatalf("status = %+v, want unread/3/online1", got)
	}
}

func TestUnreadAccumulatesAcrossConversations(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "conv-1", UnreadCount: 1},
			{ConversationID: "conv-2", UnreadCount: 2},
		},
	}
	got := ResolveStatus(sn)
	if got.Mode != ModeUnread || got.UnreadCount != 3 {
		t.Fatalf("status = %+v, want unread/3", got)
	}
}

func TestReadFallsBackToOnline(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		Peers:         []appruntime.PeerSnapshot{{DeviceID: "peer-1", Online: true}},
		Conversations: []appruntime.ConversationSnapshot{{ConversationID: "conv-1", UnreadCount: 0}},
	}
	got := ResolveStatus(sn)
	if got.Mode != ModeOnline || got.OnlineCount != 1 {
		t.Fatalf("status = %+v, want online/1", got)
	}
}

func TestOfflinePeersGiveIdle(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		Peers: []appruntime.PeerSnapshot{{DeviceID: "peer-1", Online: false}},
	}
	got := ResolveStatus(sn)
	if got.Mode != ModeIdle || got.OnlineCount != 0 {
		t.Fatalf("status = %+v, want idle/0", got)
	}
}
