package workbench

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
)

func deviceSnapshot() appruntime.BootstrapSnapshot {
	now := time.Now().Format(time.RFC3339)
	return appruntime.BootstrapSnapshot{
		LocalDeviceName: "本机",
		Peers: []appruntime.PeerSnapshot{
			{DeviceID: "peer-1", DeviceName: "办公室副机", Trusted: true, Reachable: true, Online: true},
			{DeviceID: "peer-2", DeviceName: "会议室电脑", Trusted: false, Reachable: true},
			{DeviceID: "peer-3", DeviceName: "老板", RemarkName: "老板", Trusted: true, Pinned: true, Reachable: false},
		},
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "conv-a", PeerDeviceID: "peer-1", PeerDeviceName: "办公室副机", Name: "项目 A", UpdatedAt: now},
			{ConversationID: "conv-b", PeerDeviceID: "peer-3", PeerDeviceName: "老板", Name: "项目 B", UpdatedAt: now},
		},
	}
}

func setupDevices(t *testing.T) *ui.Tester {
	t.Helper()
	resetWorkbench(t, deviceSnapshot())
	SetActiveView(ViewDevices)
	tester := ui.NewTester(View, 1360, 900)
	t.Cleanup(tester.Close)
	return tester
}

func TestDevicesPanelListsTrustedWithBadges(t *testing.T) {
	tester := setupDevices(t)

	for _, text := range []string{"设备", "已配对 2 台", "1 个会话", "可连接", "连接受限", "置顶"} {
		if !tester.HasText(text) {
			t.Fatalf("devices sidebar text %q missing, texts=%q", text, tester.Texts())
		}
	}
	if tester.HasText("会议室电脑") {
		t.Fatalf("untrusted device must not show in devices list, texts=%q", tester.Texts())
	}
	// 置顶设备排最前并自动选中（主区标题为「老板」）。
	if !tester.HasText("已配对设备") || !tester.HasText("设备当前离线，历史会话仍可查看。") {
		t.Fatalf("pinned device must auto-select in workspace, texts=%q", tester.Texts())
	}

	// 点击另一行切换选中：主区显示在线文案与备注/置顶操作。
	if err := tester.Click("办公室副机，已配对，1 个会话"); err != nil {
		t.Fatalf("click device row: %v", err)
	}
	tester.Frame()
	if activeDeviceID.Get() != "peer-1" {
		t.Fatalf("active device = %q, want peer-1", activeDeviceID.Get())
	}
	if !tester.HasText("设备在线，可随时开启新会话。") || !tester.HasText("项目 A") {
		t.Fatalf("workspace must switch to peer-1, texts=%q", tester.Texts())
	}
}

