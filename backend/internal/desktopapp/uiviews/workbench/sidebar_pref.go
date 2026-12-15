package workbench

import (
	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
)

// Hooks 由 mygo 壳注入：侧栏折叠状态变化时持久化（保存失败由壳记录）；
// 选中会话时由壳异步标记已读；删除消息交给壳的异步协调器；搜索、命中
// 跳转与回底恢复最新页由壳的历史状态机执行。
type Hooks struct {
	OnSidebarToggled      func(collapsed bool)
	OnThemeToggled        func(dark bool)
	OnSelectConversation  func(conversationID string)
	OnLoadOlder           func()
	OnSendText            func(conversationID, body string)
	OnSendFile            func(conversationID string)
	OnPickLocalFile       func(conversationID string)
	OnSendAcceleratedFile func(conversationID, localFileID string)
	OnSendDroppedFile     func(conversationID, path string)
	OnDeleteMessage       func(conversationID, messageID string)
	OnSearchText          func(conversationID, query string)
	OnSelectSearchHit     func(hit appruntime.MessageSearchHitSnapshot)
	OnJumpLatest          func()
	OnDeleteMessages      func(conversationID string, messageIDs []string)
	OnRevealInExplorer    func(path string)
	OnRenameConversation  func(conversationID, name string)
	OnDeleteConversation  func(conversationID string)

	OnStartPairing              func(peerDeviceID string)
	OnConfirmPairing            func(pairingID string)
	OnAcceptPairing             func(pairingID string)
	OnRejectPairing             func(pairingID string)
	OnAddPeerByAddress          func(address string)
	OnSetPeerRemark             func(deviceID, remarkName string)
	OnSetPeerPinned             func(deviceID string, pinned bool)
	OnDeletePeer                func(deviceID string)
	OnCreateConversationForPeer func(peerDeviceID string)

	OnSaveSettings    func(settings appruntime.SettingsSnapshot)
	OnCheckUpdate     func()
	OnDownloadUpdate  func()
	OnCancelUpdate    func()
	OnApplyUpdate     func()
	OnOpenReleasePage func()
}

var viewHooks Hooks

func SetHooks(h Hooks) { viewHooks = h }

var sidebarCollapsed = ui.NewSignal(false)

func SetSidebarCollapsed(collapsed bool) { sidebarCollapsed.Set(collapsed) }

func SidebarCollapsedSignal() *ui.Signal[bool] { return sidebarCollapsed }

func collapsedNow() bool { return sidebarCollapsed.Get() }

// toggleSidebar 取反折叠状态并交给壳持久化，语义对齐 v3 useSidebarCollapsed。
func toggleSidebar() {
	next := !sidebarCollapsed.Get()
	sidebarCollapsed.Set(next)
	if viewHooks.OnSidebarToggled != nil {
		viewHooks.OnSidebarToggled(next)
	}
}
