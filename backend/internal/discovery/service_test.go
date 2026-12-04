package discovery

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"
)

func TestAnnouncementRoundTripPreservesDeviceNameAndPort(t *testing.T) {
	src := Announcement{
		ProtocolVersion: "2",
		DeviceID:        "dev-1",
		DeviceName:      "office-pc",
		AgentTCPPort:    19090,
	}

	data, err := Encode(src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := Decode(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got.DeviceName != src.DeviceName || got.AgentTCPPort != src.AgentTCPPort {
		t.Fatalf("unexpected decode result: %#v", got)
	}
}

func TestRunnerBroadcastOnceSendsAnnouncement(t *testing.T) {
	listener, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("unexpected listen error: %v", err)
	}
	defer listener.Close()

	runner := NewRunner(RunnerOptions{
		BroadcastAddr: listener.LocalAddr().String(),
		LocalAnnouncement: Announcement{
			ProtocolVersion: "2",
			DeviceID:        "local-1",
			DeviceName:      "我的电脑",
			AgentTCPPort:    19090,
		},
	})
	defer runner.Close()

	if err := runner.BroadcastOnce(); err != nil {
		t.Fatalf("unexpected broadcast error: %v", err)
	}

	buffer := make([]byte, 1024)
	if err := listener.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatalf("unexpected deadline error: %v", err)
	}

	size, _, err := listener.ReadFrom(buffer)
	if err != nil {
		t.Fatalf("unexpected read error: %v", err)
	}

	got, err := Decode(buffer[:size])
	if err != nil {
		t.Fatalf("unexpected decode error: %v", err)
	}
	if got.DeviceID != "local-1" || got.DeviceName != "我的电脑" {
		t.Fatalf("unexpected announcement: %#v", got)
	}
}

