package updater

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const checkInterval = 24 * time.Hour

const (
	PhaseIdle        = "idle"
	PhaseChecking    = "checking"
	PhaseUpToDate    = "up-to-date"
	PhaseAvailable   = "available"
	PhaseDownloading = "downloading"
	PhaseReady       = "ready"
	PhaseError       = "error"
	PhaseUnsupported = "unsupported"
)

// Status is the UI-facing snapshot of the updater state machine.
type Status struct {
	Phase          string  `json:"phase"`
	CurrentVersion string  `json:"currentVersion"`
	LatestVersion  string  `json:"latestVersion"`
	ReleaseNotes   string  `json:"releaseNotes"`
	ReleaseURL     string  `json:"releaseUrl"`
	Progress       float64 `json:"progress"`
	Error          string  `json:"error"`
	CheckedAt      string  `json:"checkedAt"`
}

// Options configures a Service. Empty fields fall back to safe defaults.
type Options struct {
	DataDir        string
	TempDir        string
	CurrentVersion string
	GOOS           string
	GOARCH         string
	BaseURL        string
	WebBaseURL     string
	HTTPClient     *http.Client
	Now            func() time.Time
}

// Service orchestrates release checks, artifact downloads and state caching.
type Service struct {
	mu        sync.Mutex
	opts      Options
	client    *Client
	state     state
	statePath string
	status    Status

	release        *Release
	artifact       string
	checking       bool
	downloading    bool
	cancelDownload context.CancelFunc
}

func NewService(opts Options) *Service {
	if strings.TrimSpace(opts.CurrentVersion) == "" {
		opts.CurrentVersion = "dev"
	}
	if opts.GOOS == "" {
		opts.GOOS = runtime.GOOS
	}
	if opts.GOARCH == "" {
		opts.GOARCH = runtime.GOARCH
	}
	if opts.TempDir == "" {
		opts.TempDir = os.TempDir()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	service := &Service{
		opts:   opts,
		client: NewClient(ClientOptions{BaseURL: opts.BaseURL, WebBaseURL: opts.WebBaseURL, HTTPClient: opts.HTTPClient}),
		status: Status{Phase: PhaseIdle, CurrentVersion: opts.CurrentVersion},
	}
	if dataDir := strings.TrimSpace(opts.DataDir); dataDir != "" {
		service.statePath = filepath.Join(dataDir, stateFileName)
		if saved, err := loadState(service.statePath); err == nil {
			service.state = saved
		}
	}
	return service
}

// Status returns a copy of the current updater snapshot.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	status := s.status
	status.CurrentVersion = s.opts.CurrentVersion
	return status
}

// Check queries the latest GitHub release. Automatic checks (manual=false) are
// throttled to one request per 24 hours; manual checks always hit the network.
func (s *Service) Check(ctx context.Context, manual bool) (Status, error) {
	s.mu.Lock()
	if s.downloading {
		status := s.status
		s.mu.Unlock()
		return status, errors.New("更新包下载中，暂时无法检查更新")
	}
	if s.checking {
		status := s.status
		s.mu.Unlock()
		return status, errors.New("更新检查已在进行中")
	}
	if !manual && !s.state.LastCheckAt.IsZero() && s.opts.Now().Sub(s.state.LastCheckAt) < checkInterval {
		status := s.cachedStatusLocked()
		s.mu.Unlock()
		return status, nil
	}
	etag := s.state.ETag
	hasRelease := s.release != nil
	s.checking = true
	s.status.Phase = PhaseChecking
	s.status.Error = ""
	s.mu.Unlock()

	release, newETag, err := s.fetchLatestRelease(ctx, etag, hasRelease)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.checking = false

	if errors.Is(err, ErrNotModified) {
		s.state.LastCheckAt = s.opts.Now()
		s.status = s.cachedStatusLocked()
		s.status.CheckedAt = s.state.LastCheckAt.UTC().Format(time.RFC3339)
		_ = s.saveStateLocked()
		return s.status, nil
	}
	if err != nil {
		s.status.Phase = PhaseError
		s.status.Error = err.Error()
		return s.status, err
	}
	if _, ok := ParseVersion(release.TagName); !ok {
		err := fmt.Errorf("无法解析发布版本号 %q", release.TagName)
		s.status.Phase = PhaseError
		s.status.Error = err.Error()
		return s.status, err
	}

	s.release = &release
	// 降级路径返回空 ETag，这里会清掉旧值：配额恢复后的下一次检查因此全量
	// 拉取并恢复发布说明；若保留旧 ETag，304 会让降级数据（无说明）一直沿用。
	s.state.ETag = newETag
	s.state.LatestVersion = release.TagName
	s.state.LastCheckAt = s.opts.Now()
	s.status.LatestVersion = release.TagName
	s.status.ReleaseNotes = release.Body
	s.status.ReleaseURL = release.HTMLURL
	s.status.CheckedAt = s.state.LastCheckAt.UTC().Format(time.RFC3339)
	s.status.Progress = 0
	if CompareVersions(release.TagName, s.opts.CurrentVersion) > 0 {
		s.status.Phase = PhaseAvailable
	} else {
		s.status.Phase = PhaseUpToDate
	}
	_ = s.saveStateLocked()
	return s.status, nil
}

// fetchLatestRelease loads the latest release. Rate-limited API responses fall
// back to the releases/latest web redirect, which does not consume the REST
// quota; the fallback carries no release notes and no asset sizes.
func (s *Service) fetchLatestRelease(ctx context.Context, etag string, hasRelease bool) (Release, string, error) {
	release, newETag, err := s.client.Latest(ctx, etag)
	if errors.Is(err, ErrNotModified) && !hasRelease {
		// 304 不携带下载地址；进程重启后只缓存了 etag，需要补取一次完整 release。
		release, newETag, err = s.client.Latest(ctx, "")
	}
	if errors.Is(err, ErrRateLimited) {
		if fallback, fallbackErr := s.client.LatestViaRedirect(ctx, s.opts.GOOS, s.opts.GOARCH); fallbackErr == nil {
			return fallback, "", nil
		}
		return Release{}, "", err
	}
	return release, newETag, err
}

// ConsumeNotification reports whether the pending version still needs a one-time
// notification and marks it as notified.
func (s *Service) ConsumeNotification() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status.Phase != PhaseAvailable || s.status.LatestVersion == "" {
		return false
	}
	if s.state.NotifiedVersion == s.status.LatestVersion {
		return false
	}
	s.state.NotifiedVersion = s.status.LatestVersion
	_ = s.saveStateLocked()
	return true
}

// ReadyArtifact returns the verified install artifact path and its version.
func (s *Service) ReadyArtifact() (string, string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status.Phase != PhaseReady || s.artifact == "" || s.release == nil {
		return "", "", false
	}
	return s.artifact, s.release.TagName, true
}

func (s *Service) cachedStatusLocked() Status {
	status := s.status
	status.CurrentVersion = s.opts.CurrentVersion
	latest := s.state.LatestVersion
	if latest == "" {
		status.Phase = PhaseIdle
		status.ReleaseURL = ""
		return status
	}
	status.LatestVersion = latest
	if status.ReleaseURL == "" {
		status.ReleaseURL = ReleasePageURL
	}
	if CompareVersions(latest, s.opts.CurrentVersion) > 0 {
		status.Phase = PhaseAvailable
	} else {
		status.Phase = PhaseUpToDate
	}
	return status
}

func (s *Service) saveStateLocked() error {
	if s.statePath == "" {
		return nil
	}
	return saveState(s.statePath, s.state)
}
