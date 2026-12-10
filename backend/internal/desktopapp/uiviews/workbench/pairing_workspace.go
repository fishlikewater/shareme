package workbench

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

var (
	pairingBusy = ui.NewSignal(false)
	// pairingCountdown 承载配对卡倒计时文本（MM:SS / 已过期 / 空），由
	// ensurePairingTicker 按秒跃变更新；按钮守卫与展示都读它，保证
	// 「显示什么就按什么禁用」。
	pairingCountdown = ui.NewSignal("")
)

func pairingWorkspace() {
	st := store.Default()
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bgColor), s.Padding(24), s.Gap(10)).
		Children(func() {
			ui.Text("配对").
				Style(s.FontSize(11), s.TextColor(mutedColor))
			ui.Text(func() string {
				if item, trusted, ok := selectedPairingPeer(st); ok {
					if trusted {
						return item.DisplayName
					}
					return "配对 " + item.DisplayName
				}
				return "添加设备"
			}).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(textColor))
			ui.Show(func() bool {
				_, _, ok := selectedPairingPeer(st)
				return !ok
			}, func() {
				ui.Text("选择左侧设备发起配对，或输入对方地址添加设备。").
					Style(s.FontSize(12), s.TextColor(secondaryColor))
			})
			ui.Show(func() bool {
				_, trusted, ok := selectedPairingPeer(st)
				return ok && trusted
			}, func() {
				ui.Text(func() string {
					item, _, ok := selectedPairingPeer(st)
					if !ok {
						return ""
					}
					return "「" + item.DisplayName + "」已完成配对，可前往设备页查看。"
				}).Style(s.FontSize(12), s.TextColor(tealColor))
			})
			ui.Show(func() bool {
				_, trusted, ok := selectedPairingPeer(st)
				return ok && !trusted
			}, func() {
				pairingCard(st)
			})
			ui.Text(func() string {
				return deviceCommandError.Get()
			}).Style(s.FontSize(11), s.TextColor(s.RGB(180, 35, 24)))
		})
}

func selectedWaitingPeer(st *store.Store) (DeviceItem, bool) {
	items := currentWaitingPeers(st)
	return findDeviceItem(items, effectiveWaitingDeviceID(st))
}

// selectedPairingPeer 派生添加视图选中：pairingPeerID 命中（含已转
// trusted 的设备）则沿用，否则回退第一台待配对设备（v3 自动选中）；
// trusted 标记用于展示「已完成配对」成功文案。
func selectedPairingPeer(st *store.Store) (DeviceItem, bool, bool) {
	if id := pairingPeerID.Get(); id != "" {
		st.Version().Get()
		if item, ok := findDeviceItem(BuildDeviceItems(st.Snapshot(), false), id); ok {
			return item, item.Trusted, true
		}
	}
	if item, ok := selectedWaitingPeer(st); ok {
		return item, false, true
	}
	return DeviceItem{}, false, false
}

// pairingExpiredLocally 判断展示中的倒计时是否已到点（对齐 v3
// expiredLocally；以展示值为准，避免显示与禁用不一致）。
func pairingExpiredLocally() bool {
	return pairingCountdown.Get() == "已过期"
}

func pairingBodyText(pairing appruntime.PairingSnapshot, hasPairing bool, reachable bool) string {
	if !reachable {
		return "设备当前不可达，等它重新上线后才能继续配对。"
	}
	if !hasPairing {
		return "这台设备还没建立信任，配对一次后，后续文字和文件都能直接发送。"
	}
	switch pairing.Status {
	case "expired":
		return "配对已过期，请重新发起一次配对。"
	case "rejected":
		return "配对已被拒绝，可重新发起。"
	case "confirmed":
		return "已确认短码，正在等待设备完成信任同步。"
	case "pending":
		if !pairing.Initiator && !pairing.LocalAccepted {
			return "对方请求与你配对。确认短码和指纹一致后接受。"
		}
		return "短码已经生成，请对照两端显示的六码短码与指纹前缀后完成确认。"
	}
	return "这台设备还没建立信任，配对一次后，后续文字和文件都能直接发送。"
}

// pairingByID 按配对 ID 从快照中取值（倒计时循环用，不订阅信号）。
func pairingByID(pairings []appruntime.PairingSnapshot, pairingID string) (appruntime.PairingSnapshot, bool) {
	for _, p := range pairings {
		if p.PairingID == pairingID {
			return p, true
		}
	}
	return appruntime.PairingSnapshot{}, false
}

