package store

import (
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
)

const recentLimit = 50

// Store 持有 bootstrap 快照与事件序号，语义对齐前端 snapshot-store 的
// applyAgentEvent：事件归约在锁内完成，视图只读快照并依赖 Version signal。
type Store struct {
	mu             sync.Mutex
	snapshot       appruntime.BootstrapSnapshot
	seq            int64
	ready          bool
	pending        []api.Event
	recent         []api.Event
	updateNote     string
	syncError      string
	chatWindow     ChatWindow
	unreadBoundary UnreadBoundary
	copiedMessage  string
	copiedAt       time.Time
	version        *ui.Signal[int]
	invalidate     func()
}

const pendingLimit = 256

var defaultStore = &Store{version: ui.NewSignal(0)}

func Default() *Store { return defaultStore }

// New 返回独立的 Store 实例（测试与多窗口隔离用）。
func New() *Store { return &Store{version: ui.NewSignal(0)} }

// Dispatch 由桌面壳的 emitter 调用，可能来自任意 goroutine。
func Dispatch(ev api.Event) { defaultStore.Apply(ev) }

// SetInvalidate 注入主线程刷新回调（shell 用 Window.Update 包住 signal 更新）。
func (s *Store) SetInvalidate(fn func()) {
	s.mu.Lock()
	s.invalidate = fn
	s.mu.Unlock()
}

// Init 用 Bootstrap 快照初始化，并回放初始化期间缓冲的事件
// （seq 不大于快照序号的丢弃，与实时通道去重）。
func (s *Store) Init(snapshot appruntime.BootstrapSnapshot, seq int64) {
	s.mu.Lock()
	s.snapshot = snapshot
	s.seq = seq
	s.ready = true
	pending := s.pending
	s.pending = nil
	s.mu.Unlock()
	for _, ev := range pending {
		s.Apply(ev)
	}
	s.bump()
}

func (s *Store) Apply(ev api.Event) {
	s.mu.Lock()
	if !s.ready {
		s.pending = append(s.pending, ev)
		if len(s.pending) > pendingLimit {
			s.pending = s.pending[len(s.pending)-pendingLimit:]
		}
		s.mu.Unlock()
		return
	}
	if ev.EventSeq <= s.seq {
		s.mu.Unlock()
		return
	}
	s.snapshot = reduce(s.snapshot, ev)
	s.seq = ev.EventSeq
	s.recent = append(s.recent, ev)
	if len(s.recent) > recentLimit {
		s.recent = s.recent[len(s.recent)-recentLimit:]
	}
	s.mu.Unlock()
	s.bump()
}

func reduce(sn appruntime.BootstrapSnapshot, ev api.Event) appruntime.BootstrapSnapshot {
	switch p := ev.Payload.(type) {
	case appruntime.PeerSnapshot:
		return upsertPeer(sn, p)
	case appruntime.PairingSnapshot:
		return upsertPairing(sn, p)
	case appruntime.MessageSnapshot:
		return applyMessage(sn, p)
	case appruntime.ConversationSnapshot:
		if p.ConversationID == "" {
			return sn
		}
		return upsertConversation(sn, p)
	case appruntime.TransferSnapshot:
		return upsertTransfer(sn, p)
	case appruntime.PeerRemovedSnapshot:
		if p.DeviceID == "" {
			return sn
		}
		return removePeer(sn, p.DeviceID)
	case appruntime.ConversationRemovedSnapshot:
		if p.ConversationID == "" {
			return sn
		}
		return removeConversation(sn, p.ConversationID)
	case map[string]any:
		health := make(map[string]any, len(sn.Health)+len(p))
		for k, v := range sn.Health {
			health[k] = v
		}
		for k, v := range p {
			health[k] = v
		}
		sn.Health = health
		return sn
	default:
		return sn
	}
}

func applyMessage(sn appruntime.BootstrapSnapshot, m appruntime.MessageSnapshot) appruntime.BootstrapSnapshot {
	knownConversation := false
	for _, c := range sn.Conversations {
		if c.ConversationID == m.ConversationID {
			knownConversation = true
			break
		}
	}
	if !knownConversation && m.PeerDeviceID != "" {
		sn = upsertConversation(sn, appruntime.ConversationSnapshot{
			ConversationID: m.ConversationID,
			PeerDeviceID:   m.PeerDeviceID,
			PeerDeviceName: peerDeviceName(sn.Peers, m.PeerDeviceID),
		})
	}

	newMessage := true
	for _, existing := range sn.Messages {
		if existing.MessageID == m.MessageID {
			newMessage = false
			break
		}
	}
	if newMessage && m.Direction == "incoming" {
		sn = incrementUnread(sn, m.ConversationID)
	}

	messages := make([]appruntime.MessageSnapshot, len(sn.Messages), len(sn.Messages)+1)
	copy(messages, sn.Messages)
	for i := range messages {
		if messages[i].MessageID == m.MessageID {
			messages[i] = m
			sn.Messages = messages
			return sn
		}
	}
	sn.Messages = append(messages, m)
	return sn
}

