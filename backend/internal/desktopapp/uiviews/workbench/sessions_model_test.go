package workbench

import (
	"testing"
	"time"

	appruntime "shareme/backend/internal/app"
)

func peerPtr(peer appruntime.PeerSnapshot) *appruntime.PeerSnapshot { return &peer }

func TestBuildSessionItemsSorting(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		Peers: []appruntime.PeerSnapshot{
			{DeviceID: "d-pin", DeviceName: "Pinned", Pinned: true},
			{DeviceID: "d-a", DeviceName: "A"},
			{DeviceID: "d-b", DeviceName: "B"},
		},
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "conv-a", PeerDeviceID: "d-a", UpdatedAt: "2026-04-10T08:00:00Z"},
			{ConversationID: "conv-pin", PeerDeviceID: "d-pin", UpdatedAt: "2026-04-01T08:00:00Z"},
			{ConversationID: "conv-b", PeerDeviceID: "d-b", UpdatedAt: "2026-04-12T08:00:00Z"},
		},
		Messages: []appruntime.MessageSnapshot{
			{MessageID: "m1", ConversationID: "conv-b", Kind: "text", Body: "older", CreatedAt: "2026-04-10T09:00:00Z"},
			{MessageID: "m2", ConversationID: "conv-b", Kind: "text", Body: "newer", CreatedAt: "2026-04-10T09:00:00.1Z"},
			{MessageID: "m3", ConversationID: "conv-a", Kind: "text", Body: "a-last", CreatedAt: "2026-04-11T09:00:00Z"},
		},
	}

	items := BuildSessionItems(sn)
	got := []string{items[0].ConversationID, items[1].ConversationID, items[2].ConversationID}
	// 置顶优先；conv-a 最新消息 04-11 晚于 conv-b 的 04-10（raw 排序按解析时间）
	if got[0] != "conv-pin" || got[1] != "conv-a" || got[2] != "conv-b" {
		t.Fatalf("order = %v, want [conv-pin conv-a conv-b]", got)
	}
	if items[2].LastMessagePreview != "newer" {
		t.Fatalf("latest message preview = %q, want newer", items[2].LastMessagePreview)
	}
	if items[0].LastMessagePreview != "" {
		t.Fatalf("pinned conversation without messages must have empty preview")
	}

	// 无消息时按 updatedAt 降序
	sn.Messages = nil
	sn.Conversations = []appruntime.ConversationSnapshot{
		{ConversationID: "conv-old", PeerDeviceID: "d-a", UpdatedAt: "2026-04-01T00:00:00Z"},
		{ConversationID: "conv-new", PeerDeviceID: "d-b", UpdatedAt: "2026-04-05T00:00:00Z"},
	}
	items = BuildSessionItems(sn)
	if items[0].ConversationID != "conv-new" || items[1].ConversationID != "conv-old" {
		t.Fatalf("updatedAt fallback order = %+v", items)
	}

	// 完全相同回退 conversationId 升序
	sn.Conversations = []appruntime.ConversationSnapshot{
		{ConversationID: "conv-z", PeerDeviceID: "d-a", UpdatedAt: "2026-04-05T00:00:00Z"},
		{ConversationID: "conv-y", PeerDeviceID: "d-b", UpdatedAt: "2026-04-05T00:00:00Z"},
	}
	items = BuildSessionItems(sn)
	if items[0].ConversationID != "conv-y" || items[1].ConversationID != "conv-z" {
		t.Fatalf("conversationId tiebreak order = %+v", items)
	}
}