func TestDeviceRowMenuOpensActions(t *testing.T) {
	tester := setupDevices(t)

	rowBefore, ok := tester.Find("办公室副机")
	if !ok {
		t.Fatalf("device row rect missing, texts=%q", tester.Texts())
	}
	// 真实右键驱动行持久浮层菜单：菜单项在指针处弹出，而不是行内按钮。
	rightClickLabel(t, tester, "办公室副机")
	for _, label := range []string{"备注", "置顶", "删除设备"} {
		if !hasExactText(tester, label) {
			t.Fatalf("device menu item %q missing, texts=%q", label, tester.Texts())
		}
	}
	// 「备注」与主区操作按钮同文，几何断言用菜单内唯一的「删除设备」。
	assertFloatingMenuGeometry(t, tester, "删除设备")
	panel, ok := tester.Find("上下文菜单")
	if !ok {
		t.Fatalf("persistent context menu panel missing, texts=%q", tester.Texts())
	}
	// 浮层面板在指针（被点击行带）处弹出；行内展开会把菜单推到行下方。
	if panel.Y < rowBefore.Y-8 || panel.Y > rowBefore.Y+rowBefore.H+8 {
		t.Fatalf("menu panel Y = %.1f not at clicked row band %.1f..%.1f", panel.Y, rowBefore.Y, rowBefore.Y+rowBefore.H)
	}
	assertRowStable(t, tester, "办公室副机", rowBefore)

	// 删除设备项直接打开确认框，目标为行内设备。
	if err := tester.Click("删除设备"); err != nil {
		t.Fatalf("click delete device: %v", err)
	}
	tester.Frame()
	if deletePeerTargetID.Get() != "peer-1" || !deletePeerConfirmOpen.Get() {
		t.Fatalf("delete device confirm = (%v,%q), want open peer-1",
			deletePeerConfirmOpen.Get(), deletePeerTargetID.Get())
	}
	deletePeerConfirmOpen.Set(false)

	// 置顶项按行内快照调用 hook（peer-1 未置顶 -> pinned=true）；
	// 「置顶」文本同时出现在行内徽标，直接调用菜单动作函数避免标签歧义。
	var pinnedCall []any
	SetHooks(Hooks{OnSetPeerPinned: func(deviceID string, pinned bool) {
		pinnedCall = append(pinnedCall, deviceID, pinned)
	}})
	defer SetHooks(Hooks{})
	togglePeerPinned(DeviceItem{DeviceID: "peer-1", DisplayName: "办公室副机"})
	if len(pinnedCall) != 2 || pinnedCall[0] != "peer-1" || pinnedCall[1] != true {
		t.Fatalf("OnSetPeerPinned = %v, want [peer-1 true]", pinnedCall)
	}

	// 备注项按行内设备打开对话框，目标与选中解耦。
	openPeerRenameForDevice("peer-1")
	tester.Frame()
	if !peerRenameOpen.Get() || peerRenameTargetID.Get() != "peer-1" {
		t.Fatalf("remark dialog = (%v,%q), want open peer-1", peerRenameOpen.Get(), peerRenameTargetID.Get())
	}
	peerRenameOpen.Set(false)
}

func TestDeviceWorkspaceActionsAndSessions(t *testing.T) {
	tester := setupDevices(t)

	// 会话卡片与跳转
	if !tester.HasText("该设备的会话") || !tester.HasText("新建会话") {
		t.Fatalf("sessions card missing, texts=%q", tester.Texts())
	}
	if err := tester.Click("打开会话 项目 B"); err != nil {
		t.Fatalf("click session row: %v", err)
	}
	tester.Frame()
	if activeView.Get() != ViewSessions || selectedConversationID.Get() != "conv-b" {
		t.Fatalf("session click must open conversation, view=%v selected=%q", activeView.Get(), selectedConversationID.Get())
	}
}

func TestDeviceWorkspaceCreateConversationAndPinHooks(t *testing.T) {
	tester := setupDevices(t)

	var createdFor string
	var pinnedCall []any
	SetHooks(Hooks{
		OnCreateConversationForPeer: func(peerDeviceID string) { createdFor = peerDeviceID },
		OnSetPeerPinned: func(deviceID string, pinned bool) {
			pinnedCall = []any{deviceID, pinned}
		},
	})
	defer SetHooks(Hooks{})

	if err := tester.Click("新建会话"); err != nil {
		t.Fatalf("click new conversation: %v", err)
	}
	if createdFor != "peer-3" {
		t.Fatalf("OnCreateConversationForPeer = %q, want peer-3", createdFor)
	}

	// peer-3 已置顶 → 按钮显示「取消置顶」，点击回调 pinned=false。
	if !tester.HasText("取消置顶") {
		t.Fatalf("pinned device must show unpin action, texts=%q", tester.Texts())
	}
	if err := tester.Click("取消置顶"); err != nil {
		t.Fatalf("click unpin: %v", err)
	}
	if len(pinnedCall) != 2 || pinnedCall[0] != "peer-3" || pinnedCall[1] != false {
		t.Fatalf("OnSetPeerPinned = %v, want [peer-3 false]", pinnedCall)
	}

	// 结果为失败时显示错误行
	NotifySetPeerPinnedResult("peer-3", appruntime.PeerSnapshot{}, errors.New("down"))
	tester.Frame()
	if !tester.HasText("置顶操作失败") {
		t.Fatalf("pin failure must show error, texts=%q", tester.Texts())
	}

	// 成功回写设备快照（置顶取消）
	NotifySetPeerPinnedResult("peer-3", appruntime.PeerSnapshot{
		DeviceID: "peer-3", DeviceName: "老板", RemarkName: "老板", Trusted: true, Reachable: false,
	}, nil)
	tester.Frame()
	if !tester.HasText("置顶") || tester.HasText("取消置顶") {
		t.Fatalf("pin state must update after result, texts=%q", tester.Texts())
	}
}