func TestRunnerStartReceivesAnnouncements(t *testing.T) {
	received := make(chan Announcement, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runner := NewRunner(RunnerOptions{
		ListenAddr: ":0",
		Interval:   time.Hour,
		LocalAnnouncement: Announcement{
			ProtocolVersion: "2",
			DeviceID:        "local-1",
			DeviceName:      "我的电脑",
			AgentTCPPort:    19090,
		},
		OnAnnouncement: func(announcement Announcement, _ string, _ time.Time) {
			received <- announcement
		},
	})
	defer runner.Close()

	if err := runner.Start(ctx); err != nil {
		t.Fatalf("unexpected start error: %v", err)
	}

	conn, err := net.Dial("udp4", runner.ListenAddr())
	if err != nil {
		t.Fatalf("unexpected dial error: %v", err)
	}
	defer conn.Close()

	payload, err := Encode(Announcement{
		ProtocolVersion: "2",
		DeviceID:        "peer-1",
		DeviceName:      "会议室电脑",
		AgentTCPPort:    19090,
	})
	if err != nil {
		t.Fatalf("unexpected encode error: %v", err)
	}

	if _, err := conn.Write(payload); err != nil {
		t.Fatalf("unexpected write error: %v", err)
	}

	select {
	case announcement := <-received:
		if announcement.DeviceID != "peer-1" {
			t.Fatalf("unexpected announcement: %#v", announcement)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected announcement callback")
	}
}

func TestRegistryUpsertUsesAnnouncementPortAsPeerEndpoint(t *testing.T) {
	registry := NewRegistry()

	record := registry.Upsert(Announcement{
		ProtocolVersion: "2",
		DeviceID:        "peer-1",
		DeviceName:      "meeting-room",
		AgentTCPPort:    52351,
	}, "192.168.1.20:61123", time.Date(2026, 4, 12, 8, 0, 0, 0, time.UTC))

	if record.LastKnownAddr != "192.168.1.20:52351" {
		t.Fatalf("expected peer endpoint to use announced tcp port, got %#v", record)
	}
}

func TestRegistryListMarksExpiredPeerOffline(t *testing.T) {
	registry := NewRegistry()
	now := time.Now().UTC()

	registry.Upsert(Announcement{
		ProtocolVersion: "2",
		DeviceID:        "peer-old",
		DeviceName:      "old-peer",
		AgentTCPPort:    52351,
	}, "192.168.1.20:61123", now.Add(-10*time.Second))
	registry.Upsert(Announcement{
		ProtocolVersion: "2",
		DeviceID:        "peer-fresh",
		DeviceName:      "fresh-peer",
		AgentTCPPort:    52352,
	}, "192.168.1.21:61124", now)

	records := registry.List()
	if len(records) != 2 {
		t.Fatalf("expected two peers, got %#v", records)
	}

	byID := make(map[string]PeerRecord, len(records))
	for _, record := range records {
		byID[record.DeviceID] = record
	}
	if byID["peer-old"].Online || byID["peer-old"].Reachable {
		t.Fatalf("expected expired peer to be offline, got %#v", byID["peer-old"])
	}
	if !byID["peer-fresh"].Online || !byID["peer-fresh"].Reachable {
		t.Fatalf("expected fresh peer to stay reachable, got %#v", byID["peer-fresh"])
	}
}

func TestRegistryMarkDirectActiveKeepsPeerReachableWithoutFreshBroadcast(t *testing.T) {
	registry := NewRegistry()
	now := time.Now().UTC()

	registry.Upsert(Announcement{
		ProtocolVersion: "2",
		DeviceID:        "peer-1",
		DeviceName:      "peer-one",
		AgentTCPPort:    19090,
	}, "192.168.1.20:52351", now.Add(-10*time.Second))

	registry.MarkDirectActive("peer-1", "", 0, now)

	records := registry.List()
	if len(records) != 1 {
		t.Fatalf("expected one peer, got %#v", records)
	}
	if records[0].Online {
		t.Fatalf("expected peer to be offline after discovery ttl, got %#v", records[0])
	}
	if !records[0].Reachable {
		t.Fatalf("expected direct activity to keep peer reachable, got %#v", records[0])
	}
}

func TestRegistryKeepsRecoveredPeerReachablePastDiscoveryTTL(t *testing.T) {
	registry := NewRegistry()
	now := time.Now().UTC()

	registry.Upsert(Announcement{
		ProtocolVersion: "2",
		DeviceID:        "peer-3",
		DeviceName:      "peer-three",
		AgentTCPPort:    19090,
	}, "192.168.1.30:52351", now.Add(-10*time.Second))
	registry.MarkReachable("peer-3", false)
	registry.MarkDirectActive("peer-3", "", 0, now.Add(-30*time.Second))

	records := registry.List()
	if len(records) != 1 {
		t.Fatalf("expected one peer, got %#v", records)
	}
	if records[0].Online {
		t.Fatalf("expected peer to stay offline, got %#v", records[0])
	}
	if !records[0].Reachable {
		t.Fatalf("expected recovered peer to stay reachable while direct activity is still fresh, got %#v", records[0])
	}
}

func TestRegistryRecoveredPeerReachabilityExpiresAfterDirectTTL(t *testing.T) {
	registry := NewRegistry()
	now := time.Now().UTC()

	registry.Upsert(Announcement{
		ProtocolVersion: "2",
		DeviceID:        "peer-4",
		DeviceName:      "peer-four",
		AgentTCPPort:    19090,
	}, "192.168.1.40:52351", now.Add(-10*time.Second))
	registry.MarkReachable("peer-4", false)
	registry.MarkDirectActive("peer-4", "", 0, now.Add(-directReachabilityTTL-time.Second))

	records := registry.List()
	if len(records) != 1 {
		t.Fatalf("expected one peer, got %#v", records)
	}
	if records[0].Reachable {
		t.Fatalf("expected recovered peer to expire after direct ttl, got %#v", records[0])
	}
}

func TestRegistryFreshBroadcastDoesNotOverrideDirectFailureState(t *testing.T) {
	registry := NewRegistry()
	now := time.Now().UTC()

	registry.Upsert(Announcement{
		ProtocolVersion: "2",
		DeviceID:        "peer-5",
		DeviceName:      "peer-five",
		AgentTCPPort:    19090,
	}, "192.168.1.50:52351", now.Add(-2*time.Second))
	registry.MarkDirectActive("peer-5", "192.168.1.50:19090", 19090, now.Add(-time.Second))
	registry.MarkReachable("peer-5", false)

	registry.Upsert(Announcement{
		ProtocolVersion: "2",
		DeviceID:        "peer-5",
		DeviceName:      "peer-five",
		AgentTCPPort:    19090,
	}, "192.168.1.50:52351", now)

	records := registry.List()
	if len(records) != 1 {
		t.Fatalf("expected one peer, got %#v", records)
	}
	if !records[0].Online {
		t.Fatalf("expected peer to stay online after fresh broadcast, got %#v", records[0])
	}
	if records[0].Reachable {
		t.Fatalf("expected direct failure state to survive broadcast refresh, got %#v", records[0])
	}
}

func TestRegistryMarkDirectActiveNeedsKnownEndpointToReportReachable(t *testing.T) {
	registry := NewRegistry()
	now := time.Now().UTC()

	registry.MarkDirectActive("peer-2", "", 0, now)

	records := registry.List()
	if len(records) != 1 {
		t.Fatalf("expected one peer, got %#v", records)
	}
	if records[0].Reachable {
		t.Fatalf("expected peer without endpoint to stay unreachable, got %#v", records[0])
	}
}

func TestDirectedBroadcastComputesSubnetAddress(t *testing.T) {
	cases := []struct {
		ip     string
		mask   string
		expect string
	}{
		{"192.168.1.10", "255.255.255.0", "192.168.1.255"},
		{"10.0.5.7", "255.255.0.0", "10.0.255.255"},
		{"172.16.31.4", "255.255.255.128", "172.16.31.127"},
	}
	for _, tc := range cases {
		ip := net.ParseIP(tc.ip).To4()
		mask := net.IPMask(net.ParseIP(tc.mask).To4())
		got := directedBroadcast(ip, mask)
		if got == nil || got.String() != tc.expect {
			t.Fatalf("directedBroadcast(%s/%s) = %v, want %s", tc.ip, tc.mask, got, tc.expect)
		}
	}
}

func TestAutoBroadcastTargetsIncludesSubnetsAndLimitedBroadcast(t *testing.T) {
	runner := NewRunner(RunnerOptions{
		ListenAddr: ":19091",
		InterfaceAddrs: func() []net.Addr {
			return []net.Addr{
				&net.IPNet{IP: net.ParseIP("192.168.1.10").To4(), Mask: net.CIDRMask(24, 32)},
				&net.IPNet{IP: net.ParseIP("10.0.5.7").To4(), Mask: net.CIDRMask(16, 32)},
				&net.IPNet{IP: net.ParseIP("192.168.1.10").To4(), Mask: net.CIDRMask(24, 32)},
				&net.IPNet{IP: net.ParseIP("127.0.0.1").To4(), Mask: net.CIDRMask(8, 32)},
			}
		},
	})

	targets := runner.broadcastTargets()
	want := map[string]bool{
		"192.168.1.255:19091":   false,
		"10.0.255.255:19091":    false,
		"255.255.255.255:19091": false,
	}
	for _, target := range targets {
		if _, ok := want[target]; !ok {
			t.Fatalf("unexpected target %s in %v", target, targets)
		}
		if want[target] {
			t.Fatalf("duplicate target %s in %v", target, targets)
		}
		want[target] = true
	}
	for target, seen := range want {
		if !seen {
			t.Fatalf("missing target %s in %v", target, targets)
		}
	}
	if len(targets) != len(want) {
		t.Fatalf("expected %d targets, got %v", len(want), targets)
	}
}

func TestRunnerStartBroadcastsWithoutExplicitBroadcastAddr(t *testing.T) {
	listener, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("unexpected listen error: %v", err)
	}
	defer listener.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runner := NewRunner(RunnerOptions{
		ListenAddr: ":0",
		Interval:   time.Hour,
		BroadcastTargets: func() []string {
			return []string{listener.LocalAddr().String()}
		},
		LocalAnnouncement: Announcement{
			ProtocolVersion: SupportedProtocolVersion,
			DeviceID:        "local-1",
			DeviceName:      "我的电脑",
			AgentTCPPort:    19090,
		},
	})
	defer runner.Close()

	if err := runner.Start(ctx); err != nil {
		t.Fatalf("unexpected start error: %v", err)
	}

	if err := listener.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("unexpected deadline error: %v", err)
	}
	buffer := make([]byte, 1024)
	size, _, err := listener.ReadFrom(buffer)
	if err != nil {
		t.Fatalf("expected immediate broadcast with automatic targets: %v", err)
	}
	announcement, err := Decode(buffer[:size])
	if err != nil {
		t.Fatalf("unexpected decode error: %v", err)
	}
	if announcement.DeviceID != "local-1" {
		t.Fatalf("unexpected announcement: %#v", announcement)
	}
}

