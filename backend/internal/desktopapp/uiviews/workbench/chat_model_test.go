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

func TestFileDirectionAndStateLabels(t *testing.T) {
	if got := fileDirectionLabel("incoming"); got != "接收" {
		t.Fatalf("incoming label = %q", got)
	}
	if got := fileDirectionLabel("outgoing"); got != "发送" {
		t.Fatalf("outgoing label = %q", got)
	}
	if got := fileDirectionLabel(""); got != "文件" {
		t.Fatalf("unknown direction label = %q", got)
	}

	cases := map[string]string{
		"preparing":             "准备极速传输",
		"fallback_pending":      "准备回退普通传输",
		"fallback_transferring": "已回退普通传输",
		"receiving":             "接收中",
		"received":              "已接收",
		"done":                  "已完成",
		"sending":               "传输中",
		"sent":                  "已发送",
		"failed":                "传输失败",
		"unknown_state":         "unknown_state",
	}
	for state, want := range cases {
		if got := transferStateLabel(state); got != want {
			t.Fatalf("transferStateLabel(%q) = %q, want %q", state, got, want)
		}
	}
}

func TestInferTransferStateFallbacks(t *testing.T) {
	transfer := &appruntime.TransferSnapshot{State: "sending"}
	if got := inferTransferState(ChatMessage{Kind: "file", Status: "sent", Transfer: transfer}); got != "sending" {
		t.Fatalf("transfer state must win, got %q", got)
	}
	if got := inferTransferState(ChatMessage{Kind: "file", Direction: "incoming", Status: "sent"}); got != "received" {
		t.Fatalf("incoming sent file must map to received, got %q", got)
	}
	if got := inferTransferState(ChatMessage{Kind: "file", Direction: "outgoing", Status: "sent"}); got != "sent" {
		t.Fatalf("outgoing sent file keeps sent, got %q", got)
	}
	if got := inferTransferState(ChatMessage{Kind: "text", Status: "sent"}); got != "sent" {
		t.Fatalf("text message keeps status, got %q", got)
	}
}

func TestHasTransferTelemetry(t *testing.T) {
	if hasTransferTelemetry(nil, "sending") {
		t.Fatalf("nil transfer must have no telemetry")
	}
	empty := &appruntime.TransferSnapshot{State: "sending"}
	if hasTransferTelemetry(empty, "sending") {
		t.Fatalf("in-flight transfer without data must not fake telemetry")
	}
	withBytes := &appruntime.TransferSnapshot{State: "sending", BytesTransferred: 1}
	if !hasTransferTelemetry(withBytes, "sending") {
		t.Fatalf("in-flight transfer with bytes must have telemetry")
	}
	for _, state := range []string{"done", "received", "sent", "failed", "fallback_pending", "fallback_transferring"} {
		if !hasTransferTelemetry(&appruntime.TransferSnapshot{State: state}, state) {
			t.Fatalf("terminal state %q must have telemetry without data", state)
		}
	}
	if hasTransferTelemetry(&appruntime.TransferSnapshot{State: "preparing"}, "preparing") {
		t.Fatalf("preparing without data must not have telemetry")
	}
}