func TestSessionPreviewTable(t *testing.T) {
	cases := []struct {
		name string
		item SessionItem
		want string
	}{
		{"incoming file", SessionItem{LastMessagePreview: "收到一个文件"}, "收到一个文件"},
		{"text body", SessionItem{LastMessagePreview: "hello"}, "hello"},
		{"named conversation", SessionItem{Name: "项目 A", PeerDeviceName: "办公室副机"}, "与 办公室副机 的会话"},
		{"no peer", SessionItem{PeerDeviceName: "未知"}, "会话"},
		{"unreachable", SessionItem{Peer: peerPtr(appruntime.PeerSnapshot{Trusted: true, Reachable: false})}, "设备暂时无法直连"},
		{"online", SessionItem{Peer: peerPtr(appruntime.PeerSnapshot{Trusted: true, Reachable: true, Online: true})}, "已配对，可立即发送"},
		{"offline reachable", SessionItem{Peer: peerPtr(appruntime.PeerSnapshot{Trusted: true, Reachable: true})}, "已配对，可继续直连"},
	}
	for _, tc := range cases {
		if got := SessionPreview(tc.item); got != tc.want {
			t.Fatalf("%s: preview = %q, want %q", tc.name, got, tc.want)
		}
	}

	fileCases := []struct {
		direction, want string
	}{
		{"incoming", "收到一个文件"},
		{"outgoing", "发送了一个文件"},
	}
	for _, tc := range fileCases {
		got := messagePreview(appruntime.MessageSnapshot{Kind: "file", Direction: tc.direction})
		if got != tc.want {
			t.Fatalf("file preview(%s) = %q, want %q", tc.direction, got, tc.want)
		}
	}
}

func TestSessionLabelPriority(t *testing.T) {
	cases := []struct {
		name string
		item SessionItem
		want string
	}{
		{"name wins", SessionItem{Name: " 项目 A ", Peer: peerPtr(appruntime.PeerSnapshot{RemarkName: "备注", DeviceName: "设备"}), PeerDeviceName: "回退"}, "项目 A"},
		{"remark second", SessionItem{Name: "  ", Peer: peerPtr(appruntime.PeerSnapshot{RemarkName: " 备注 ", DeviceName: "设备"}), PeerDeviceName: "回退"}, "备注"},
		{"device name third", SessionItem{Peer: peerPtr(appruntime.PeerSnapshot{DeviceName: "设备"}), PeerDeviceName: "回退"}, "设备"},
		{"peer device name fallback", SessionItem{PeerDeviceName: "回退"}, "回退"},
	}
	for _, tc := range cases {
		if got := SessionLabel(tc.item); got != tc.want {
			t.Fatalf("%s: label = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFormatSessionTime(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*3600)
	now := time.Date(2026, 4, 10, 12, 0, 0, 0, zone)

	cases := []struct {
		name, value, want string
	}{
		{"same day", "2026-04-10T09:05:00+08:00", "09:05"},
		{"cross day", "2026-04-09T23:00:00+08:00", "04-09"},
		{"fractional utc same local day", "2026-04-10T08:00:00.1Z", "16:00"},
		{"invalid", "not-a-time", ""},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		if got := FormatSessionTime(tc.value, now); got != tc.want {
			t.Fatalf("%s: FormatSessionTime(%q) = %q, want %q", tc.name, tc.value, got, tc.want)
		}
	}
}

func TestSessionStatusTone(t *testing.T) {
	cases := []struct {
		name string
		peer *appruntime.PeerSnapshot
		want int
	}{
		{"nil", nil, StatusToneNeutral},
		{"trusted reachable", peerPtr(appruntime.PeerSnapshot{Trusted: true, Reachable: true}), StatusToneOK},
		{"untrusted reachable", peerPtr(appruntime.PeerSnapshot{Reachable: true}), StatusToneWarn},
		{"trusted unreachable", peerPtr(appruntime.PeerSnapshot{Trusted: true}), StatusToneNeutral},
	}
	for _, tc := range cases {
		if got := SessionStatusTone(tc.peer); got != tc.want {
			t.Fatalf("%s: tone = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestLatestMessageTieBreaksByMessageID(t *testing.T) {
	latest := latestMessageByConversation([]appruntime.MessageSnapshot{
		{MessageID: "m-a", ConversationID: "c1", CreatedAt: "2026-04-10T08:00:00Z", Body: "a"},
		{MessageID: "m-b", ConversationID: "c1", CreatedAt: "2026-04-10T08:00:00Z", Body: "b"},
	})
	if got := latest["c1"].MessageID; got != "m-b" {
		t.Fatalf("tie must pick greater messageId, got %q", got)
	}
}
