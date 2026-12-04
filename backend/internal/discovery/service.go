package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const SupportedProtocolVersion = "2"

type Announcement struct {
	ProtocolVersion string `json:"protocolVersion"`
	DeviceID        string `json:"deviceId"`
	DeviceName      string `json:"deviceName"`
	AgentTCPPort    int    `json:"agentTcpPort"`
}

type PeerRecord struct {
	DeviceID               string    `json:"deviceId"`
	DeviceName             string    `json:"deviceName"`
	AgentTCPPort           int       `json:"agentTcpPort"`
	ProtocolVersion        string    `json:"protocolVersion,omitempty"`
	Compatible             bool      `json:"compatible"`
	LastKnownAddr          string    `json:"lastKnownAddr,omitempty"`
	PinnedFingerprint      string    `json:"pinnedFingerprint,omitempty"`
	Online                 bool      `json:"online"`
	Reachable              bool      `json:"reachable"`
	Trusted                bool      `json:"trusted"`
	DiscoverySource        string    `json:"discoverySource"`
	LastSeenAt             time.Time `json:"lastSeenAt"`
	LastDirectActiveAt     time.Time `json:"lastDirectActiveAt"`
	ReachabilitySuppressed bool      `json:"-"`
}

const peerTTL = 6 * time.Second
const directReachabilityTTL = 2 * time.Minute

type Registry struct {
	mu    sync.RWMutex
	peers map[string]PeerRecord
}

type RunnerOptions struct {
	ListenAddr        string
	BroadcastAddr     string
	Interval          time.Duration
	LocalAnnouncement Announcement
	OnAnnouncement    func(announcement Announcement, addr string, seenAt time.Time)
	InterfaceAddrs    func() []net.Addr
	BroadcastTargets  func() []string
}

type Runner struct {
	options        RunnerOptions
	listenConn     net.PacketConn
	broadcastConn  net.PacketConn
	changeInterval time.Duration
	once           sync.Once

	announcementMu    sync.RWMutex
	localAnnouncement Announcement
}

func NewRegistry() *Registry {
	return &Registry{
		peers: make(map[string]PeerRecord),
	}
}

func NewRunner(options RunnerOptions) *Runner {
	if options.ListenAddr == "" {
		options.ListenAddr = ":19091"
	}
	if options.Interval <= 0 {
		options.Interval = 2 * time.Second
	}

	return &Runner{
		options:           options,
		changeInterval:    5 * time.Second,
		localAnnouncement: options.LocalAnnouncement,
	}
}

func (r *Runner) localAnnouncementSnapshot() Announcement {
	r.announcementMu.RLock()
	defer r.announcementMu.RUnlock()
	return r.localAnnouncement
}

func (r *Runner) SetLocalDeviceName(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}

	r.announcementMu.Lock()
	r.localAnnouncement.DeviceName = name
	r.announcementMu.Unlock()

	_ = r.BroadcastOnce()
}

func Encode(a Announcement) ([]byte, error) {
	return json.Marshal(a)
}

func Decode(data []byte) (Announcement, error) {
	var announcement Announcement
	err := json.Unmarshal(data, &announcement)
	return announcement, err
}

func (r *Registry) Upsert(announcement Announcement, addr string, seenAt time.Time) PeerRecord {
	r.mu.Lock()
	defer r.mu.Unlock()

	record := r.peers[announcement.DeviceID]
	record.DeviceID = announcement.DeviceID
	record.DeviceName = announcement.DeviceName
	record.AgentTCPPort = announcement.AgentTCPPort
	record.ProtocolVersion = announcement.ProtocolVersion
	record.Compatible = announcement.ProtocolVersion == SupportedProtocolVersion
	record.LastKnownAddr = resolvePeerAddr(announcement, addr)
	record.Online = true
	if record.Compatible && !record.ReachabilitySuppressed {
		record.Reachable = record.LastKnownAddr != ""
	}
	record.DiscoverySource = "broadcast"
	record.LastSeenAt = seenAt.UTC()
	r.peers[announcement.DeviceID] = record
	return record
}

func (r *Registry) UpsertDirect(announcement Announcement, addr string, seenAt time.Time) PeerRecord {
	r.mu.Lock()
	defer r.mu.Unlock()

	record := r.peers[announcement.DeviceID]
	record.DeviceID = announcement.DeviceID
	record.DeviceName = announcement.DeviceName
	record.AgentTCPPort = announcement.AgentTCPPort
	record.ProtocolVersion = announcement.ProtocolVersion
	record.Compatible = announcement.ProtocolVersion == SupportedProtocolVersion
	record.LastKnownAddr = strings.TrimSpace(addr)
	record.Online = true
	record.Reachable = record.Compatible && record.LastKnownAddr != ""
	record.ReachabilitySuppressed = false
	record.DiscoverySource = "manual"
	record.LastSeenAt = seenAt.UTC()
	record.LastDirectActiveAt = seenAt.UTC()
	r.peers[announcement.DeviceID] = record
	return record
}

