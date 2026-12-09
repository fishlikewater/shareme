package workbench

import (
	"testing"
	"time"

	appruntime "shareme/backend/internal/app"
)

func chatMsg(id, conv, direction, body, createdAt string) appruntime.MessageSnapshot {
	return appruntime.MessageSnapshot{
		MessageID: id, ConversationID: conv, Direction: direction, Kind: "text",
		Body: body, Status: "sent", CreatedAt: createdAt,
	}
}

func TestBuildChatMessagesMergeAndOrder(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		Messages: []appruntime.MessageSnapshot{
			chatMsg("m3", "c1", "outgoing", "third", "2026-04-10T09:00:00Z"),
			chatMsg("m9", "c2", "incoming", "other-conv", "2026-04-10T09:00:00Z"),
			chatMsg("m2", "c1", "incoming", "second", "2026-04-10T08:30:00Z"),
		},
	}
	older := []appruntime.MessageSnapshot{
		chatMsg("m1", "c1", "incoming", "first", "2026-04-10T08:00:00Z"),
		chatMsg("m2", "c1", "incoming", "second-stale", "2026-04-10T08:30:00Z"),
	}

	got := BuildChatMessages(sn, "c1", older)
	if len(got) != 3 {
		t.Fatalf("messages = %d, want 3", len(got))
	}
	wantOrder := []string{"m1", "m2", "m3"}
	for i, want := range wantOrder {
		if got[i].MessageID != want {
			t.Fatalf("order[%d] = %s, want %s", i, got[i].MessageID, want)
		}
	}
	if got[1].Body != "second" {
		t.Fatalf("snapshot must win over older duplicate: %q", got[1].Body)
	}
	if len(BuildChatMessages(sn, "", older)) != 0 {
		t.Fatalf("empty conversation must yield no messages")
	}
	if got := BuildChatMessages(appruntime.BootstrapSnapshot{}, "c9", older); len(got) != 0 {
		t.Fatalf("older of other conversations must be filtered, got %d", len(got))
	}
}

func TestBuildChatMessagesTieBreakByMessageID(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{Messages: []appruntime.MessageSnapshot{
		chatMsg("m-b", "c1", "incoming", "b", "2026-04-10T08:00:00Z"),
		chatMsg("m-a", "c1", "incoming", "a", "2026-04-10T08:00:00Z"),
	}}
	got := BuildChatMessages(sn, "c1", nil)
	if got[0].MessageID != "m-a" || got[1].MessageID != "m-b" {
		t.Fatalf("tie order = %s,%s", got[0].MessageID, got[1].MessageID)
	}
}

func TestChatListStatusPriority(t *testing.T) {
	cases := []struct {
		name             string
		hasMore, loading bool
		errMsg           string
		count            int
		want             string
	}{
		{"loading first", true, true, "旧错误", 3, "正在加载更早消息..."},
		{"error second", false, false, "加载历史消息失败", 3, "加载历史消息失败"},
		{"hasMore", true, false, "", 3, "继续上滑可加载更早消息"},
		{"all loaded", false, false, "", 3, "已显示全部历史消息"},
		{"empty", false, false, "", 0, ""},
	}
	for _, tc := range cases {
		if got := chatListStatus(tc.hasMore, tc.loading, tc.errMsg, tc.count); got != tc.want {
			t.Fatalf("%s: status = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFormatChatTimeAndState(t *testing.T) {
	local := time.Date(2026, 4, 10, 8, 0, 0, 0, time.Local)
	if got := FormatChatTime(local.Format(time.RFC3339)); got != "04-10 08:00" {
		t.Fatalf("time = %q, want 04-10 08:00", got)
	}
	if got := FormatChatTime("not-a-time"); got != "not-a-time" {
		t.Fatalf("invalid time must pass through, got %q", got)
	}
	stateCases := map[string]string{"sent": "已发送", "sending": "发送中", "failed": "failed"}
	for status, want := range stateCases {
		if got := formatMessageState(status); got != want {
			t.Fatalf("state(%s) = %q, want %q", status, got, want)
		}
	}
	if got := chatMessageLabel(ChatMessage{Kind: "file", Body: "a.zip"}); got != "[文件] a.zip" {
		t.Fatalf("file label = %q", got)
	}
	if got := chatMessageLabel(ChatMessage{Kind: "text", Body: "hi"}); got != "hi" {
		t.Fatalf("text label = %q", got)
	}
}
