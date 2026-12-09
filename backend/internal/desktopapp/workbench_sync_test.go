package desktopapp

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

func syncBoot(seq int64, name string) DesktopBootstrapSnapshot {
	return DesktopBootstrapSnapshot{
		BootstrapSnapshot: appruntime.BootstrapSnapshot{LocalDeviceName: name},
		EventSeq:          seq,
	}
}

func TestWorkbenchSyncPeriodicRefresh(t *testing.T) {
	st := store.New()

	var mu sync.Mutex
	current := syncBoot(1, "Local One")
	sync := newWorkbenchSync(func() (DesktopBootstrapSnapshot, error) {
		mu.Lock()
		defer mu.Unlock()
		return current, nil
	}, st, time.Hour)

	sync.tick(true)
	if got := st.Snapshot().LocalDeviceName; got != "Local One" {
		t.Fatalf("initial tick = %q, want Local One", got)
	}

	mu.Lock()
	current = syncBoot(2, "Local Two")
	mu.Unlock()
	sync.tick(false)
	if got := st.Snapshot().LocalDeviceName; got != "Local Two" {
		t.Fatalf("periodic tick = %q, want Local Two", got)
	}
	if got := st.CurrentSeq(); got != 2 {
		t.Fatalf("seq=%d, want 2", got)
	}
}

func TestWorkbenchSyncStaleBootstrapKeepsRealtimeEvents(t *testing.T) {
	st := store.New()
	st.Init(appruntime.BootstrapSnapshot{}, 1)
	st.Apply(api.Event{EventSeq: 2, Kind: "message.upserted", Payload: appruntime.MessageSnapshot{
		MessageID: "m1", ConversationID: "c1", PeerDeviceID: "d1", Direction: "incoming",
	}})

	sync := newWorkbenchSync(func() (DesktopBootstrapSnapshot, error) {
		return syncBoot(1, "stale"), nil
	}, st, time.Hour)
	sync.tick(false)

	sn := st.Snapshot()
	if len(sn.Messages) != 1 || sn.LocalDeviceName != "" {
		t.Fatalf("stale bootstrap must be ignored: %+v", sn)
	}
	if got := st.CurrentSeq(); got != 2 {
		t.Fatalf("seq=%d, want 2", got)
	}
}

func TestWorkbenchSyncInitialFailureThenRecovery(t *testing.T) {
	st := store.New()

	var mu sync.Mutex
	failing := true
	sync := newWorkbenchSync(func() (DesktopBootstrapSnapshot, error) {
		mu.Lock()
		defer mu.Unlock()
		if failing {
			return DesktopBootstrapSnapshot{}, errors.New("ECONNREFUSED")
		}
		return syncBoot(3, "Recovered Local"), nil
	}, st, time.Hour)

	sync.tick(true)
	if st.Ready() {
		t.Fatalf("store must stay unready after initial failure")
	}
	if got := st.SyncError(); got != "无法连接本机服务" {
		t.Fatalf("sync error = %q", got)
	}

	mu.Lock()
	failing = false
	mu.Unlock()
	sync.tick(false)
	if !st.Ready() {
		t.Fatalf("store must be ready after recovery")
	}
	if got := st.SyncError(); got != "" {
		t.Fatalf("sync error must clear, got %q", got)
	}
	if got := st.Snapshot().LocalDeviceName; got != "Recovered Local" {
		t.Fatalf("recovered snapshot = %q", got)
	}
	if got := st.CurrentSeq(); got != 3 {
		t.Fatalf("seq=%d, want 3", got)
	}
}

func TestWorkbenchSyncLoopAndStop(t *testing.T) {
	st := store.New()

	var calls atomic.Int64
	sync := newWorkbenchSync(func() (DesktopBootstrapSnapshot, error) {
		calls.Add(1)
		return syncBoot(1, "loop"), nil
	}, st, 15*time.Millisecond)

	sync.Start()
	deadline := time.Now().Add(2 * time.Second)
	for calls.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if calls.Load() < 3 {
		t.Fatalf("loop calls = %d, want >= 3", calls.Load())
	}

	sync.Stop()
	time.Sleep(150 * time.Millisecond)
	settled := calls.Load()
	time.Sleep(100 * time.Millisecond)
	if got := calls.Load(); got != settled {
		t.Fatalf("calls kept growing after Stop: %d -> %d", settled, got)
	}
}

func TestWorkbenchSyncInitialSuccessReplaysPendingEvents(t *testing.T) {
	st := store.New()
	st.Apply(api.Event{EventSeq: 2, Kind: "message.upserted", Payload: appruntime.MessageSnapshot{
		MessageID: "m-live", ConversationID: "c1", PeerDeviceID: "d1", Direction: "incoming",
	}})

	sync := newWorkbenchSync(func() (DesktopBootstrapSnapshot, error) {
		return syncBoot(1, "boot"), nil
	}, st, time.Hour)
	sync.tick(true)

	sn := st.Snapshot()
	if len(sn.Messages) != 1 || sn.Messages[0].MessageID != "m-live" {
		t.Fatalf("pending events must replay after Init: %+v", sn.Messages)
	}
	if got := st.CurrentSeq(); got != 2 {
		t.Fatalf("seq=%d, want 2", got)
	}
}

func TestWorkbenchSyncIntervalFailureKeepsSilent(t *testing.T) {
	st := store.New()
	loaded := false
	sync := newWorkbenchSync(func() (DesktopBootstrapSnapshot, error) {
		if loaded {
			return DesktopBootstrapSnapshot{}, errors.New("ECONNRESET")
		}
		loaded = true
		return syncBoot(1, "ok"), nil
	}, st, time.Hour)

	sync.tick(true)
	sync.tick(false)
	if got := st.SyncError(); got != "" {
		t.Fatalf("interval failure must stay silent, got %q", got)
	}
	if got := st.Snapshot().LocalDeviceName; got != "ok" {
		t.Fatalf("snapshot must survive interval failure, got %q", got)
	}
}

func TestWorkbenchSyncIntervalMatchesV3(t *testing.T) {
	if workbenchSyncInterval != 3*time.Second {
		t.Fatalf("sync interval = %v, want 3s (v3 SNAPSHOT_REFRESH_INTERVAL_MS)", workbenchSyncInterval)
	}
}