func TestAddPeerFormValidationAndSubmit(t *testing.T) {
	resetWorkbench(t, deviceSnapshot())
	SetActiveView(ViewAdd)
	tester := ui.NewTester(View, 1360, 900)
	t.Cleanup(tester.Close)

	var addresses []string
	SetHooks(Hooks{OnAddPeerByAddress: func(address string) { addresses = append(addresses, address) }})
	defer SetHooks(Hooks{})

	for _, text := range []string{"添加", "待配对 1 台", "会议室电脑，待配对，可建立信任", "点击开始配对", "广播无法覆盖时，可直接输入对方的 IP 和端口。"} {
		if !tester.HasText(text) {
			// Label 文本可能不是独立 Text 节点，用 Find 兜底。
			if _, ok := tester.Find(text); !ok {
				t.Fatalf("add panel content %q missing, texts=%q", text, tester.Texts())
			}
		}
	}

	// 空地址不触发命令并提示
	if err := tester.Click("添加设备"); err != nil {
		t.Fatalf("click add button: %v", err)
	}
	tester.Frame()
	if len(addresses) != 0 {
		t.Fatalf("empty address must not submit, got %v", addresses)
	}
	if !tester.HasText("请输入 IP 或 IP:端口") {
		t.Fatalf("empty address error missing, texts=%q", tester.Texts())
	}

	// 提交 trim 后地址并进入 busy
	addAddressDraft.Set(" 192.168.1.30:19090 ")
	if err := tester.Click("添加设备"); err != nil {
		t.Fatalf("click add button: %v", err)
	}
	if len(addresses) != 1 || addresses[0] != "192.168.1.30:19090" {
		t.Fatalf("addresses = %v, want trimmed address", addresses)
	}
	if !addBusy.Get() || !tester.HasText("添加中…") {
		t.Fatalf("add must be busy after submit, texts=%q", tester.Texts())
	}

	// 成功结果：提示并清空输入
	NotifyAddPeerByAddressResult("192.168.1.30:19090", appruntime.PeerSnapshot{
		DeviceID: "peer-9", DeviceName: "手动设备", Trusted: false, Reachable: true,
	}, nil)
	tester.Frame()
	if addBusy.Get() || !tester.HasText("已添加设备") || addAddressDraft.Get() != "" {
		t.Fatalf("add success must clear and notify, texts=%q", tester.Texts())
	}
	if pairingPeerID.Get() != "peer-9" || activeDeviceID.Get() != "peer-9" {
		t.Fatalf("added peer must be selected, pairing=%q active=%q", pairingPeerID.Get(), activeDeviceID.Get())
	}
}

func TestAddPeerFailureKeepsDraft(t *testing.T) {
	resetWorkbench(t, deviceSnapshot())
	SetActiveView(ViewAdd)
	tester := ui.NewTester(View, 1360, 900)
	t.Cleanup(tester.Close)

	SetHooks(Hooks{OnAddPeerByAddress: func(string) {}})
	defer SetHooks(Hooks{})

	addAddressDraft.Set("10.0.0.1")
	if err := tester.Click("添加设备"); err != nil {
		t.Fatalf("click add button: %v", err)
	}
	NotifyAddPeerByAddressResult("10.0.0.1", appruntime.PeerSnapshot{}, errors.New("无法连接该地址: timeout"))
	tester.Frame()
	if !tester.HasText("无法连接该地址: timeout") || addAddressDraft.Get() != "10.0.0.1" {
		t.Fatalf("failure must keep draft with error, texts=%q", tester.Texts())
	}
}

