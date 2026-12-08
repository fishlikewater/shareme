//go:build mygo

package desktopapp

import (
	"context"
	"testing"

	"shareme/backend/internal/api"
	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktop"
	"shareme/backend/internal/desktopapp/uiviews/store"
	"shareme/backend/internal/updater"
)

func TestUpdateStatusSummary(t *testing.T) {
	cases := []struct {
		name   string
		status updater.Status
		want   string
	}{
		{"error wins", updater.Status{Error: "boom", LatestVersion: "1.2.3"}, "更新失败：boom"},
		{"new version", updater.Status{CurrentVersion: "1.0.0", LatestVersion: "1.2.3"}, "可用新版本 1.2.3（当前 1.0.0）"},
		{"same version", updater.Status{CurrentVersion: "1.0.0", LatestVersion: "1.0.0", Phase: "idle"}, "更新状态：idle"},
		{"phase passthrough", updater.Status{Phase: "downloading"}, "更新状态：downloading"},
		{"idle", updater.Status{}, "更新：空闲"},
	}
	for _, tc := range cases {
		if got := updateStatusSummary(tc.status); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestEmitterForwardsEventsToStore(t *testing.T) {
	st := store.Default()
	st.Init(appruntime.BootstrapSnapshot{}, 0)

	deps := defaultDesktopDeps()
	ev := api.Event{EventSeq: 7, Kind: "health.updated", Payload: map[string]any{"status": "ok"}}
	deps.emitter.Emit(context.Background(), desktop.EventName, ev)

	if got := st.CurrentSeq(); got != 7 {
		t.Fatalf("store seq = %d, want 7", got)
	}
	if got := len(st.RecentEvents()); got != 1 {
		t.Fatalf("recent events = %d, want 1", got)
	}
}