func (r *Registry) Prune(olderThan time.Duration, now time.Time) []string {
	if olderThan <= 0 {
		return nil
	}
	cutoff := now.UTC().Add(-olderThan)

	r.mu.Lock()
	defer r.mu.Unlock()

	var removed []string
	for deviceID, record := range r.peers {
		lastSeen := record.LastSeenAt
		if record.LastDirectActiveAt.After(lastSeen) {
			lastSeen = record.LastDirectActiveAt
		}
		if lastSeen.IsZero() || lastSeen.Before(cutoff) {
			delete(r.peers, deviceID)
			removed = append(removed, deviceID)
		}
	}
	sort.Strings(removed)
	return removed
}

func (r *Registry) MarkReachable(deviceID string, reachable bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	record, ok := r.peers[deviceID]
	if !ok {
		return
	}

	record.Reachable = reachable
	if !reachable {
		record.ReachabilitySuppressed = true
		record.LastDirectActiveAt = time.Time{}
	} else {
		record.ReachabilitySuppressed = false
		record.Reachable = record.LastKnownAddr != ""
	}
	r.peers[deviceID] = record
}

func (r *Registry) MarkDirectActive(deviceID string, addr string, agentTCPPort int, seenAt time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()

	record := r.peers[deviceID]
	record.DeviceID = deviceID
	if strings.TrimSpace(addr) != "" {
		record.LastKnownAddr = strings.TrimSpace(addr)
	}
	if agentTCPPort > 0 {
		record.AgentTCPPort = agentTCPPort
	}
	record.LastDirectActiveAt = seenAt.UTC()
	record.ReachabilitySuppressed = false
	if record.DiscoverySource == "" {
		record.DiscoverySource = "direct"
	}
	record.Reachable = record.LastKnownAddr != ""
	r.peers[deviceID] = record
}

func (r *Registry) Get(deviceID string) (PeerRecord, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	record, ok := r.peers[deviceID]
	return record, ok
}

func (r *Registry) Snapshot(deviceID string, now time.Time) (PeerRecord, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	record, ok := r.peers[deviceID]
	if !ok {
		return PeerRecord{}, false
	}
	return projectPeerRecord(record, now.UTC()), true
}

func (r *Registry) List() []PeerRecord {
	r.mu.RLock()
	defer r.mu.RUnlock()

	peers := make([]PeerRecord, 0, len(r.peers))
	now := time.Now().UTC()
	for _, peer := range r.peers {
		peers = append(peers, projectPeerRecord(peer, now))
	}

	sort.Slice(peers, func(i int, j int) bool {
		if peers[i].DeviceName == peers[j].DeviceName {
			return peers[i].DeviceID < peers[j].DeviceID
		}
		return peers[i].DeviceName < peers[j].DeviceName
	})

	return peers
}

func projectPeerRecord(peer PeerRecord, now time.Time) PeerRecord {
	peer.Online = !peer.LastSeenAt.IsZero() && now.Sub(peer.LastSeenAt) <= peerTTL
	broadcastReachable := peer.Online && peer.LastKnownAddr != ""
	directReachable := peer.LastKnownAddr != "" &&
		!peer.LastDirectActiveAt.IsZero() &&
		now.Sub(peer.LastDirectActiveAt) <= directReachabilityTTL
	if peer.ReachabilitySuppressed {
		peer.Reachable = directReachable
	} else {
		peer.Reachable = broadcastReachable || directReachable
	}
	if !peer.Compatible && peer.ProtocolVersion != "" {
		peer.Reachable = false
	}
	return peer
}

func (r *Runner) Start(ctx context.Context) error {
	listenConn, err := net.ListenPacket("udp4", r.options.ListenAddr)
	if err != nil {
		return err
	}
	r.listenConn = listenConn

	go r.readLoop()
	go r.broadcastLoop(ctx)

	go func() {
		<-ctx.Done()
		_ = r.Close()
	}()

	return nil
}

func (r *Runner) ListenAddr() string {
	if r.listenConn == nil {
		return r.options.ListenAddr
	}
	return r.listenConn.LocalAddr().String()
}