func TestPeerRenameDialogFlow(t *testing.T) {
	tester := setupDevices(t)

	var renamed []any
	SetHooks(Hooks{OnSetPeerRemark: func(deviceID, remarkName string) {
		renamed = []any{deviceID, remarkName}
	}})
	defer SetHooks(Hooks{})

	if err := tester.Click("备注"); err != nil {
		t.Fatalf("open peer rename: %v", err)
	}
	tester.Frame()
	for _, text := range []string{"重命名设备", "设备：老板", "留空保存会恢复显示设备原名。"} {
		if !tester.HasText(text) {
			t.Fatalf("peer rename dialog %q missing, texts=%q", text, tester.Texts())
		}
	}
	if peerRenameDraft.Get() != "老板" {
		t.Fatalf("draft prefill = %q, want 老板", peerRenameDraft.Get())
	}

	peerRenameDraft.Set("  老板机二号  ")
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("submit rename: %v", err)
	}
	if len(renamed) != 2 || renamed[0] != "peer-3" || renamed[1] != "老板机二号" {
		t.Fatalf("OnSetPeerRemark = %v", renamed)
	}
	if !peerRenameBusy.Get() || !tester.HasText("保存中…") {
		t.Fatalf("busy state missing, texts=%q", tester.Texts())
	}

	// 串目标结果忽略；本目标失败保留对话框并提示
	NotifySetPeerRemarkResult("peer-1", appruntime.PeerSnapshot{DeviceID: "peer-1", DeviceName: "办公室副机"}, nil)
	tester.Frame()
	if !peerRenameOpen.Get() {
		t.Fatalf("foreign result must not close dialog")
	}
	NotifySetPeerRemarkResult("peer-3", appruntime.PeerSnapshot{}, errors.New("down"))
	tester.Frame()
	if !tester.HasText("保存备注失败") {
		t.Fatalf("failure must show error, texts=%q", tester.Texts())
	}

	// 成功：回写快照并关闭
	NotifySetPeerRemarkResult("peer-3", appruntime.PeerSnapshot{
		DeviceID: "peer-3", DeviceName: "老板机二号", RemarkName: "老板机二号", Trusted: true, Pinned: true,
	}, nil)
	tester.Frame()
	if peerRenameOpen.Get() || !tester.HasText("老板机二号") {
		t.Fatalf("success must close and update, texts=%q", tester.Texts())
	}

	// 留空提交空串（恢复原名语义）
	if err := tester.Click("备注"); err != nil {
		t.Fatalf("reopen rename: %v", err)
	}
	peerRenameDraft.Set("   ")
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("submit blank rename: %v", err)
	}
	if len(renamed) != 2 || renamed[1] != "" {
		t.Fatalf("blank remark must submit empty, got %v", renamed)
	}
}

func TestDeletePeerConfirmFlow(t *testing.T) {
	tester := setupDevices(t)

	var deleted []string
	SetHooks(Hooks{OnDeletePeer: func(deviceID string) { deleted = append(deleted, deviceID) }})
	defer SetHooks(Hooks{})

	// 先显式选中行（设置 activeDeviceID），删除成功后应清空该选中。
	if err := tester.Click("老板，已配对，1 个会话"); err != nil {
		t.Fatalf("select device row: %v", err)
	}
	tester.Frame()
	if activeDeviceID.Get() != "peer-3" {
		t.Fatalf("active device = %q, want peer-3", activeDeviceID.Get())
	}

	if err := tester.Click("解除配对"); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	tester.Frame()
	want := "解除后，本机将移除与「老板」的会话、消息与传输记录；对方设备上的数据不受影响。"
	if !tester.HasText(want) {
		t.Fatalf("confirm description missing, texts=%q", tester.Texts())
	}

	// 取消不触发
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("cancel delete: %v", err)
	}
	tester.Frame()
	if len(deleted) != 0 || deletePeerConfirmOpen.Get() {
		t.Fatalf("cancel must not delete, got %v", deleted)
	}

	// 确认触发并关闭
	if err := tester.Click("解除配对"); err != nil {
		t.Fatalf("reopen delete confirm: %v", err)
	}
	if err := tester.Click("解除配对"); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	tester.Frame()
	if len(deleted) != 1 || deleted[0] != "peer-3" || deletePeerConfirmOpen.Get() {
		t.Fatalf("deleted = %v, want [peer-3]", deleted)
	}

	// 删除成功：级联移除并回退选中
	NotifyDeletePeerResult("peer-3", nil)
	tester.Frame()
	if !tester.HasText("已配对 1 台") {
		t.Fatalf("peer removal must update sidebar count, texts=%q", tester.Texts())
	}
	if activeDeviceID.Get() != "" {
		t.Fatalf("active device must clear after delete, got %q", activeDeviceID.Get())
	}
	if tester.HasText("项目 B") {
		t.Fatalf("conversations of deleted peer must cascade, texts=%q", tester.Texts())
	}

	// 失败显示错误行
	NotifyDeletePeerResult("peer-1", errors.New("down"))
	tester.Frame()
	if !tester.HasText("解除配对失败") {
		t.Fatalf("delete failure must show error, texts=%q", tester.Texts())
	}
}