func TestFilePercentComputation(t *testing.T) {
	etaIgnored := &appruntime.TransferSnapshot{FileSize: 1000, BytesTransferred: 500}
	if got := fileRawPercent(etaIgnored); got != 50 {
		t.Fatalf("fallback percent = %v, want 50", got)
	}
	preferProgress := &appruntime.TransferSnapshot{FileSize: 1000, BytesTransferred: 500, ProgressPercent: 42.4}
	if got := fileRawPercent(preferProgress); got != 42.4 {
		t.Fatalf("progress percent must win, got %v", got)
	}
	over := &appruntime.TransferSnapshot{ProgressPercent: 130}
	if got := fileRawPercent(over); got != 100 {
		t.Fatalf("percent clamp = %v, want 100", got)
	}
	negative := &appruntime.TransferSnapshot{ProgressPercent: -5}
	if got := fileRawPercent(negative); got != 0 {
		t.Fatalf("percent floor = %v, want 0", got)
	}
	zeroSize := &appruntime.TransferSnapshot{BytesTransferred: 10, FileSize: 0}
	if got := displayPercent(fileRawPercent(zeroSize), "sending"); got != 0 {
		t.Fatalf("zero size percent = %v, want 0 (no NaN)", got)
	}
	if got := displayPercent(99.6, "sending"); got != 99 {
		t.Fatalf("in-flight display caps at 99, got %d", got)
	}
	if got := displayPercent(100, "done"); got != 100 {
		t.Fatalf("done must display 100, got %d", got)
	}
	if got := displayPercent(49.5, "sending"); got != 50 {
		t.Fatalf("rounding = %d, want 50", got)
	}
}

func TestFormatFileSizeRateAndEta(t *testing.T) {
	sizeCases := map[int64]string{
		0:          "0 B",
		512:        "512 B",
		1024:       "1 KB",
		1536:       "2 KB",
		1048576:    "1 MB",
		1572864:    "2 MB",
		1073741824: "1 GB",
		1610612736: "1.5 GB",
	}
	for size, want := range sizeCases {
		if got := formatFileSize(size); got != want {
			t.Fatalf("formatFileSize(%d) = %q, want %q", size, got, want)
		}
	}

	rateCases := map[float64]string{
		500:     "500 B/s",
		500.5:   "500.5 B/s",
		0.4:     "0.4 B/s",
		2048:    "2 KB/s",
		1572864: "2 MB/s",
	}
	for rate, want := range rateCases {
		if got := formatRate(rate); got != want {
			t.Fatalf("formatRate(%v) = %q, want %q", rate, got, want)
		}
	}

	seconds := func(v int64) *int64 { return &v }
	if got := formatEta(nil, "sending"); got != "" {
		t.Fatalf("nil eta = %q, want empty", got)
	}
	zero := int64(0)
	if got := formatEta(&zero, "sending"); got != "" {
		t.Fatalf("zero eta = %q, want empty", got)
	}
	for _, state := range []string{"done", "failed", "received", "sent", "fallback_pending", "fallback_transferring"} {
		if got := formatEta(seconds(30), state); got != "" {
			t.Fatalf("terminal state %q must hide eta, got %q", state, got)
		}
	}
	etaCases := map[int64]string{
		5:   "预计 5 秒",
		90:  "预计 1 分 30 秒",
		120: "预计 2 分钟",
	}
	for value, want := range etaCases {
		if got := formatEta(seconds(value), "sending"); got != want {
			t.Fatalf("formatEta(%d) = %q, want %q", value, got, want)
		}
	}
}

func TestBuildChatMessagesAttachesTransfers(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		Messages: []appruntime.MessageSnapshot{
			{MessageID: "f1", ConversationID: "c1", Kind: "file", Direction: "outgoing", Body: "a.bin", Status: "sent"},
			{MessageID: "f2", ConversationID: "c1", Kind: "file", Direction: "incoming", Body: "b.bin", Status: "sent"},
		},
		Transfers: []appruntime.TransferSnapshot{
			{TransferID: "t1", MessageID: "f1", State: "done", FileSize: 10, BytesTransferred: 10},
		},
	}
	messages := BuildChatMessages(sn, "c1", nil)
	if len(messages) != 2 {
		t.Fatalf("messages = %d", len(messages))
	}
	if messages[0].Transfer == nil || messages[0].Transfer.TransferID != "t1" {
		t.Fatalf("f1 transfer not attached: %+v", messages[0].Transfer)
	}
	if messages[1].Transfer != nil {
		t.Fatalf("f2 must have no transfer")
	}
}

