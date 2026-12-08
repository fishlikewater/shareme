package updater

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNewServiceDefaults(t *testing.T) {
	svc := NewService(Options{})
	if svc.opts.CurrentVersion != "dev" {
		t.Fatalf("CurrentVersion = %q, want dev", svc.opts.CurrentVersion)
	}
	if svc.opts.GOOS != runtime.GOOS || svc.opts.GOARCH != runtime.GOARCH {
		t.Fatalf("platform = %s/%s, want %s/%s", svc.opts.GOOS, svc.opts.GOARCH, runtime.GOOS, runtime.GOARCH)
	}
	if svc.opts.TempDir == "" {
		t.Fatal("expected default TempDir")
	}
	status := svc.Status()
	if status.Phase != PhaseIdle || status.CurrentVersion != "dev" {
		t.Fatalf("unexpected initial status: %#v", status)
	}
}

func TestCheckAvailablePersistsState(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.0.4", []byte("payload"))
	svc := newTestService(t, fake)

	status, err := svc.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if status.Phase != PhaseAvailable {
		t.Fatalf("Phase = %q, want available", status.Phase)
	}
	if status.LatestVersion != "v0.0.4" || status.ReleaseNotes != "发布说明" || status.ReleaseURL != "https://example.test/release" {
		t.Fatalf("unexpected status payload: %#v", status)
	}
	if _, err := time.Parse(time.RFC3339, status.CheckedAt); err != nil {
		t.Fatalf("CheckedAt %q is not RFC3339: %v", status.CheckedAt, err)
	}

	saved, err := loadState(svc.statePath)
	if err != nil {
		t.Fatalf("loadState() error = %v", err)
	}
	if saved.ETag != `"etag-1"` || saved.LatestVersion != "v0.0.4" || saved.LastCheckAt.IsZero() {
		t.Fatalf("unexpected persisted state: %#v", saved)
	}
}

func TestCheckUpToDateAndOlder(t *testing.T) {
	for _, tag := range []string{"v0.0.3", "v0.0.2"} {
		fake := newFakeReleaseServer(t, tag, []byte("payload"))
		svc := newTestService(t, fake)
		status, err := svc.Check(context.Background(), true)
		if err != nil {
			t.Fatalf("Check(%s) error = %v", tag, err)
		}
		if status.Phase != PhaseUpToDate {
			t.Fatalf("Check(%s) phase = %q, want up-to-date", tag, status.Phase)
		}
	}
}

func TestCheckRateLimited(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(10*time.Minute).Unix(), 10))
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	svc := NewService(Options{
		DataDir:        t.TempDir(),
		TempDir:        t.TempDir(),
		CurrentVersion: "0.0.3",
		GOOS:           "windows",
		GOARCH:         "amd64",
		BaseURL:        server.URL,
		WebBaseURL:     server.URL,
		HTTPClient:     server.Client(),
	})
	status, err := svc.Check(context.Background(), true)
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("Check() error = %v, want ErrRateLimited", err)
	}
	if status.Phase != PhaseError || !strings.Contains(status.Error, "受限") {
		t.Fatalf("unexpected status: %#v", status)
	}
	if !strings.Contains(status.Error, "自动恢复") {
		t.Fatalf("expected reset hint in error, got %q", status.Error)
	}
}

func TestCheckFallsBackOnRateLimitToRedirect(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer api.Close()

	var web *httptest.Server
	web = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != releaseWebLatestPath {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, web.URL+"/fishlikewater/shareme/releases/tag/v0.0.4", http.StatusFound)
	}))
	defer web.Close()

	svc := NewService(Options{
		DataDir:        t.TempDir(),
		TempDir:        t.TempDir(),
		CurrentVersion: "0.0.3",
		GOOS:           "windows",
		GOARCH:         "amd64",
		BaseURL:        api.URL,
		WebBaseURL:     web.URL,
		HTTPClient:     api.Client(),
	})
	status, err := svc.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if status.Phase != PhaseAvailable || status.LatestVersion != "v0.0.4" {
		t.Fatalf("unexpected status: %#v", status)
	}
	if status.ReleaseNotes != "" {
		t.Fatalf("fallback status must not carry release notes, got %q", status.ReleaseNotes)
	}
	wantURL := web.URL + "/fishlikewater/shareme/releases/tag/v0.0.4"
	if status.ReleaseURL != wantURL {
		t.Fatalf("ReleaseURL = %q, want %q", status.ReleaseURL, wantURL)
	}

	svc.mu.Lock()
	release := svc.release
	svc.mu.Unlock()
	if release == nil {
		t.Fatal("expected fallback release to be stored")
	}
	artifact, err := SelectAsset(*release, "windows", "amd64")
	if err != nil {
		t.Fatalf("SelectAsset() error = %v", err)
	}
	wantAsset := web.URL + "/fishlikewater/shareme/releases/download/v0.0.4/shareme-setup-0.0.4.exe"
	if artifact.BrowserDownloadURL != wantAsset {
		t.Fatalf("artifact URL = %q, want %q", artifact.BrowserDownloadURL, wantAsset)
	}
}

func TestCheckBadResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"tag_name":`)
	}))
	defer server.Close()

	svc := NewService(Options{
		DataDir:        t.TempDir(),
		TempDir:        t.TempDir(),
		CurrentVersion: "0.0.3",
		GOOS:           "windows",
		GOARCH:         "amd64",
		BaseURL:        server.URL,
		HTTPClient:     server.Client(),
	})
	status, err := svc.Check(context.Background(), true)
	if err == nil || !strings.Contains(err.Error(), "解析") {
		t.Fatalf("Check() error = %v, want parse error", err)
	}
	if status.Phase != PhaseError {
		t.Fatalf("unexpected status: %#v", status)
	}
}

func TestCheckInvalidTag(t *testing.T) {
	fake := newFakeReleaseServer(t, "nightly", []byte("payload"))
	svc := newTestService(t, fake)

	status, err := svc.Check(context.Background(), true)
	if err == nil || !strings.Contains(err.Error(), "无法解析发布版本号") {
		t.Fatalf("Check() error = %v, want invalid tag error", err)
	}
	if status.Phase != PhaseError {
		t.Fatalf("unexpected status: %#v", status)
	}
}

func TestCheckAutoThrottledManualBypasses(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.0.4", []byte("payload"))
	svc := newTestService(t, fake)
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	svc.opts.Now = func() time.Time { return now }

	status, err := svc.Check(context.Background(), false)
	if err != nil || status.Phase != PhaseAvailable {
		t.Fatalf("first auto check: status=%#v err=%v", status, err)
	}
	if got := fake.releaseRequests.Load(); got != 1 {
		t.Fatalf("release requests = %d, want 1", got)
	}

	status, err = svc.Check(context.Background(), false)
	if err != nil || status.Phase != PhaseAvailable {
		t.Fatalf("throttled auto check: status=%#v err=%v", status, err)
	}
	if got := fake.releaseRequests.Load(); got != 1 {
		t.Fatalf("release requests after throttle = %d, want 1", got)
	}

	if _, err := svc.Check(context.Background(), true); err != nil {
		t.Fatalf("manual check error = %v", err)
	}
	if got := fake.releaseRequests.Load(); got != 2 {
		t.Fatalf("release requests after manual check = %d, want 2", got)
	}

	now = now.Add(25 * time.Hour)
	if _, err := svc.Check(context.Background(), false); err != nil {
		t.Fatalf("auto check after interval error = %v", err)
	}
	if got := fake.releaseRequests.Load(); got != 3 {
		t.Fatalf("release requests after interval = %d, want 3", got)
	}
}

func TestCheckNotModifiedKeepsReleaseInfo(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.0.4", []byte("payload"))
	svc := newTestService(t, fake)

	if _, err := svc.Check(context.Background(), true); err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	fake.conditional304.Store(true)

	status, err := svc.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("second Check() error = %v", err)
	}
	if status.Phase != PhaseAvailable || status.LatestVersion != "v0.0.4" {
		t.Fatalf("unexpected status after 304: %#v", status)
	}
	if status.ReleaseNotes == "" {
		t.Fatal("expected release notes to be kept after 304")
	}
}

func TestCheck304AfterRestartRefetchesRelease(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.0.4", []byte("restart payload"))
	dir := t.TempDir()
	first := newTestServiceAt(t, fake, dir)
	if _, err := first.Check(context.Background(), true); err != nil {
		t.Fatalf("first Check() error = %v", err)
	}

	fake.conditional304.Store(true)
	second := newTestServiceAt(t, fake, dir)
	before := fake.releaseRequests.Load()
	status, err := second.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("second Check() error = %v", err)
	}
	if status.Phase != PhaseAvailable || status.ReleaseNotes == "" {
		t.Fatalf("expected refetched release info after 304, got %#v", status)
	}
	if got := fake.releaseRequests.Load() - before; got != 2 {
		t.Fatalf("expected 304 plus full refetch, got %d requests", got)
	}

	// The refetched release must keep assets downloadable.
	downloadStatus, err := second.Download(context.Background())
	if err != nil {
		t.Fatalf("Download() after restart error = %v", err)
	}
	if downloadStatus.Phase != PhaseReady {
		t.Fatalf("unexpected download status: %#v", downloadStatus)
	}
}

func TestCheckThrottledAfterRestartShowsCachedState(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.0.4", []byte("payload"))
	dir := t.TempDir()
	first := newTestServiceAt(t, fake, dir)
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	first.opts.Now = func() time.Time { return now }
	if _, err := first.Check(context.Background(), false); err != nil {
		t.Fatalf("first Check() error = %v", err)
	}

	second := newTestServiceAt(t, fake, dir)
	second.opts.Now = func() time.Time { return now.Add(time.Hour) }
	before := fake.releaseRequests.Load()
	status, err := second.Check(context.Background(), false)
	if err != nil {
		t.Fatalf("throttled Check() error = %v", err)
	}
	if status.Phase != PhaseAvailable || status.LatestVersion != "v0.0.4" {
		t.Fatalf("expected cached available status, got %#v", status)
	}
	if got := fake.releaseRequests.Load() - before; got != 0 {
		t.Fatalf("throttled check made %d requests, want 0", got)
	}
}

func TestConsumeNotificationOncePerVersion(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.0.4", []byte("payload"))
	svc := newTestService(t, fake)
	if _, err := svc.Check(context.Background(), true); err != nil {
		t.Fatalf("Check() error = %v", err)
	}

	if !svc.ConsumeNotification() {
		t.Fatal("expected first ConsumeNotification() to report a pending notification")
	}
	if svc.ConsumeNotification() {
		t.Fatal("expected second ConsumeNotification() to be a no-op")
	}

	saved, err := loadState(svc.statePath)
	if err != nil {
		t.Fatalf("loadState() error = %v", err)
	}
	if saved.NotifiedVersion != "v0.0.4" {
		t.Fatalf("NotifiedVersion = %q, want v0.0.4", saved.NotifiedVersion)
	}
}

func TestConsumeNotificationWhenNoUpdate(t *testing.T) {
	fake := newFakeReleaseServer(t, "v0.0.3", []byte("payload"))
	svc := newTestService(t, fake)
	if _, err := svc.Check(context.Background(), true); err != nil {
		t.Fatalf("Check() error = %v", err)
	}
	if svc.ConsumeNotification() {
		t.Fatal("expected no notification for up-to-date status")
	}
}