// peerDeviceName 对齐前端 ensureConversation 的 deviceName ?? deviceId 语义。
func peerDeviceName(peers []appruntime.PeerSnapshot, deviceID string) string {
	for _, p := range peers {
		if p.DeviceID == deviceID {
			return p.DeviceName
		}
	}
	return deviceID
}

func upsertPeer(sn appruntime.BootstrapSnapshot, p appruntime.PeerSnapshot) appruntime.BootstrapSnapshot {
	peers := make([]appruntime.PeerSnapshot, len(sn.Peers), len(sn.Peers)+1)
	copy(peers, sn.Peers)
	for i := range peers {
		if peers[i].DeviceID == p.DeviceID {
			peers[i] = p
			sn.Peers = peers
			return sn
		}
	}
	sn.Peers = append(peers, p)
	return sn
}

func upsertPairing(sn appruntime.BootstrapSnapshot, p appruntime.PairingSnapshot) appruntime.BootstrapSnapshot {
	pairings := make([]appruntime.PairingSnapshot, len(sn.Pairings), len(sn.Pairings)+1)
	copy(pairings, sn.Pairings)
	for i := range pairings {
		if pairings[i].PairingID == p.PairingID {
			pairings[i] = p
			sn.Pairings = pairings
			return sn
		}
	}
	sn.Pairings = append(pairings, p)
	return sn
}

func upsertConversation(sn appruntime.BootstrapSnapshot, c appruntime.ConversationSnapshot) appruntime.BootstrapSnapshot {
	conversations := make([]appruntime.ConversationSnapshot, len(sn.Conversations), len(sn.Conversations)+1)
	copy(conversations, sn.Conversations)
	for i := range conversations {
		if conversations[i].ConversationID == c.ConversationID {
			conversations[i] = c
			sn.Conversations = conversations
			return sn
		}
	}
	sn.Conversations = append(conversations, c)
	return sn
}

func upsertTransfer(sn appruntime.BootstrapSnapshot, t appruntime.TransferSnapshot) appruntime.BootstrapSnapshot {
	transfers := make([]appruntime.TransferSnapshot, len(sn.Transfers), len(sn.Transfers)+1)
	copy(transfers, sn.Transfers)
	for i := range transfers {
		if transfers[i].TransferID == t.TransferID {
			transfers[i] = t
			sn.Transfers = transfers
			return sn
		}
	}
	sn.Transfers = append(transfers, t)
	return sn
}

func incrementUnread(sn appruntime.BootstrapSnapshot, conversationID string) appruntime.BootstrapSnapshot {
	conversations := make([]appruntime.ConversationSnapshot, len(sn.Conversations))
	copy(conversations, sn.Conversations)
	for i := range conversations {
		if conversations[i].ConversationID == conversationID {
			conversations[i].UnreadCount++
			sn.Conversations = conversations
			return sn
		}
	}
	return sn
}

func removePeer(sn appruntime.BootstrapSnapshot, deviceID string) appruntime.BootstrapSnapshot {
	peers := make([]appruntime.PeerSnapshot, 0, len(sn.Peers))
	for _, p := range sn.Peers {
		if p.DeviceID != deviceID {
			peers = append(peers, p)
		}
	}
	if len(peers) == len(sn.Peers) {
		return sn
	}
	sn.Peers = peers

	var removed []string
	for _, c := range sn.Conversations {
		if c.PeerDeviceID == deviceID {
			removed = append(removed, c.ConversationID)
		}
	}
	for _, conversationID := range removed {
		sn = removeConversation(sn, conversationID)
	}
	return sn
}