func TestFindUnreadDividerIndex(t *testing.T) {
	messages := []ChatMessage{
		{MessageID: "m1", Direction: "incoming", CreatedAt: "2026-04-10T07:00:00Z"},
		{MessageID: "m2", Direction: "outgoing", CreatedAt: "2026-04-10T07:10:00Z"},
		{MessageID: "m3", Direction: "incoming", CreatedAt: "2026-04-10T07:20:00Z"},
		{MessageID: "m4", Direction: "incoming", CreatedAt: "2026-04-10T07:30:00Z"},
	}

	if got := findUnreadDividerIndex(messages, ""); got != -1 {
		t.Fatalf("empty boundary index = %d, want -1", got)
	}
	if got := findUnreadDividerIndex(messages, "not-a-time"); got != -1 {
		t.Fatalf("invalid boundary index = %d, want -1", got)
	}
	// boundary 07:05：首条晚于边界的 incoming 是 m3（m2 为 outgoing 跳过）
	if got := findUnreadDividerIndex(messages, "2026-04-10T07:05:00Z"); got != 2 {
		t.Fatalf("boundary before m3 index = %d, want 2", got)
	}
	// boundary 恰好等于 m3 时间：严格大于才命中 m4
	if got := findUnreadDividerIndex(messages, "2026-04-10T07:20:00Z"); got != 3 {
		t.Fatalf("equal-boundary index = %d, want 3 (strictly after)", got)
	}
	if got := findUnreadDividerIndex(messages, "2026-04-10T08:00:00Z"); got != -1 {
		t.Fatalf("boundary after all index = %d, want -1", got)
	}

	withBadTime := append([]ChatMessage{}, messages...)
	withBadTime[2].CreatedAt = "bad-time"
	if got := findUnreadDividerIndex(withBadTime, "2026-04-10T07:05:00Z"); got != 3 {
		t.Fatalf("invalid createdAt must be skipped, index = %d, want 3", got)
	}
	if got := findUnreadDividerIndex(nil, "2026-04-10T07:05:00Z"); got != -1 {
		t.Fatalf("empty list index = %d, want -1", got)
	}
}

func TestNewMessageCount(t *testing.T) {
	// tailIndex 为贴底时最后一条消息在完整列表中的索引（ID 基线语义），
	// 加载更早历史只会移动该索引而不会增大计数。
	cases := []struct {
		total, tailIndex, want int
	}{
		{0, 0, 0},
		{5, 4, 0},
		{6, 4, 1},
		{10, 2, 7},
		{5, 5, 0},
		{5, 9, 0},
		{5, -1, 0},
		{-1, -1, 0},
	}
	for _, c := range cases {
		if got := newMessageCount(c.total, c.tailIndex); got != c.want {
			t.Fatalf("newMessageCount(%d,%d) = %d, want %d", c.total, c.tailIndex, got, c.want)
		}
	}
}

func TestChatListRowIndex(t *testing.T) {
	cases := []struct {
		messageIdx, dividerIdx, want int
	}{
		{-1, 2, -1},
		{0, -1, 0},
		{3, -1, 3},
		{0, 2, 0},
		{2, 2, 3},
		{5, 2, 6},
	}
	for _, c := range cases {
		if got := chatListRowIndex(c.messageIdx, c.dividerIdx); got != c.want {
			t.Fatalf("chatListRowIndex(%d,%d) = %d, want %d", c.messageIdx, c.dividerIdx, got, c.want)
		}
	}
}

func TestSearchHitDirectionLabelAndIndex(t *testing.T) {
	if got := searchHitDirectionLabel("outgoing"); got != "我发出" {
		t.Fatalf("outgoing label = %q", got)
	}
	if got := searchHitDirectionLabel("incoming"); got != "收到" {
		t.Fatalf("incoming label = %q", got)
	}
	messages := []ChatMessage{{MessageID: "m1"}, {MessageID: "m2"}}
	if got := findChatMessageIndex(messages, "m2"); got != 1 {
		t.Fatalf("index = %d, want 1", got)
	}
	if got := findChatMessageIndex(messages, "missing"); got != -1 {
		t.Fatalf("missing index = %d, want -1", got)
	}
}
