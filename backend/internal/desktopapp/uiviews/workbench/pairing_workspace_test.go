package workbench

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

func setupAddView(t *testing.T, sn appruntime.BootstrapSnapshot) *ui.Tester {
	t.Helper()
	resetWorkbench(t, sn)
	SetActiveView(ViewAdd)
	tester := ui.NewTester(View, 1360, 900)
	t.Cleanup(tester.Close)
	return tester
}

func pendingPairingSnapshot() appruntime.PairingSnapshot {
	return appruntime.PairingSnapshot{
		PairingID:        "pair-1",
		PeerDeviceID:     "peer-2",
		PeerDeviceName:   "会议室电脑",
		ShortCode:        "314159",
		Status:           "pending",
		ExpiresAt:        time.Now().Add(90 * time.Second).Format(time.RFC3339),
		Initiator:        false,
		LocalAccepted:    false,
		LocalFingerprint: "abcdef1234567890",
		PeerFingerprint:  "12345678",
	}
}

func snapshotWithPairing(pairing appruntime.PairingSnapshot) appruntime.BootstrapSnapshot {
	sn := deviceSnapshot()
	sn.Pairings = []appruntime.PairingSnapshot{pairing}
	return sn
}

func TestPairingCardNoPairingShowsStart(t *testing.T) {
	tester := setupAddView(t, deviceSnapshot())
	var started []string
	SetHooks(Hooks{OnStartPairing: func(peerDeviceID string) { started = append(started, peerDeviceID) }})
	defer SetHooks(Hooks{})

	for _, text := range []string{"配对", "配对 会议室电脑", "信任建立", "建立信任后再发送", "这台设备还没建立信任，配对一次后，后续文字和文件都能直接发送。", "第 1 步：发起或接受一次配对"} {
		if !tester.HasText(text) {
			t.Fatalf("pairing card text %q missing, texts=%q", text, tester.Texts())
		}
	}
	if tester.HasText("本次短码") {
		t.Fatalf("no pairing must not show short code, texts=%q", tester.Texts())
	}

	if err := tester.Click("开始配对"); err != nil {
		t.Fatalf("start pairing: %v", err)
	}
	if len(started) != 1 || started[0] != "peer-2" {
		t.Fatalf("started = %v, want [peer-2]", started)
	}
	if !pairingBusy.Get() {
		t.Fatalf("pairing must be busy after start")
	}
	// busy 期间点击不重复发起（真实点击守卫，AccessDisabled 不拦点击）。
	if err := tester.Click("开始配对"); err != nil {
		t.Fatalf("click start while busy: %v", err)
	}
	if len(started) != 1 {
		t.Fatalf("busy must guard duplicate start, got %v", started)
	}

	NotifyStartPairingResult("peer-2", pendingPairingSnapshot(), nil)
	tester.Frame()
	if pairingBusy.Get() {
		t.Fatalf("busy must clear after result")
	}
	if !tester.HasText("本次短码") || !tester.HasText("314159") {
		t.Fatalf("success result must surface pairing card, texts=%q", tester.Texts())
	}
}

func TestPairingCardIncomingPendingAcceptThenConfirm(t *testing.T) {
	tester := setupAddView(t, snapshotWithPairing(pendingPairingSnapshot()))
	var accepted, confirmed []string
	SetHooks(Hooks{
		OnAcceptPairing:  func(pairingID string) { accepted = append(accepted, pairingID) },
		OnConfirmPairing: func(pairingID string) { confirmed = append(confirmed, pairingID) },
	})
	defer SetHooks(Hooks{})

	for _, text := range []string{"对方请求与你配对。确认短码和指纹一致后接受。", "本次短码", "314159", "本机指纹 abcdef12", "对方指纹 12345678", "接受配对", "拒绝"} {
		if !tester.HasText(text) {
			t.Fatalf("incoming pairing text %q missing, texts=%q", text, tester.Texts())
		}
	}
	if !tester.HasText("剩余 01:") {
		t.Fatalf("countdown missing, texts=%q", tester.Texts())
	}
	if tester.HasText("确认配对") {
		t.Fatalf("unaccepted incoming must not offer confirm, texts=%q", tester.Texts())
	}

	if err := tester.Click("接受配对"); err != nil {
		t.Fatalf("accept pairing: %v", err)
	}
	if len(accepted) != 1 || accepted[0] != "pair-1" {
		t.Fatalf("accepted = %v, want [pair-1]", accepted)
	}

	updated := pendingPairingSnapshot()
	updated.LocalAccepted = true
	NotifyAcceptPairingResult("pair-1", updated, nil)
	tester.Frame()
	if !tester.HasText("确认配对") || tester.HasText("接受配对") {
		t.Fatalf("accepted pairing must offer confirm, texts=%q", tester.Texts())
	}

	if err := tester.Click("确认配对"); err != nil {
		t.Fatalf("confirm pairing: %v", err)
	}
	if len(confirmed) != 1 || confirmed[0] != "pair-1" {
		t.Fatalf("confirmed = %v, want [pair-1]", confirmed)
	}
}