// ensurePairingTicker 在配对卡构建期注册帧循环：秒级文本变化时更新
// pairingCountdown；配对结束/过期后自行停止（组件销毁时自动清理）。
func ensurePairingTicker(st *store.Store, pairingID string) {
	// 帧时钟与墙钟的基准差：生产环境两者同步，测试里 Tester.Advance 只推进
	// 帧时钟，累加增量后虚拟时间仍可驱动倒计时到点。
	var firstFrame time.Time
	var base time.Time
	ui.OnFrame(func(f ui.Frame) bool {
		pairing, ok := pairingByID(st.Snapshot().Pairings, pairingID)
		if !ok || pairing.Status != "pending" {
			return false
		}
		if firstFrame.IsZero() {
			firstFrame, base = f.Now, time.Now()
		}
		now := base.Add(f.Now.Sub(firstFrame))
		text := formatPairingRemaining(pairing.ExpiresAt, now)
		if text != pairingCountdown.Get() {
			pairingCountdown.Set(text)
		}
		return text != "已过期"
	})
}

// pairingCardModel 是配对卡的派生模型；key 含状态指纹，配对状态变化
// 时 ui.For 以新 key 重建整卡结构（Children 作用域不随版本重跑）。
type pairingCardModel struct {
	Peer    DeviceItem
	Pairing appruntime.PairingSnapshot
	Has     bool
}

func pairingCard(st *store.Store) {
	ui.For(func() []pairingCardModel {
		item, trusted, ok := selectedPairingPeer(st)
		if !ok || trusted {
			return nil
		}
		pairing, hasPairing := pairingForPeer(st.Snapshot().Pairings, item.DeviceID)
		return []pairingCardModel{{Peer: item, Pairing: pairing, Has: hasPairing}}
	}, func(model pairingCardModel) string {
		return pairingCardKey(model)
	}, func(model pairingCardModel) {
		pairingCardBody(st, model)
	})
}

func pairingCardKey(model pairingCardModel) string {
	key := model.Peer.DeviceID + "|none"
	if model.Has {
		p := model.Pairing
		localAccepted := "0"
		if p.LocalAccepted {
			localAccepted = "1"
		}
		key = model.Peer.DeviceID + "|" + p.PairingID + "|" + p.Status + "|" + localAccepted + "|" + p.ShortCode + "|" + p.ExpiresAt
	}
	return key
}

func pairingCardBody(st *store.Store, model pairingCardModel) {
	item, pairing, hasPairing := model.Peer, model.Pairing, model.Has
	status := ""
	if hasPairing {
		status = pairing.Status
	}
	pending := status == "pending"
	incomingPending := pending && !pairing.Initiator && !pairing.LocalAccepted
	canConfirm := pending && pairing.LocalAccepted
	if pending {
		ensurePairingTicker(st, pairing.PairingID)
	}
	ui.Column().
		Style(s.Width(520), s.Gap(10), s.Padding(16), s.Radius(12), s.Background(fileCardBg)).
		Children(func() {
			ui.Text("信任建立").Style(s.FontSize(11), s.TextColor(mutedColor))
			ui.Text("建立信任后再发送").
				Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(textColor))
			ui.Text(pairingBodyText(pairing, hasPairing, item.Reachable)).
				Style(s.FontSize(12), s.TextColor(secondaryColor))
			ui.Column().
				Style(s.Gap(3)).
				Children(func() {
					step := "发起或接受一次配对"
					if incomingPending {
						step = "接受对方发起的配对"
					}
					for i, text := range []string{step, "核对两端短码与指纹前缀", "确认后立刻开启点对点直传"} {
						ui.Text(fmt.Sprintf("第 %d 步：%s", i+1, text)).
							Style(s.FontSize(11), s.TextColor(secondaryColor))
					}
				})
			ui.Show(func() bool {
				return hasPairing && pairing.ShortCode != "" && status != "expired" && status != "rejected"
			}, func() {
				shortCodeBlock(pairing, pending)
			})
			pairingButtons(item, pairing, hasPairing, pending, incomingPending, canConfirm, status)
		})
}