func TestCreateConversationResultSwitchesView(t *testing.T) {
	tester := setupDevices(t)
	_ = tester

	NotifyCreateConversationForPeerResult("peer-1", appruntime.ConversationSnapshot{
		ConversationID: "conv-new", PeerDeviceID: "peer-1", PeerDeviceName: "办公室副机",
	}, nil)
	if activeView.Get() != ViewSessions || selectedConversationID.Get() != "conv-new" {
		t.Fatalf("create result must switch to sessions, view=%v selected=%q", activeView.Get(), selectedConversationID.Get())
	}

	SetActiveView(ViewDevices)
	NotifyCreateConversationForPeerResult("peer-1", appruntime.ConversationSnapshot{}, errors.New("down"))
	tester.Frame()
	if !tester.HasText("新建会话失败") {
		t.Fatalf("create failure must show error, texts=%q", tester.Texts())
	}
}

func TestDevicesEmptyStates(t *testing.T) {
	resetWorkbench(t, appruntime.BootstrapSnapshot{})
	SetActiveView(ViewDevices)
	tester := ui.NewTester(View, 1360, 900)
	defer tester.Close()

	for _, text := range []string{"还没有已配对设备，去“添加”页配对一台。", "选择左侧设备查看备注、会话与配对操作。"} {
		if !tester.HasText(text) {
			t.Fatalf("devices empty state %q missing, texts=%q", text, tester.Texts())
		}
	}

	SetActiveView(ViewAdd)
	tester.Frame()
	for _, text := range []string{"待配对 0 台", "暂时没有待配对设备。", "选择左侧设备发起配对，或输入对方地址添加设备。"} {
		if !tester.HasText(text) {
			t.Fatalf("add empty state %q missing, texts=%q", text, tester.Texts())
		}
	}
}

func TestPeerRenamePrefillFallsBackToDeviceName(t *testing.T) {
	tester := setupDevices(t)
	SetHooks(Hooks{OnSetPeerRemark: func(string, string) {}})
	defer SetHooks(Hooks{})

	// peer-1 无备注 → 预填设备名。
	if err := tester.Click("办公室副机，已配对，1 个会话"); err != nil {
		t.Fatalf("select peer-1: %v", err)
	}
	tester.Frame()
	if err := tester.Click("备注"); err != nil {
		t.Fatalf("open rename: %v", err)
	}
	tester.Frame()
	if peerRenameDraft.Get() != "办公室副机" {
		t.Fatalf("draft prefill fallback = %q, want 办公室副机", peerRenameDraft.Get())
	}
	if !tester.HasText("设备：办公室副机") {
		t.Fatalf("dialog device label missing, texts=%q", tester.Texts())
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("cancel rename: %v", err)
	}
}

func TestDeletePeerBusyPreventsDoubleConfirm(t *testing.T) {
	tester := setupDevices(t)

	var deleted []string
	SetHooks(Hooks{OnDeletePeer: func(deviceID string) { deleted = append(deleted, deviceID) }})
	defer SetHooks(Hooks{})

	if err := tester.Click("解除配对"); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	tester.Frame()
	if err := tester.Click("解除配对"); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	if len(deleted) != 1 {
		t.Fatalf("deleted = %v, want one", deleted)
	}
	if !deletePeerBusy.Get() {
		t.Fatalf("delete must be busy after confirm")
	}

	// 结果未回前重开确认框应被 busy 守卫拦下。
	if err := tester.Click("解除配对"); err != nil {
		t.Fatalf("re-click delete: %v", err)
	}
	tester.Frame()
	if deletePeerConfirmOpen.Get() {
		t.Fatalf("busy must block reopening confirm dialog")
	}

	NotifyDeletePeerResult("peer-3", nil)
	tester.Frame()
	if deletePeerBusy.Get() {
		t.Fatalf("busy must clear after result")
	}
}