func TestPairingCardExpiredAndRejectedRestart(t *testing.T) {
	var started []string
	defer SetHooks(Hooks{})

	expired := pendingPairingSnapshot()
	expired.Status = "expired"
	expired.ExpiresAt = time.Now().Add(-time.Minute).Format(time.RFC3339)
	tester := setupAddView(t, snapshotWithPairing(expired))
	SetHooks(Hooks{OnStartPairing: func(peerDeviceID string) { started = append(started, peerDeviceID) }})
	if !tester.HasText("配对已过期，请重新发起一次配对。") || !tester.HasText("重新发起配对") {
		t.Fatalf("expired card copy missing, texts=%q", tester.Texts())
	}
	if tester.HasText("本次短码") {
		t.Fatalf("expired pairing must hide short code, texts=%q", tester.Texts())
	}
	if err := tester.Click("重新发起配对"); err != nil {
		t.Fatalf("restart expired pairing: %v", err)
	}
	if len(started) != 1 || started[0] != "peer-2" {
		t.Fatalf("restart started = %v, want [peer-2]", started)
	}

	rejected := pendingPairingSnapshot()
	rejected.Status = "rejected"
	tester = setupAddView(t, snapshotWithPairing(rejected))
	SetHooks(Hooks{OnStartPairing: func(peerDeviceID string) { started = append(started, peerDeviceID) }})
	if !tester.HasText("配对已被拒绝，可重新发起。") || !tester.HasText("重新发起配对") {
		t.Fatalf("rejected card copy missing, texts=%q", tester.Texts())
	}
}

func TestPairingCardConfirmedChip(t *testing.T) {
	confirmed := pendingPairingSnapshot()
	confirmed.Status = "confirmed"
	tester := setupAddView(t, snapshotWithPairing(confirmed))

	if !tester.HasText("已确认短码，正在等待设备完成信任同步。") || !tester.HasText("已确认，等待同步") {
		t.Fatalf("confirmed card copy missing, texts=%q", tester.Texts())
	}
	if hasExactText(tester, "开始配对") || hasExactText(tester, "拒绝") || hasExactText(tester, "确认配对") {
		t.Fatalf("confirmed card must not offer actions, texts=%q", tester.Texts())
	}
}

func TestPairingCardUnreachable(t *testing.T) {
	sn := deviceSnapshot()
	for i := range sn.Peers {
		if sn.Peers[i].DeviceID == "peer-2" {
			sn.Peers[i].Reachable = false
		}
	}
	tester := setupAddView(t, sn)

	if !tester.HasText("设备当前不可达，等它重新上线后才能继续配对。") {
		t.Fatalf("unreachable copy missing, texts=%q", tester.Texts())
	}
	if tester.HasText("开始配对") {
		t.Fatalf("unreachable peer must not offer start, texts=%q", tester.Texts())
	}
	if !tester.HasText("当前不可达") {
		t.Fatalf("waiting row must show unreachable, texts=%q", tester.Texts())
	}
}

func TestPairingCountdownExpiresLocally(t *testing.T) {
	pairing := pendingPairingSnapshot()
	pairing.ExpiresAt = time.Now().Add(2 * time.Second).Format(time.RFC3339)
	tester := setupAddView(t, snapshotWithPairing(pairing))
	var accepted []string
	SetHooks(Hooks{OnAcceptPairing: func(pairingID string) { accepted = append(accepted, pairingID) }})
	defer SetHooks(Hooks{})

	if !tester.HasText("剩余 00:0") {
		t.Fatalf("countdown missing before advance, texts=%q", tester.Texts())
	}
	tester.Advance(3 * time.Second)
	tester.Frame()
	if !hasExactText(tester, "已过期") {
		t.Fatalf("countdown must reach 已过期, texts=%q", tester.Texts())
	}
	// 本地到期后接受按钮失效（点击守卫）。
	if err := tester.Click("接受配对"); err != nil {
		t.Fatalf("click expired accept: %v", err)
	}
	if len(accepted) != 0 {
		t.Fatalf("expired pairing must not accept, got %v", accepted)
	}
}

