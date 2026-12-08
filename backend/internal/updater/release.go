package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultAPIBase is the GitHub REST API base used for release checks.
	DefaultAPIBase = "https://api.github.com"
	// DefaultWebBase is the github.com web origin used when the REST API is
	// rate limited and the updater falls back to the releases/latest redirect.
	DefaultWebBase = "https://github.com"
	// ReleasePageURL is the human-facing release page used as fallback link.
	ReleasePageURL = "https://github.com/fishlikewater/shareme/releases/latest"

	releaseRepoPath       = "/repos/fishlikewater/shareme/releases/latest"
	releaseWebPath        = "/fishlikewater/shareme/releases/latest"
	releaseTagPrefix      = "/fishlikewater/shareme/releases/tag/"
	releaseDownloadPrefix = "/fishlikewater/shareme/releases/download/"
	rateLimitResetHeader  = "X-RateLimit-Reset"
	apiUserAgent          = "shareme-updater"
	apiTimeout            = 15 * time.Second
	maxAPIBodyBytes       = 4 << 20
)

var (
	// ErrNotModified reports that the cached ETag still matches the latest release.
	ErrNotModified = errors.New("release not modified")
	// ErrRateLimited reports that GitHub rejected the request because of rate limiting.
	ErrRateLimited = errors.New("GitHub API 请求受限，请稍后再试")
)

// RateLimitError reports a rate-limited API response together with the quota
// reset time, when GitHub provides one.
type RateLimitError struct {
	ResetAt time.Time
}

func (e *RateLimitError) Error() string {
	if e.ResetAt.IsZero() {
		return ErrRateLimited.Error()
	}
	return fmt.Sprintf("GitHub API 请求受限，将于 %s 后自动恢复", e.ResetAt.Local().Format("15:04"))
}

// Is keeps errors.Is(err, ErrRateLimited) working for callers and tests.
func (e *RateLimitError) Is(target error) bool { return target == ErrRateLimited }

func newRateLimitError(resetHeader string) *RateLimitError {
	var resetAt time.Time
	if value := strings.TrimSpace(resetHeader); value != "" {
		if seconds, err := strconv.ParseInt(value, 10, 64); err == nil && seconds > 0 {
			resetAt = time.Unix(seconds, 0)
		}
	}
	return &RateLimitError{ResetAt: resetAt}
}

// Asset is one downloadable file of a GitHub release.
type Asset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// Release is the subset of the GitHub release payload the updater needs.
type Release struct {
	TagName string  `json:"tag_name"`
	Body    string  `json:"body"`
	HTMLURL string  `json:"html_url"`
	Assets  []Asset `json:"assets"`
}

type ClientOptions struct {
	BaseURL    string
	WebBaseURL string
	HTTPClient *http.Client
}

// Client fetches the latest release from the GitHub REST API, with a
// rate-limit fallback through the github.com web redirect.
type Client struct {
	baseURL    string
	webBaseURL string
	httpClient *http.Client
}

func NewClient(opts ClientOptions) *Client {
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultAPIBase()
	}
	webBaseURL := strings.TrimRight(strings.TrimSpace(opts.WebBaseURL), "/")
	if webBaseURL == "" {
		webBaseURL = defaultWebBase()
	}
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: apiTimeout}
	}
	return &Client{baseURL: baseURL, webBaseURL: webBaseURL, httpClient: httpClient}
}

func defaultAPIBase() string {
	if value := strings.TrimRight(strings.TrimSpace(os.Getenv("SHAREME_UPDATE_API_BASE")), "/"); value != "" {
		return value
	}
	return DefaultAPIBase
}

func defaultWebBase() string {
	if value := strings.TrimRight(strings.TrimSpace(os.Getenv("SHAREME_UPDATE_WEB_BASE")), "/"); value != "" {
		return value
	}
	return DefaultWebBase
}

// Latest fetches the latest release. When etag matches the current release the
// server answers 304 and Latest returns ErrNotModified with the same etag.
func (c *Client) Latest(ctx context.Context, etag string) (Release, string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+releaseRepoPath, nil)
	if err != nil {
		return Release{}, "", fmt.Errorf("创建更新请求失败: %w", err)
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", apiUserAgent)
	if etag != "" {
		request.Header.Set("If-None-Match", etag)
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return Release{}, "", fmt.Errorf("请求 GitHub Releases 失败: %w", err)
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK:
		var release Release
		if err := json.NewDecoder(io.LimitReader(response.Body, maxAPIBodyBytes)).Decode(&release); err != nil {
			return Release{}, "", fmt.Errorf("解析 GitHub 响应失败: %w", err)
		}
		return release, response.Header.Get("ETag"), nil
	case http.StatusNotModified:
		return Release{}, etag, ErrNotModified
	case http.StatusTooManyRequests:
		return Release{}, "", newRateLimitError(response.Header.Get(rateLimitResetHeader))
	case http.StatusForbidden:
		if strings.TrimSpace(response.Header.Get("X-RateLimit-Remaining")) == "0" {
			return Release{}, "", newRateLimitError(response.Header.Get(rateLimitResetHeader))
		}
		return Release{}, "", fmt.Errorf("GitHub 返回状态码 %d", response.StatusCode)
	default:
		return Release{}, "", fmt.Errorf("GitHub 返回状态码 %d", response.StatusCode)
	}
}

// LatestViaRedirect resolves the latest release tag through the github.com web
// redirect: releases/latest answers 3xx to releases/tag/<tag>. Web traffic does
// not consume the REST API quota, so this backs the updater when the API is
// rate limited. The result carries no release notes and no asset sizes; the
// artifact and checksum URLs are constructed from the deterministic naming
// convention in AssetName.
func (c *Client) LatestViaRedirect(ctx context.Context, goos, goarch string) (Release, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.webBaseURL+releaseWebPath, nil)
	if err != nil {
		return Release{}, fmt.Errorf("创建更新回退请求失败: %w", err)
	}
	request.Header.Set("User-Agent", apiUserAgent)

	redirectClient := *c.httpClient
	redirectClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	response, err := redirectClient.Do(request)
	if err != nil {
		return Release{}, fmt.Errorf("请求 GitHub Releases 页面失败: %w", err)
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	default:
		return Release{}, fmt.Errorf("GitHub Releases 页面返回状态码 %d", response.StatusCode)
	}
	tag := tagFromReleaseLocation(response.Header.Get("Location"))
	if tag == "" {
		return Release{}, fmt.Errorf("无法从跳转地址解析发布版本")
	}
	name, err := AssetName(goos, goarch, tag)
	if err != nil {
		return Release{}, err
	}
	downloadBase := c.webBaseURL + releaseDownloadPrefix + tag + "/"
	return Release{
		TagName: tag,
		HTMLURL: c.webBaseURL + releaseTagPrefix + tag,
		Assets: []Asset{
			{Name: name, BrowserDownloadURL: downloadBase + name},
			{Name: checksumsAssetName, BrowserDownloadURL: downloadBase + checksumsAssetName},
		},
	}, nil
}

func tagFromReleaseLocation(location string) string {
	parsed, err := url.Parse(strings.TrimSpace(location))
	if err != nil {
		return ""
	}
	path := parsed.Path
	index := strings.Index(path, releaseTagPrefix)
	if index < 0 {
		return ""
	}
	return strings.Trim(path[index+len(releaseTagPrefix):], "/")
}
