package desktopapp

import (
	"testing"

	appruntime "shareme/backend/internal/app"
)

func quickSendSnapshot() appruntime.BootstrapSnapshot {
	return appruntime.BootstrapSnapshot{
		Peers: []appruntime.PeerSnapshot{
			{DeviceID: "peer-1", DeviceName: "办公室副机", Pinned: false},
			{DeviceID: "peer-2", DeviceName: "测试笔记本", Pinned: true},
		},
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "conv-a", PeerDeviceID: "peer-1", PeerDeviceName: "办公室副机", UpdatedAt: "2026-04-10T09:00:00Z"},
			{ConversationID: "conv-b", PeerDeviceID: "peer-2", PeerDeviceName: "测试笔记本", UpdatedAt: "2026-04-10T07:00:00Z"},
			{ConversationID: "conv-c", PeerDeviceID: "peer-1", PeerDeviceName: "办公室副机", Name: "项目 A", UpdatedAt: "2026-04-10T08:00:00Z"},
			{ConversationID: "conv-d", PeerDeviceID: "peer-1", PeerDeviceName: "办公室副机", UpdatedAt: "2026-04-10T06:00:00Z"},
		},
	}
}

func TestBuildQuickSendTargetsOrdersPinnedThenRecent(t *testing.T) {
	targets := buildQuickSendTargets(quickSendSnapshot(), 5)

	wantIDs := []string{"conv-b", "conv-a", "conv-c", "conv-d"}
	if len(targets) != len(wantIDs) {
		t.Fatalf("got %d targets, want %d", len(targets), len(wantIDs))
	}
	for index, wantID := range wantIDs {
		if targets[index].ConversationID != wantID {
			t.Fatalf("targets[%d] = %q, want %q", index, targets[index].ConversationID, wantID)
		}
	}
}

func TestBuildQuickSendTargetsLabels(t *testing.T) {
	targets := buildQuickSendTargets(quickSendSnapshot(), 5)
	labels := make(map[string]string, len(targets))
	for _, target := range targets {
		labels[target.ConversationID] = target.Label
	}

	if labels["conv-a"] != "办公室副机" {
		t.Fatalf("conv-a label = %q, want 办公室副机", labels["conv-a"])
	}
	if labels["conv-c"] != "项目 A（办公室副机）" {
		t.Fatalf("conv-c label = %q, want 项目 A（办公室副机）", labels["conv-c"])
	}
}

func TestBuildQuickSendTargetsLimits(t *testing.T) {
	targets := buildQuickSendTargets(quickSendSnapshot(), 2)

	if len(targets) != 2 {
		t.Fatalf("got %d targets, want 2", len(targets))
	}
	if targets[0].ConversationID != "conv-b" || targets[1].ConversationID != "conv-a" {
		t.Fatalf("limited order = [%q, %q], want [conv-b, conv-a]", targets[0].ConversationID, targets[1].ConversationID)
	}
}

func TestBuildQuickSendTargetsEmpty(t *testing.T) {
	if targets := buildQuickSendTargets(appruntime.BootstrapSnapshot{}, 5); len(targets) != 0 {
		t.Fatalf("got %d targets for empty snapshot, want 0", len(targets))
	}
	if targets := buildQuickSendTargets(quickSendSnapshot(), 0); len(targets) != 0 {
		t.Fatalf("got %d targets for zero limit, want 0", len(targets))
	}
}