func TestPairingFailureShowsError(t *testing.T) {
	tester := setupAddView(t, deviceSnapshot())
	var started int
	SetHooks(Hooks{OnStartPairing: func(string) { started++ }})
	defer SetHooks(Hooks{})

	if err := tester.Click("开始配对"); err != nil {
		t.Fatalf("start pairing: %v", err)
	}
	NotifyStartPairingResult("peer-2", appruntime.PairingSnapshot{}, errors.New("down"))
	tester.Frame()
	if !tester.HasText("配对操作失败：down") {
		t.Fatalf("pairing failure must show error detail, texts=%q", tester.Texts())
	}
	if pairingBusy.Get() {
		t.Fatalf("busy must clear after failure")
	}
	if err := tester.Click("开始配对"); err != nil {
		t.Fatalf("retry start: %v", err)
	}
	if started != 2 {
		t.Fatalf("retry must re-invoke hook, got %d", started)
	}
}

func TestPairingTrustedBranchAfterSuccess(t *testing.T) {
	tester := setupAddView(t, deviceSnapshot())
	SetHooks(Hooks{})
	defer SetHooks(Hooks{})

	// 显式选中待配对设备后模拟配对成功（设备转 trusted）。
	if err := tester.Click("会议室电脑，待配对，可建立信任"); err != nil {
		t.Fatalf("select waiting peer: %v", err)
	}
	tester.Frame()
	if pairingPeerID.Get() != "peer-2" {
		t.Fatalf("pairing peer = %q, want peer-2", pairingPeerID.Get())
	}
	if !tester.HasText("建立信任后再发送") {
		t.Fatalf("pairing card missing before trust, texts=%q", tester.Texts())
	}

	store.Default().UpsertPeer(appruntime.PeerSnapshot{
		DeviceID: "peer-2", DeviceName: "会议室电脑", Trusted: true, Reachable: true,
	})
	tester.Frame()
	if !tester.HasText("「会议室电脑」已完成配对，可前往设备页查看。") {
		t.Fatalf("trusted branch message missing, texts=%q", tester.Texts())
	}
	if tester.HasText("建立信任后再发送") {
		t.Fatalf("pairing card must hide after trust, texts=%q", tester.Texts())
	}
}

func TestPairingConfirmedHidesCountdown(t *testing.T) {
	tester := setupAddView(t, snapshotWithPairing(pendingPairingSnapshot()))
	SetHooks(Hooks{OnConfirmPairing: func(string) {}})
	defer SetHooks(Hooks{})

	tester.Frame()
	if !tester.HasText("剩余 01:") {
		t.Fatalf("pending card must show countdown, texts=%q", tester.Texts())
	}

	updated := pendingPairingSnapshot()
	updated.Status = "confirmed"
	updated.LocalAccepted = true
	NotifyConfirmPairingResult("pair-1", updated, nil)
	tester.Frame()
	if !tester.HasText("已确认，等待同步") {
		t.Fatalf("confirmed chip missing, texts=%q", tester.Texts())
	}
	if tester.HasText("剩余 ") || hasExactText(tester, "已过期") {
		t.Fatalf("confirmed card must not show countdown, texts=%q", tester.Texts())
	}
}