func removeConversation(sn appruntime.BootstrapSnapshot, conversationID string) appruntime.BootstrapSnapshot {
	conversationExists := false
	conversations := make([]appruntime.ConversationSnapshot, 0, len(sn.Conversations))
	for _, c := range sn.Conversations {
		if c.ConversationID == conversationID {
			conversationExists = true
			continue
		}
		conversations = append(conversations, c)
	}

	removedMessageIDs := make(map[string]struct{})
	messages := make([]appruntime.MessageSnapshot, 0, len(sn.Messages))
	for _, m := range sn.Messages {
		if m.ConversationID == conversationID {
			removedMessageIDs[m.MessageID] = struct{}{}
			continue
		}
		messages = append(messages, m)
	}
	transfers := make([]appruntime.TransferSnapshot, 0, len(sn.Transfers))
	for _, t := range sn.Transfers {
		if _, drop := removedMessageIDs[t.MessageID]; drop {
			continue
		}
		transfers = append(transfers, t)
	}

	if !conversationExists && len(messages) == len(sn.Messages) && len(transfers) == len(sn.Transfers) {
		return sn
	}
	sn.Conversations = conversations
	sn.Messages = messages
	sn.Transfers = transfers
	return sn
}

// Since 用事件总线补齐断档：按序应用 seq 晚于当前的事件。
func (s *Store) Since(events []api.Event) {
	for _, ev := range events {
		s.Apply(ev)
	}
}

// Refresh 应用周期重载的 bootstrap 快照：seq 落后于当前进度时丢弃，
// 避免过期快照回滚已应用的实时事件；否则整体替换。
func (s *Store) Refresh(snapshot appruntime.BootstrapSnapshot, seq int64) {
	s.mu.Lock()
	if s.ready && seq < s.seq {
		s.mu.Unlock()
		return
	}
	s.snapshot = snapshot
	if seq > s.seq {
		s.seq = seq
	}
	s.ready = true
	s.mu.Unlock()
	s.bump()
}

// Ready 报告 bootstrap 快照是否已就绪（初始化成功前事件只在缓冲中）。
func (s *Store) Ready() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ready
}

// ChatWindow 是聊天历史窗口的内存态：older 分页、游标、加载/错误、
// 锚定标记（跳转到历史命中）与高亮消息。
type ChatWindow struct {
	ConversationID     string
	OlderMessages      []appruntime.MessageSnapshot
	HasMore            bool
	NextCursor         string
	Loading            bool
	Error              string
	Anchored           bool
	HighlightMessageID string
}

func (s *Store) ChatWindow() ChatWindow {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.chatWindow
}

func (s *Store) SetChatWindow(w ChatWindow) {
	s.mu.Lock()
	s.chatWindow = w
	s.mu.Unlock()
	s.bump()
}

// UpsertMessage 应用单条消息（如发送响应），不做 seq 门槛；归约语义同事件。
func (s *Store) UpsertMessage(m appruntime.MessageSnapshot) {
	s.mu.Lock()
	s.snapshot = applyMessage(s.snapshot, m)
	s.mu.Unlock()
	s.bump()
}

// UpsertConversation 覆盖单个会话快照（如标记已读响应），不做 seq 门槛。
func (s *Store) UpsertConversation(c appruntime.ConversationSnapshot) {
	if c.ConversationID == "" {
		return
	}
	s.mu.Lock()
	s.snapshot = upsertConversation(s.snapshot, c)
	s.mu.Unlock()
	s.bump()
}

// UpsertPeer 覆盖单个设备快照（如备注/置顶/手动添加响应），不做 seq 门槛。
func (s *Store) UpsertPeer(p appruntime.PeerSnapshot) {
	if p.DeviceID == "" {
		return
	}
	s.mu.Lock()
	s.snapshot = upsertPeer(s.snapshot, p)
	s.mu.Unlock()
	s.bump()
}

// UpsertPairing 覆盖单个配对快照（如配对命令响应），不做 seq 门槛。
func (s *Store) UpsertPairing(p appruntime.PairingSnapshot) {
	if p.PairingID == "" {
		return
	}
	s.mu.Lock()
	s.snapshot = upsertPairing(s.snapshot, p)
	s.mu.Unlock()
	s.bump()
}

// RemovePeer 移除设备并级联删除其会话与消息（如解除配对成功），不做 seq 门槛。
func (s *Store) RemovePeer(deviceID string) {
	if deviceID == "" {
		return
	}
	s.mu.Lock()
	s.snapshot = removePeer(s.snapshot, deviceID)
	s.mu.Unlock()
	s.bump()
}