func TestExplicitBroadcastAddrOverridesAutomaticTargets(t *testing.T) {
	runner := NewRunner(RunnerOptions{
		ListenAddr:    ":19091",
		BroadcastAddr: "127.0.0.1:52362",
	})
	targets := runner.broadcastTargets()
	if len(targets) != 1 || targets[0] != "127.0.0.1:52362" {
		t.Fatalf("expected explicit target only, got %v", targets)
	}
}

func TestJitteredIntervalStaysWithinBounds(t *testing.T) {
	runner := NewRunner(RunnerOptions{Interval: 2 * time.Second})
	for i := 0; i < 20; i++ {
		got := runner.jitteredInterval()
		if got < 1600*time.Millisecond || got > 2400*time.Millisecond {
			t.Fatalf("jittered interval out of bounds: %s", got)
		}
	}
}

func TestPruneRemovesStalePeersButKeepsDirectActivity(t *testing.T) {
	registry := NewRegistry()
	now := time.Now().UTC()

	registry.Upsert(Announcement{ProtocolVersion: SupportedProtocolVersion, DeviceID: "stale", DeviceName: "stale", AgentTCPPort: 19090}, "192.168.1.10:19090", now.Add(-11*time.Minute))
	registry.Upsert(Announcement{ProtocolVersion: SupportedProtocolVersion, DeviceID: "fresh", DeviceName: "fresh", AgentTCPPort: 19090}, "192.168.1.11:19090", now.Add(-time.Minute))
	registry.MarkDirectActive("direct", "192.168.1.12:19090", 19090, now.Add(-time.Minute))

	removed := registry.Prune(10*time.Minute, now)
	if len(removed) != 1 || removed[0] != "stale" {
		t.Fatalf("expected only stale removed, got %v", removed)
	}
	if _, ok := registry.Get("fresh"); !ok {
		t.Fatal("expected fresh peer to remain")
	}
	if _, ok := registry.Get("direct"); !ok {
		t.Fatal("expected direct peer to remain")
	}
}