func (r *Runner) BroadcastOnce() error {
	targets := r.broadcastTargets()
	if len(targets) == 0 {
		return errors.New("no broadcast targets")
	}

	if r.broadcastConn == nil {
		conn, err := net.ListenPacket("udp4", ":0")
		if err != nil {
			return err
		}
		r.broadcastConn = conn
	}

	payload, err := Encode(r.localAnnouncementSnapshot())
	if err != nil {
		return err
	}

	var sendErrs []error
	for _, target := range targets {
		addr, err := net.ResolveUDPAddr("udp4", target)
		if err != nil {
			sendErrs = append(sendErrs, fmt.Errorf("resolve broadcast target %s: %w", target, err))
			continue
		}
		if _, err := r.broadcastConn.WriteTo(payload, addr); err != nil {
			sendErrs = append(sendErrs, fmt.Errorf("broadcast %s: %w", target, err))
		}
	}
	return errors.Join(sendErrs...)
}

func (r *Runner) broadcastTargets() []string {
	if r.options.BroadcastTargets != nil {
		return r.options.BroadcastTargets()
	}
	if explicit := strings.TrimSpace(r.options.BroadcastAddr); explicit != "" {
		return []string{explicit}
	}
	return targetsFromAddrs(r.interfaceAddrs(), listenPort(r.options.ListenAddr))
}

func (r *Runner) interfaceAddrs() []net.Addr {
	if r.options.InterfaceAddrs != nil {
		return r.options.InterfaceAddrs()
	}
	addresses := make([]net.Addr, 0, 8)
	interfaces, err := net.Interfaces()
	if err != nil {
		return addresses
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		addresses = append(addresses, addrs...)
	}
	return addresses
}

func targetsFromAddrs(addrs []net.Addr, port string) []string {
	seen := make(map[string]struct{})
	targets := make([]string, 0, 6)
	add := func(host string) {
		address := net.JoinHostPort(host, port)
		if _, ok := seen[address]; ok {
			return
		}
		seen[address] = struct{}{}
		targets = append(targets, address)
	}

	for _, address := range addrs {
		ipnet, ok := address.(*net.IPNet)
		if !ok {
			continue
		}
		ip := ipnet.IP.To4()
		if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			continue
		}
		if broadcast := directedBroadcast(ip, ipnet.Mask); broadcast != nil {
			add(broadcast.String())
		}
	}

	add("255.255.255.255")
	sort.Strings(targets)
	return targets
}

func directedBroadcast(ip net.IP, mask net.IPMask) net.IP {
	ip4 := ip.To4()
	if ip4 == nil {
		return nil
	}
	mask4 := mask
	if len(mask4) == net.IPv6len {
		mask4 = mask4[12:]
	}
	if len(mask4) != net.IPv4len {
		return nil
	}

	broadcast := make(net.IP, net.IPv4len)
	for i := 0; i < net.IPv4len; i++ {
		broadcast[i] = ip4[i] | ^mask4[i]
	}
	return broadcast
}

func listenPort(listenAddr string) string {
	_, port, err := net.SplitHostPort(listenAddr)
	if err != nil || strings.TrimSpace(port) == "" {
		return "19091"
	}
	return port
}

func (r *Runner) jitteredInterval() time.Duration {
	base := r.options.Interval
	if base <= 0 {
		base = 2 * time.Second
	}
	return time.Duration(float64(base) * (0.8 + 0.4*rand.Float64()))
}

func (r *Runner) targetSignature() string {
	return strings.Join(r.broadcastTargets(), "|")
}

func (r *Runner) Close() error {
	var closeErr error
	r.once.Do(func() {
		if r.listenConn != nil {
			closeErr = r.listenConn.Close()
		}
		if r.broadcastConn != nil {
			if err := r.broadcastConn.Close(); closeErr == nil {
				closeErr = err
			}
		}
	})
	return closeErr
}

func (r *Runner) broadcastLoop(ctx context.Context) {
	changeInterval := r.changeInterval
	if changeInterval <= 0 {
		changeInterval = 5 * time.Second
	}
	changeTicker := time.NewTicker(changeInterval)
	defer changeTicker.Stop()

	lastSignature := r.targetSignature()
	_ = r.BroadcastOnce()

	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(r.jitteredInterval()):
			_ = r.BroadcastOnce()
		case <-changeTicker.C:
			signature := r.targetSignature()
			if signature != lastSignature {
				lastSignature = signature
				_ = r.BroadcastOnce()
			}
		}
	}
}

func (r *Runner) readLoop() {
	buffer := make([]byte, 2048)
	for {
		size, addr, err := r.listenConn.ReadFrom(buffer)
		if err != nil {
			return
		}

		announcement, err := Decode(buffer[:size])
		if err != nil {
			continue
		}
		if announcement.DeviceID == r.localAnnouncementSnapshot().DeviceID {
			continue
		}
		if r.options.OnAnnouncement != nil {
			r.options.OnAnnouncement(announcement, addr.String(), time.Now().UTC())
		}
	}
}

func resolvePeerAddr(announcement Announcement, addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return net.JoinHostPort(host, strconv.Itoa(announcement.AgentTCPPort))
}
