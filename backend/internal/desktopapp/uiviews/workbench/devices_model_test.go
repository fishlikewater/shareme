package workbench

import (
	"testing"
	"time"

	appruntime "shareme/backend/internal/app"
)

func TestBuildDeviceItemsFiltersTrustedAndSorts(t *testing.T) {
	sn := appruntime.BootstrapSnapshot{
		Peers: []appruntime.PeerSnapshot{
			{DeviceID: "d-untrusted", DeviceName: "待配对", Reachable: true},
			{DeviceID: "d-offline", DeviceName: "离线机", Trusted: true},
			{DeviceID: "d-pin", DeviceName: "置顶机", Trusted: true, Pinned: true, Reachable: true},
			{DeviceID: "d-b", DeviceName: "B机", Trusted: true, Reachable: true},
			{DeviceID: "d-a", DeviceName: "A机", Trusted: true, Reachable: true},
			{DeviceID: "d-remote", DeviceName: "", Trusted: true, Reachable: false},
		},
		Conversations: []appruntime.ConversationSnapshot{
			{ConversationID: "c1", PeerDeviceID: "d-a"},
			{ConversationID: "c2", PeerDeviceID: "d-a"},
			{ConversationID: "c3", PeerDeviceID: "d-pin"},
		},
	}

	items := BuildDeviceItems(sn, true)
	got := make([]string, len(items))
	for i, item := range items {
		got[i] = item.DeviceID
	}
	// 置顶优先；可信可达按名称；离线（不可达）在后按名称（字节序，含 ASCII
	// 回退名）；未可信被过滤。
	want := []string{"d-pin", "d-a", "d-b", "d-remote", "d-offline"}
	if len(got) != len(want) {
		t.Fatalf("device count = %d (%v), want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("device order = %v, want %v", got, want)
		}
	}

	if items[1].SessionCount != 2 || items[2].SessionCount != 0 || items[0].SessionCount != 1 {
		t.Fatalf("session counts = %d/%d/%d, want 2/0/1", items[1].SessionCount, items[2].SessionCount, items[0].SessionCount)
	}
	if items[1].DisplayName != "A机" || items[1].ShortName != "A机" {
		t.Fatalf("display/short = %q/%q", items[1].DisplayName, items[1].ShortName)
	}
	if items[3].DisplayName != "d-remote" {
		t.Fatalf("empty name must fall back to device id, got %q", items[3].DisplayName)
	}

	// 非 trustedOnly 时包含未可信设备，且未可信可达排在可信离线之前。
	items = BuildDeviceItems(sn, false)
	order := make(map[string]int, len(items))
	for i, item := range items {
		order[item.DeviceID] = i
	}
	if _, ok := order["d-untrusted"]; !ok {
		t.Fatalf("untrusted device missing when trustedOnly=false")
	}
	if order["d-untrusted"] > order["d-offline"] {
		t.Fatalf("reachable untrusted must rank before trusted offline: %v", order)
	}
}

func TestPairingForPeerPriority(t *testing.T) {
	pairings := []appruntime.PairingSnapshot{
		{PairingID: "p-old-pending", PeerDeviceID: "peer-1", Status: "pending", ExpiresAt: "2026-12-10T10:00:00Z"},
		{PairingID: "p-expired", PeerDeviceID: "peer-1", Status: "expired", ExpiresAt: "2026-12-10T11:00:00Z"},
		{PairingID: "p-other", PeerDeviceID: "peer-2", Status: "confirmed"},
	}
	got, ok := pairingForPeer(pairings, "peer-1")
	if !ok || got.PairingID != "p-old-pending" {
		t.Fatalf("pending must beat expired, got %+v ok=%v", got, ok)
	}

	pairings = append(pairings,
		appruntime.PairingSnapshot{PairingID: "p-new-pending", PeerDeviceID: "peer-1", Status: "pending", ExpiresAt: "2026-12-10T10:01:30Z"},
		appruntime.PairingSnapshot{PairingID: "p-rejected", PeerDeviceID: "peer-1", Status: "rejected", ExpiresAt: "2026-12-10T10:02:00Z"},
	)
	got, _ = pairingForPeer(pairings, "peer-1")
	if got.PairingID != "p-new-pending" {
		t.Fatalf("same priority must take latest expiry, got %q", got.PairingID)
	}

	pairings = append(pairings,
		appruntime.PairingSnapshot{PairingID: "p-confirmed", PeerDeviceID: "peer-1", Status: "confirmed", ExpiresAt: "2026-12-10T09:00:00Z"},
	)
	got, _ = pairingForPeer(pairings, "peer-1")
	if got.PairingID != "p-confirmed" {
		t.Fatalf("confirmed must win regardless of expiry, got %q", got.PairingID)
	}

	if _, ok := pairingForPeer(pairings, "peer-3"); ok {
		t.Fatalf("unknown peer must not match")
	}
}

func TestFormatPairingRemaining(t *testing.T) {
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		expiresAt string
		want      string
	}{
		{"2026-12-10T10:01:30Z", "01:30"},
		{"2026-12-10T10:02:00Z", "02:00"},
		{"2026-12-10T10:00:01Z", "00:01"},
		{"2026-12-10T10:00:00Z", "已过期"},
		{"2026-12-10T09:59:00Z", "已过期"},
		{"", ""},
		{"not-a-time", "已过期"},
	}
	for _, c := range cases {
		if got := formatPairingRemaining(c.expiresAt, now); got != c.want {
			t.Fatalf("formatPairingRemaining(%q) = %q, want %q", c.expiresAt, got, c.want)
		}
	}
}

func TestFingerprintPrefix(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"abcdef1234567890", "abcdef12"},
		{"12345678", "12345678"},
		{"  abc12  ", "abc12"},
		{"", "--------"},
		{"   ", "--------"},
	}
	for _, c := range cases {
		if got := fingerprintPrefix(c.in); got != c.want {
			t.Fatalf("fingerprintPrefix(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
