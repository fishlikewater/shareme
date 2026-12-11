package workbench

import (
	"errors"
	"testing"
	"time"

	appruntime "shareme/backend/internal/app"
)

func TestChatSearchPanelFlow(t *testing.T) {
	tester, _ := setupChat(t)

	if tester.HasText("聊天（文本/文件/搜索/管理/重命名）") {
		t.Fatalf("dev placeholder must be removed, texts=%q", tester.Texts())
	}

	type searchCall struct{ conv, query string }
	searched := make(chan searchCall, 2)
	var gotHit appruntime.MessageSearchHitSnapshot
	SetHooks(Hooks{
		OnSearchText: func(conv, query string) { searched <- searchCall{conv, query} },
		OnSelectSearchHit: func(hit appruntime.MessageSearchHitSnapshot) {
			gotHit = hit
		},
	})
	defer SetHooks(Hooks{})

	if err := tester.Click("搜索"); err != nil {
		t.Fatalf("click search toggle: %v", err)
	}
	if err := tester.Focus("搜索当前会话的消息"); err != nil {
		t.Fatalf("search input not focusable: %v", err)
	}
	tester.Type("25")
	tester.Frame()

	select {
	case call := <-searched:
		if call.conv != "conv-a" || call.query != "25" {
			t.Fatalf("OnSearchText = %+v", call)
		}
	case <-time.After(time.Second):
		t.Fatalf("search hook not called, texts=%q", tester.Texts())
	}
	if !tester.HasText("正在搜索…") {
		t.Fatalf("searching status missing, texts=%q", tester.Texts())
	}

	createdAt := time.Now().Add(-30 * time.Minute).Format(time.RFC3339)
	hit := appruntime.MessageSearchHitSnapshot{
		Message: appruntime.MessageSnapshot{
			MessageID: "search-hit-1", ConversationID: "conv-a", Direction: "incoming",
			Kind: "text", Body: "命中结果正文", Status: "sent", CreatedAt: createdAt,
		},
		Cursor: "cur-hit",
	}
	NotifySearchResult("conv-a", "25", []appruntime.MessageSearchHitSnapshot{hit}, nil)
	tester.Frame()
	if !tester.HasText("命中结果正文") {
		t.Fatalf("hit body missing, texts=%q", tester.Texts())
	}
	meta := searchHitDirectionLabel("incoming") + " · " + FormatChatTime(createdAt)
	if !hasExactText(tester, meta) {
		t.Fatalf("hit meta %q missing, texts=%q", meta, tester.Texts())
	}
	if err := tester.Click("命中结果正文"); err != nil {
		t.Fatalf("click hit: %v", err)
	}
	if gotHit.Message.MessageID != "search-hit-1" || gotHit.Cursor != "cur-hit" {
		t.Fatalf("OnSelectSearchHit = %+v", gotHit)
	}

	NotifySearchResult("conv-a", "25", nil, nil)
	tester.Frame()
	if !tester.HasText("未找到匹配消息") {
		t.Fatalf("empty result status missing, texts=%q", tester.Texts())
	}

	NotifySearchResult("conv-a", "25", nil, errors.New("boom"))
	tester.Frame()
	if !tester.HasText("搜索失败") {
		t.Fatalf("error status missing, texts=%q", tester.Texts())
	}

	// 串会话结果忽略（保持失败状态与无结果列表）
	NotifySearchResult("conv-b", "25", []appruntime.MessageSearchHitSnapshot{hit}, nil)
	tester.Frame()
	if tester.HasText("命中结果正文") || !tester.HasText("搜索失败") {
		t.Fatalf("foreign conversation result must be ignored, texts=%q", tester.Texts())
	}

	if err := tester.Click("关闭搜索"); err != nil {
		t.Fatalf("click close search: %v", err)
	}
	tester.Frame()
	if err := tester.Focus("搜索当前会话的消息"); err == nil {
		t.Fatalf("search panel must hide after close")
	}
	if SearchOpenSignal().Get() || SearchQuerySignal().Get() != "" || SearchStatusSignal().Get() != "idle" {
		t.Fatalf("close must reset search state: open=%v query=%q status=%q",
			SearchOpenSignal().Get(), SearchQuerySignal().Get(), SearchStatusSignal().Get())
	}
}

func TestChatSearchPanelTrailingSpaceQueryApplied(t *testing.T) {
	tester, _ := setupChat(t)

	var gotQuery string
	SetHooks(Hooks{OnSearchText: func(_, query string) { gotQuery = query }})
	defer SetHooks(Hooks{})

	if err := tester.Click("搜索"); err != nil {
		t.Fatalf("click search toggle: %v", err)
	}
	if err := tester.Focus("搜索当前会话的消息"); err != nil {
		t.Fatalf("search input not focusable: %v", err)
	}
	tester.Type("15 ")
	tester.Frame()
	if gotQuery != "15" {
		t.Fatalf("OnSearchText query = %q, want trimmed 15", gotQuery)
	}

	hit := appruntime.MessageSearchHitSnapshot{
		Message: appruntime.MessageSnapshot{
			MessageID: "search-hit-space", ConversationID: "conv-a", Direction: "incoming",
			Kind: "text", Body: "空格命中正文", Status: "sent", CreatedAt: time.Now().Format(time.RFC3339),
		},
		Cursor: "cur-space",
	}
	// 壳侧回传的是 trim 后的查询，原始输入含尾空格时结果不能被丢弃。
	NotifySearchResult("conv-a", "15", []appruntime.MessageSearchHitSnapshot{hit}, nil)
	tester.Frame()
	if !tester.HasText("空格命中正文") {
		t.Fatalf("trimmed query result dropped, texts=%q", tester.Texts())
	}
}

func TestChatSearchResetOnConversationSwitch(t *testing.T) {
	tester, _ := setupChat(t)

	if err := tester.Click("搜索"); err != nil {
		t.Fatalf("click search toggle: %v", err)
	}
	if err := tester.Focus("搜索当前会话的消息"); err != nil {
		t.Fatalf("search input not focusable: %v", err)
	}
	tester.Type("15")
	tester.Frame()
	hit := appruntime.MessageSearchHitSnapshot{
		Message: appruntime.MessageSnapshot{
			MessageID: "search-hit-switch", ConversationID: "conv-a", Direction: "incoming",
			Kind: "text", Body: "切换前的命中", Status: "sent", CreatedAt: time.Now().Format(time.RFC3339),
		},
		Cursor: "cur-switch",
	}
	NotifySearchResult("conv-a", "15", []appruntime.MessageSearchHitSnapshot{hit}, nil)
	tester.Frame()
	if !tester.HasText("切换前的命中") {
		t.Fatalf("precondition hit missing, texts=%q", tester.Texts())
	}

	selectSessionByID("conv-b")
	tester.Frame()
	if tester.HasText("切换前的命中") {
		t.Fatalf("hits from previous conversation leaked, texts=%q", tester.Texts())
	}
	if tester.HasText("搜索当前会话的消息") || tester.HasText("未找到匹配消息") {
		t.Fatalf("search panel must switch to closed idle state, texts=%q", tester.Texts())
	}
}
