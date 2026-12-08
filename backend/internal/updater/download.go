package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	progressStep   = 256 << 10
	copyBufferSize = 32 << 10
	maxChecksums   = 1 << 20
)

var errNoUpdate = errors.New("当前已是最新版本，无需下载")

// Download fetches the artifact for the current platform, verifies it against
// the release SHA256SUMS and leaves the file ready for Apply.
func (s *Service) Download(ctx context.Context) (Status, error) {
	s.mu.Lock()
	if s.downloading {
		status := s.status
		s.mu.Unlock()
		return status, errors.New("更新包正在下载中")
	}
	s.downloading = true
	s.artifact = ""
	downloadCtx, cancel := context.WithCancel(ctx)
	s.cancelDownload = cancel
	s.status.Phase = PhaseDownloading
	s.status.Progress = 0
	s.status.Error = ""
	s.mu.Unlock()

	release, err := s.ensureRelease(downloadCtx)
	if err == nil && CompareVersions(release.TagName, s.opts.CurrentVersion) <= 0 {
		err = errNoUpdate
	}
	if err == nil {
		err = s.runDownload(downloadCtx, release)
	}

	s.mu.Lock()
	s.downloading = false
	s.cancelDownload = nil
	cancel()
	switch {
	case err == nil:
		s.status.Phase = PhaseReady
		s.status.Progress = 100
		s.status.Error = ""
	case errors.Is(err, errNoUpdate):
		s.status.Phase = PhaseUpToDate
		s.status.Progress = 0
		s.status.Error = ""
	case errors.Is(err, context.Canceled):
		s.status.Phase = PhaseAvailable
		s.status.Progress = 0
		s.status.Error = ""
	default:
		s.status.Phase = PhaseError
		s.status.Progress = 0
		s.status.Error = err.Error()
	}
	status := s.status
	s.mu.Unlock()
	return status, err
}

// ensureRelease returns the current release, fetching it when the process has
// no in-memory copy yet (for example after a throttled check on restart).
// It shares the rate-limit fallback used by Check.
func (s *Service) ensureRelease(ctx context.Context) (Release, error) {
	s.mu.Lock()
	if s.release != nil {
		release := *s.release
		s.mu.Unlock()
		return release, nil
	}
	s.mu.Unlock()

	release, etag, err := s.fetchLatestRelease(ctx, "", false)
	if err != nil {
		return Release{}, fmt.Errorf("获取发布信息失败: %w", err)
	}
	if _, ok := ParseVersion(release.TagName); !ok {
		return Release{}, fmt.Errorf("无法解析发布版本号 %q", release.TagName)
	}

	s.mu.Lock()
	s.release = &release
	s.state.ETag = etag
	s.state.LatestVersion = release.TagName
	_ = s.saveStateLocked()
	s.mu.Unlock()
	return release, nil
}

// CancelDownload aborts the in-flight download, if any.
func (s *Service) CancelDownload() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.downloading || s.cancelDownload == nil {
		return false
	}
	s.cancelDownload()
	return true
}

func (s *Service) runDownload(ctx context.Context, release Release) error {
	asset, err := SelectAsset(release, s.opts.GOOS, s.opts.GOARCH)
	if err != nil {
		return err
	}
	sumsAsset, err := SelectChecksums(release)
	if err != nil {
		return err
	}
	sums, err := fetchSmallFile(ctx, s.downloadHTTPClient(), sumsAsset.BrowserDownloadURL)
	if err != nil {
		return fmt.Errorf("获取 %s 失败: %w", checksumsAssetName, err)
	}
	expected, err := checksumFor(sums, asset.Name)
	if err != nil {
		return err
	}

	updateDir := filepath.Join(s.opts.TempDir, "update")
	if err := os.MkdirAll(updateDir, 0o755); err != nil {
		return fmt.Errorf("创建更新目录失败: %w", err)
	}
	destination := filepath.Join(updateDir, asset.Name)
	if err := downloadArtifact(ctx, s.downloadHTTPClient(), asset.BrowserDownloadURL, destination, asset.Size, s.reportProgress); err != nil {
		_ = os.Remove(destination)
		return err
	}
	actual, err := fileSHA256(destination)
	if err != nil {
		_ = os.Remove(destination)
		return fmt.Errorf("计算更新包校验值失败: %w", err)
	}
	if actual != expected {
		_ = os.Remove(destination)
		return fmt.Errorf("更新包校验失败（sha256 不匹配）: 期望 %s，实际 %s", expected, actual)
	}

	s.mu.Lock()
	s.artifact = destination
	s.mu.Unlock()
	return nil
}

func (s *Service) reportProgress(percent float64) {
	s.mu.Lock()
	if s.status.Phase == PhaseDownloading {
		s.status.Progress = percent
	}
	s.mu.Unlock()
}

func (s *Service) downloadHTTPClient() *http.Client {
	if s.opts.HTTPClient != nil {
		return s.opts.HTTPClient
	}
	return &http.Client{}
}

func fetchSmallFile(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("创建下载请求失败: %w", err)
	}
	request.Header.Set("User-Agent", apiUserAgent)
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return io.ReadAll(io.LimitReader(response.Body, maxChecksums))
}

// checksumFor extracts the sha256 hex digest for name from a SHA256SUMS body.
func checksumFor(sums []byte, name string) (string, error) {
	for _, line := range strings.Split(string(sums), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		if strings.TrimPrefix(fields[1], "*") != name {
			continue
		}
		digest := strings.ToLower(fields[0])
		if len(digest) != sha256.Size*2 {
			return "", fmt.Errorf("%s 中 %s 的校验值格式错误", checksumsAssetName, name)
		}
		return digest, nil
	}
	return "", fmt.Errorf("%s 缺少 %s 的校验值", checksumsAssetName, name)
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func downloadArtifact(ctx context.Context, client *http.Client, url, destination string, fallbackSize int64, report func(percent float64)) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("创建下载请求失败: %w", err)
	}
	request.Header.Set("User-Agent", apiUserAgent)
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("下载更新包失败: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("下载更新包失败: HTTP %d", response.StatusCode)
	}
	total := response.ContentLength
	if total <= 0 {
		total = fallbackSize
	}

	file, err := os.Create(destination)
	if err != nil {
		return fmt.Errorf("创建更新包文件失败: %w", err)
	}
	defer file.Close()

	buffer := make([]byte, copyBufferSize)
	var written int64
	var lastReported int64
	for {
		n, readErr := response.Body.Read(buffer)
		if n > 0 {
			if _, writeErr := file.Write(buffer[:n]); writeErr != nil {
				return fmt.Errorf("写入更新包失败: %w", writeErr)
			}
			written += int64(n)
			if report != nil && total > 0 && written-lastReported >= progressStep {
				lastReported = written
				report(float64(written) / float64(total) * 100)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fmt.Errorf("下载更新包中断: %w", readErr)
		}
	}
	if report != nil && total > 0 {
		report(100)
	}
	return nil
}
