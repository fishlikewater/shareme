package desktopapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"shareme/backend/internal/buildinfo"
	"shareme/backend/internal/config"
	"shareme/backend/internal/desktop"
	"shareme/backend/internal/updater"
)

func TestUpdateCommandsRejectAfterStartupError(t *testing.T) {
	startupErr := errors.New("boot failed")
	app := &DesktopApp{startupErr: startupErr}

	if _, err := app.GetAppInfo(); !errors.Is(err, startupErr) {
		t.Fatalf("GetAppInfo() error = %v, want startup error", err)
	}
	if _, err := app.GetUpdateStatus(); !errors.Is(err, startupErr) {
		t.Fatalf("GetUpdateStatus() error = %v, want startup error", err)
	}
	if _, err := app.CheckForUpdate(); !errors.Is(err, startupErr) {
		t.Fatalf("CheckForUpdate() error = %v, want startup error", err)
	}
	if _, err := app.DownloadUpdate(); !errors.Is(err, startupErr) {
		t.Fatalf("DownloadUpdate() error = %v, want startup error", err)
	}
	if err := app.ApplyUpdate(); !errors.Is(err, startupErr) {
		t.Fatalf("ApplyUpdate() error = %v, want startup error", err)
	}
	if err := app.OpenReleasePage(); !errors.Is(err, startupErr) {
		t.Fatalf("OpenReleasePage() error = %v, want startup error", err)
	}
	if app.CancelUpdate() {
		t.Fatal("CancelUpdate() = true, want false after startup error")
	}
}

func TestUpdateCommandsReportMissingRuntime(t *testing.T) {
	app := newDesktopApp(desktopAppDeps{quit: func(context.Context) {}})

	if _, err := app.GetUpdateStatus(); err == nil || !strings.Contains(err.Error(), "桌面运行时尚未启动") {
		t.Fatalf("GetUpdateStatus() error = %v, want missing runtime", err)
	}
	if _, err := app.CheckForUpdate(); err == nil || !strings.Contains(err.Error(), "桌面运行时尚未启动") {
		t.Fatalf("CheckForUpdate() error = %v, want missing runtime", err)
	}
	if _, err := app.DownloadUpdate(); err == nil || !strings.Contains(err.Error(), "桌面运行时尚未启动") {
		t.Fatalf("DownloadUpdate() error = %v, want missing runtime", err)
	}
	if err := app.ApplyUpdate(); err == nil || !strings.Contains(err.Error(), "桌面运行时尚未启动") {
		t.Fatalf("ApplyUpdate() error = %v, want missing runtime", err)
	}
	if app.CancelUpdate() {
		t.Fatal("CancelUpdate() = true, want false without runtime")
	}
}

func TestGetAppInfoReturnsBuildVersion(t *testing.T) {
	app := &DesktopApp{}
	info, err := app.GetAppInfo()
	if err != nil {
		t.Fatalf("GetAppInfo() error = %v", err)
	}
	if info.Version != buildinfo.Version {
		t.Fatalf("version = %q, want %q", info.Version, buildinfo.Version)
	}
}

func TestUpdaterServiceUsesRuntimeConfig(t *testing.T) {
	process := &fakeDesktopProcess{
		errorsStream: make(chan error),
		forwarder:    desktop.NewEventForwarder(nil, nil),
		cfg: config.AppConfig{
			DataDir: t.TempDir(),
			TempDir: t.TempDir(),
		},
	}
	app := newDesktopApp(desktopAppDeps{quit: func(context.Context) {}})
	app.runtime = process

	status, err := app.GetUpdateStatus()
	if err != nil {
		t.Fatalf("GetUpdateStatus() error = %v", err)
	}
	if status.Phase != updater.PhaseIdle {
		t.Fatalf("phase = %q, want idle", status.Phase)
	}
	if status.CurrentVersion != buildinfo.Version {
		t.Fatalf("currentVersion = %q, want %q", status.CurrentVersion, buildinfo.Version)
	}
	first, _ := app.updaterService()
	second, _ := app.updaterService()
	if first != second {
		t.Fatal("updater service should be created once and reused")
	}
}

func TestOpenReleasePageUsesOpener(t *testing.T) {
	original := openExternalURL
	t.Cleanup(func() { openExternalURL = original })
	var opened string
	openExternalURL = func(rawURL string) error {
		opened = rawURL
		return nil
	}

	app := newDesktopApp(desktopAppDeps{quit: func(context.Context) {}})
	app.runtime = &fakeDesktopProcess{
		errorsStream: make(chan error),
		forwarder:    desktop.NewEventForwarder(nil, nil),
		cfg: config.AppConfig{
			DataDir: t.TempDir(),
			TempDir: t.TempDir(),
		},
	}
	if err := app.OpenReleasePage(); err != nil {
		t.Fatalf("OpenReleasePage() error = %v", err)
	}
	if opened != updater.ReleasePageURL {
		t.Fatalf("opened = %q, want %q", opened, updater.ReleasePageURL)
	}
}

func TestStartUpdateLoopPublishesStatusAndNotifies(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","body":"notes","html_url":"https://example.test/release","assets":[]}`))
	}))
	t.Cleanup(server.Close)
	t.Setenv("SHAREME_UPDATE_API_BASE", server.URL)

	previousDelay := updateFirstCheckDelay
	previousPeriod := updateCheckPeriod
	updateFirstCheckDelay = 10 * time.Millisecond
	updateCheckPeriod = time.Hour
	t.Cleanup(func() {
		updateFirstCheckDelay = previousDelay
		updateCheckPeriod = previousPeriod
	})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	process := &fakeDesktopProcess{
		errorsStream: make(chan error),
		forwarder:    desktop.NewEventForwarder(nil, nil),
		cfg: config.AppConfig{
			DataDir: t.TempDir(),
			TempDir: t.TempDir(),
		},
	}
	app := newDesktopApp(desktopAppDeps{quit: func(context.Context) {}})
	app.openProcess = func(context.Context) (desktopProcess, error) {
		return process, nil
	}
	app.Startup(ctx)

	statuses := make(chan updater.Status, 4)
	notified := make(chan updater.Status, 4)
	app.StartUpdateLoop(func(status updater.Status) {
		statuses <- status
	}, func(status updater.Status) {
		notified <- status
	})

	select {
	case status := <-statuses:
		if status.Phase != updater.PhaseAvailable || status.LatestVersion != "v9.9.9" {
			t.Fatalf("status = %#v, want available v9.9.9", status)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("自动检查未在预期时间内发布状态")
	}

	select {
	case status := <-notified:
		if status.LatestVersion != "v9.9.9" {
			t.Fatalf("notified status = %#v", status)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("新版本通知未触发")
	}
}