func TestPairingCardRejectFlow(t *testing.T) {
	tester := setupAddView(t, snapshotWithPairing(pendingPairingSnapshot()))
	var rejected []string
	SetHooks(Hooks{OnRejectPairing: func(pairingID string) { rejected = append(rejected, pairingID) }})
	defer SetHooks(Hooks{})

	if err := tester.Click("拒绝"); err != nil {
		t.Fatalf("reject pairing: %v", err)
	}
	if len(rejected) != 1 || rejected[0] != "pair-1" {
		t.Fatalf("rejected = %v, want [pair-1]", rejected)
	}
	if !pairingBusy.Get() {
		t.Fatalf("pairing must be busy after reject")
	}
	// busy 期间重复点击不重复拒绝。
	if err := tester.Click("拒绝"); err != nil {
		t.Fatalf("click reject while busy: %v", err)
	}
	if len(rejected) != 1 {
		t.Fatalf("busy must guard duplicate reject, got %v", rejected)
	}

	updated := pendingPairingSnapshot()
	updated.Status = "rejected"
	NotifyRejectPairingResult("pair-1", updated, nil)
	tester.Frame()
	if pairingBusy.Get() {
		t.Fatalf("busy must clear after reject result")
	}
	if !tester.HasText("配对已被拒绝，可重新发起。") || !tester.HasText("重新发起配对") {
		t.Fatalf("rejected card copy missing after result, texts=%q", tester.Texts())
	}
}

func TestPairingConfirmGuardAfterExpiry(t *testing.T) {
	pairing := pendingPairingSnapshot()
	pairing.LocalAccepted = true
	pairing.ExpiresAt = time.Now().Add(2 * time.Second).Format(time.RFC3339)
	tester := setupAddView(t, snapshotWithPairing(pairing))
	var confirmed []string
	SetHooks(Hooks{OnConfirmPairing: func(pairingID string) { confirmed = append(confirmed, pairingID) }})
	defer SetHooks(Hooks{})

	if !tester.HasText("确认配对") {
		t.Fatalf("accepted pending must offer confirm, texts=%q", tester.Texts())
	}
	tester.Advance(3 * time.Second)
	tester.Frame()
	if !hasExactText(tester, "已过期") {
		t.Fatalf("countdown must reach 已过期, texts=%q", tester.Texts())
	}
	// 本地到期后确认按钮同样失效（点击守卫）。
	if err := tester.Click("确认配对"); err != nil {
		t.Fatalf("click expired confirm: %v", err)
	}
	if len(confirmed) != 0 {
		t.Fatalf("expired pairing must not confirm, got %v", confirmed)
	}
}

func TestPairingCardOutgoingPending(t *testing.T) {
	pairing := pendingPairingSnapshot()
	pairing.Initiator = true
	pairing.LocalAccepted = true
	tester := setupAddView(t, snapshotWithPairing(pairing))
	var confirmed []string
	SetHooks(Hooks{OnConfirmPairing: func(pairingID string) { confirmed = append(confirmed, pairingID) }})
	defer SetHooks(Hooks{})

	for _, text := range []string{"短码已经生成，请对照两端显示的六码短码与指纹前缀后完成确认。", "第 1 步：发起或接受一次配对", "确认配对", "拒绝"} {
		if !tester.HasText(text) {
			t.Fatalf("outgoing pairing text %q missing, texts=%q", text, tester.Texts())
		}
	}
	if hasExactText(tester, "接受配对") {
		t.Fatalf("outgoing pairing must not offer accept, texts=%q", tester.Texts())
	}
	if err := tester.Click("确认配对"); err != nil {
		t.Fatalf("confirm outgoing pairing: %v", err)
	}
	if len(confirmed) != 1 || confirmed[0] != "pair-1" {
		t.Fatalf("confirmed = %v, want [pair-1]", confirmed)
	}
}

func TestWaitingHighlightFollowsPairingSelection(t *testing.T) {
	sn := deviceSnapshot()
	sn.Peers = append(sn.Peers, appruntime.PeerSnapshot{
		DeviceID: "peer-4", DeviceName: "厨房平板", Reachable: true,
	})
	tester := setupAddView(t, sn)
	st := store.Default()

	if got := effectiveWaitingDeviceID(st); got != "peer-2" {
		t.Fatalf("initial waiting selection = %q, want peer-2", got)
	}
	if err := tester.Click("厨房平板，待配对，可建立信任"); err != nil {
		t.Fatalf("select second waiting peer: %v", err)
	}
	tester.Frame()
	if pairingPeerID.Get() != "peer-4" {
		t.Fatalf("pairing peer = %q, want peer-4", pairingPeerID.Get())
	}
	if got := effectiveWaitingDeviceID(st); got != "peer-4" {
		t.Fatalf("waiting highlight must follow pairing selection, got %q", got)
	}
	if !tester.HasText("配对 厨房平板") {
		t.Fatalf("workspace title must follow selection, texts=%q", tester.Texts())
	}
}