func shortCodeBlock(pairing appruntime.PairingSnapshot, pending bool) {
	ui.Column().
		Style(s.Gap(4), s.Padding(10), s.Radius(8), s.Background(navActiveBg)).
		Children(func() {
			ui.Text("本次短码").Style(s.FontSize(10), s.TextColor(mutedColor))
			ui.Text(pairing.ShortCode).
				Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(tealColor))
			ui.Text("本机指纹 "+fingerprintPrefix(pairing.LocalFingerprint)).
				Style(s.FontSize(10), s.TextColor(secondaryColor))
			ui.Text("对方指纹 "+fingerprintPrefix(pairing.PeerFingerprint)).
				Style(s.FontSize(10), s.TextColor(secondaryColor))
			if pending {
				ui.Text(func() string {
					text := pairingCountdown.Get()
					switch text {
					case "":
						return ""
					case "已过期":
						return "已过期"
					}
					return "剩余 " + text
				}).Style(s.FontSize(10), s.TextColor(mutedColor))
			}
		})
}

func pairingButtons(item DeviceItem, pairing appruntime.PairingSnapshot, hasPairing, pending, incomingPending, canConfirm bool, status string) {
	ui.Row().
		Style(s.Align(s.Center), s.Gap(8)).
		Children(func() {
			if !hasPairing && item.Reachable {
				pairingButton("开始配对", func() bool { return pairingBusy.Get() }, tealColor, onAccent, func() {
					startPairing(item.DeviceID)
				})
			}
			if incomingPending && pairing.PairingID != "" {
				pairingButton("接受配对", func() bool {
					return pairingBusy.Get() || pairingExpiredLocally()
				}, navActiveBg, secondaryColor, func() {
					acceptPairing(pairing.PairingID)
				})
			}
			if canConfirm && pairing.PairingID != "" {
				pairingButton("确认配对", func() bool {
					return pairingBusy.Get() || pairingExpiredLocally()
				}, tealColor, onAccent, func() {
					confirmPairing(pairing.PairingID)
				})
			}
			if pairing.PairingID != "" && pending {
				pairingButton("拒绝", func() bool { return pairingBusy.Get() }, navActiveBg, s.RGB(180, 35, 24), func() {
					rejectPairing(pairing.PairingID)
				})
			}
			if (status == "expired" || status == "rejected") && item.Reachable {
				pairingButton("重新发起配对", func() bool { return pairingBusy.Get() }, tealColor, onAccent, func() {
					startPairing(item.DeviceID)
				})
			}
			if status == "confirmed" {
				ui.Text("已确认，等待同步").
					Style(s.PaddingX(10), s.PaddingY(4), s.Radius(8), s.FontSize(10), s.TextColor(tealColor))
			}
		})
}

// pairingButton 绘制配对按钮：disabled 同时作用于无障碍语义与点击守卫
// （AccessDisabled 不拦截点击）。
func pairingButton(text string, disabled func() bool, bg s.Color, fg s.Color, onClick func()) {
	ui.ButtonBase().
		AccessDisabled(disabled).
		OnClick(func() {
			if disabled() {
				return
			}
			onClick()
		}).
		Style(s.PaddingX(12), s.PaddingY(5), s.Radius(6), s.Background(bg)).
		Children(func() {
			ui.Text(text).Style(s.FontSize(10), s.TextColor(fg))
		})
}

func startPairing(peerDeviceID string) {
	if pairingBusy.Get() || viewHooks.OnStartPairing == nil {
		return
	}
	pairingBusy.Set(true)
	deviceCommandError.Set("")
	viewHooks.OnStartPairing(peerDeviceID)
}

func acceptPairing(pairingID string) {
	if pairingBusy.Get() || viewHooks.OnAcceptPairing == nil {
		return
	}
	pairingBusy.Set(true)
	deviceCommandError.Set("")
	viewHooks.OnAcceptPairing(pairingID)
}

func confirmPairing(pairingID string) {
	if pairingBusy.Get() || viewHooks.OnConfirmPairing == nil {
		return
	}
	pairingBusy.Set(true)
	deviceCommandError.Set("")
	viewHooks.OnConfirmPairing(pairingID)
}

func rejectPairing(pairingID string) {
	if pairingBusy.Get() || viewHooks.OnRejectPairing == nil {
		return
	}
	pairingBusy.Set(true)
	deviceCommandError.Set("")
	viewHooks.OnRejectPairing(pairingID)
}