func TestRegistryMarksIncompatibleAnnouncement(t *testing.T) {
	registry := NewRegistry()
	record := registry.Upsert(Announcement{ProtocolVersion: "1", DeviceID: "old", DeviceName: "old", AgentTCPPort: 19090}, "192.168.1.10:19090", time.Now().UTC())
	if record.Compatible {
		t.Fatal("expected v1 announcement to be incompatible")
	}
	if record.Reachable {
		t.Fatal("expected incompatible peer to be unreachable")
	}
}

func TestBroadcastLoopReactsToTargetChange(t *testing.T) {
	first, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("unexpected listen error: %v", err)
	}
	defer first.Close()
	second, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("unexpected listen error: %v", err)
	}
	defer second.Close()

	var mu sync.Mutex
	current := first.LocalAddr().String()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runner := NewRunner(RunnerOptions{
		ListenAddr: ":0",
		Interval:   time.Hour,
		BroadcastTargets: func() []string {
			mu.Lock()
			defer mu.Unlock()
			return []string{current}
		},
		LocalAnnouncement: Announcement{
			ProtocolVersion: SupportedProtocolVersion,
			DeviceID:        "local-1",
			DeviceName:      "我的电脑",
			AgentTCPPort:    19090,
		},
	})
	runner.changeInterval = 50 * time.Millisecond
	defer runner.Close()
	if err := runner.Start(ctx); err != nil {
		t.Fatalf("unexpected start error: %v", err)
	}

	buffer := make([]byte, 1024)
	if err := first.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("unexpected deadline error: %v", err)
	}
	if _, _, err := first.ReadFrom(buffer); err != nil {
		t.Fatalf("expected initial broadcast: %v", err)
	}

	mu.Lock()
	current = second.LocalAddr().String()
	mu.Unlock()

	if err := second.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("unexpected deadline error: %v", err)
	}
	if _, _, err := second.ReadFrom(buffer); err != nil {
		t.Fatalf("expected immediate rebroadcast after target change: %v", err)
	}
}

func TestRunnerSetLocalDeviceNameBroadcastsNewName(t *testing.T) {
	listener, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("unexpected listen error: %v", err)
	}
	defer listener.Close()

	runner := NewRunner(RunnerOptions{
		BroadcastAddr: listener.LocalAddr().String(),
		LocalAnnouncement: Announcement{
			ProtocolVersion: "2",
			DeviceID:        "local-1",
			DeviceName:      "旧名字",
			AgentTCPPort:    19090,
		},
	})
	defer runner.Close()

	runner.SetLocalDeviceName("新名字")

	buffer := make([]byte, 1024)
	if err := listener.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatalf("unexpected deadline error: %v", err)
	}
	size, _, err := listener.ReadFrom(buffer)
	if err != nil {
		t.Fatalf("expected broadcast with renamed device, got read error: %v", err)
	}

	got, err := Decode(buffer[:size])
	if err != nil {
		t.Fatalf("unexpected decode error: %v", err)
	}
	if got.DeviceID != "local-1" || got.DeviceName != "新名字" {
		t.Fatalf("unexpected announcement after rename: %#v", got)
	}
}