// RemoveConversation 移除会话及其消息与传输记录（如删除会话成功），
// 不做 seq 门槛；匹配的聊天窗口与未读分界一并清空。
func (s *Store) RemoveConversation(conversationID string) {
	if conversationID == "" {
		return
	}
	s.mu.Lock()
	s.snapshot = removeConversation(s.snapshot, conversationID)
	if s.chatWindow.ConversationID == conversationID {
		s.chatWindow = ChatWindow{}
	}
	if s.unreadBoundary.ConversationID == conversationID {
		s.unreadBoundary = UnreadBoundary{}
	}
	s.mu.Unlock()
	s.bump()
}

// SetLocalDeviceName 覆盖快照本机名（保存设置成功后同步导航与设置侧栏）。
func (s *Store) SetLocalDeviceName(name string) {
	if name == "" {
		return
	}
	s.mu.Lock()
	s.snapshot.LocalDeviceName = name
	s.mu.Unlock()
	s.bump()
}

// UnreadBoundary 是选中未读会话时的「以下为新消息」分界（lastReadAt）。
// 与会话窗口分离：历史加载替换窗口不影响分界，标记已读成功后清除。
type UnreadBoundary struct {
	ConversationID string
	LastReadAt     string
}

// SetUnreadBoundary 覆盖未读分界（选中带未读会话时由协调器设置）。
func (s *Store) SetUnreadBoundary(b UnreadBoundary) {
	s.mu.Lock()
	changed := s.unreadBoundary != b
	s.unreadBoundary = b
	s.mu.Unlock()
	if changed {
		s.bump()
	}
}

func (s *Store) UnreadBoundary() UnreadBoundary {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unreadBoundary
}

// ClearUnreadBoundary 只清除指定会话的分界，串会话的已读响应不误清。
func (s *Store) ClearUnreadBoundary(conversationID string) {
	if conversationID == "" {
		return
	}
	s.mu.Lock()
	changed := s.unreadBoundary.ConversationID == conversationID
	if changed {
		s.unreadBoundary = UnreadBoundary{}
	}
	s.mu.Unlock()
	if changed {
		s.bump()
	}
}

// RemoveMessage 从快照与聊天窗口移除单条消息（删除落库成功后调用）。
func (s *Store) RemoveMessage(messageID string) {
	if messageID == "" {
		return
	}
	s.mu.Lock()
	messages := make([]appruntime.MessageSnapshot, 0, len(s.snapshot.Messages))
	for _, m := range s.snapshot.Messages {
		if m.MessageID != messageID {
			messages = append(messages, m)
		}
	}
	s.snapshot.Messages = messages
	if len(s.chatWindow.OlderMessages) > 0 {
		older := make([]appruntime.MessageSnapshot, 0, len(s.chatWindow.OlderMessages))
		for _, m := range s.chatWindow.OlderMessages {
			if m.MessageID != messageID {
				older = append(older, m)
			}
		}
		s.chatWindow.OlderMessages = older
	}
	s.mu.Unlock()
	s.bump()
}

// SetCopiedMessage 记录「已复制」提示的消息与时间；视图按时间窗自行过期。
func (s *Store) SetCopiedMessage(messageID string, at time.Time) {
	s.mu.Lock()
	s.copiedMessage = messageID
	s.copiedAt = at
	s.mu.Unlock()
	s.bump()
}

func (s *Store) CopiedMessage() (string, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.copiedMessage, s.copiedAt
}

// SetSyncError 记录/清空静默刷新错误提示。
func (s *Store) SetSyncError(msg string) {
	s.mu.Lock()
	changed := s.syncError != msg
	s.syncError = msg
	s.mu.Unlock()
	if changed {
		s.bump()
	}
}

func (s *Store) SyncError() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.syncError
}

func (s *Store) Snapshot() appruntime.BootstrapSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot
}

func (s *Store) CurrentSeq() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seq
}

func (s *Store) RecentEvents() []api.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	events := make([]api.Event, len(s.recent))
	copy(events, s.recent)
	return events
}

func (s *Store) Version() *ui.Signal[int] { return s.version }

func (s *Store) SetUpdateStatus(note string) {
	s.mu.Lock()
	s.updateNote = note
	s.mu.Unlock()
	s.bump()
}

func (s *Store) UpdateStatus() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.updateNote
}

// bump 把刷新转交给主线程回调；窗口尚未创建时事件仅入快照，首帧自行读取。
func (s *Store) bump() {
	s.mu.Lock()
	fn := s.invalidate
	s.mu.Unlock()
	if fn != nil {
		fn()
	}
}
