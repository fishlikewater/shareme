package updater

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

const releaseLatestPath = "/repos/fishlikewater/shareme/releases/latest"

func TestClientLatestParsesRelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != releaseLatestPath {
			t.Errorf("unexpected path %q", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("User-Agent"); got != apiUserAgent {
			t.Errorf("User-Agent = %q, want %q", got, apiUserAgent)
		}
		if r.Header.Get("If-None-Match") != "" {
			t.Errorf("unexpected If-None-Match header %q", r.Header.Get("If-None-Match"))
		}
		w.Header().Set("ETag", `"etag-1"`)
		_, _ = io.WriteString(w, `{
			"tag_name": "v0.0.4",
			"body": "修复若干问题",
			"html_url": "https://github.com/fishlikewater/shareme/releases/tag/v0.0.4",
			"assets": [
				{"name": "shareme-windows-amd64.zip", "browser_download_url": "https://example.test/a.zip", "size": 123}
			]
		}`)
	}))
	defer server.Close()

	client := NewClient(ClientOptions{BaseURL: server.URL, HTTPClient: server.Client()})
	release, etag, err := client.Latest(context.Background(), "")
	if err != nil {
		t.Fatalf("Latest() error = %v", err)
	}
	if release.TagName != "v0.0.4" || release.Body != "修复若干问题" {
		t.Fatalf("unexpected release: %#v", release)
	}
	if release.HTMLURL == "" || len(release.Assets) != 1 || release.Assets[0].Size != 123 {
		t.Fatalf("unexpected release payload: %#v", release)
	}
	if etag != `"etag-1"` {
		t.Fatalf("etag = %q, want %q", etag, `"etag-1"`)
	}
}

func TestClientLatestNotModified(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("If-None-Match"); got != `"etag-1"` {
			t.Errorf("If-None-Match = %q", got)
		}
		w.Header().Set("ETag", `"etag-1"`)
		w.WriteHeader(http.StatusNotModified)
	}))
	defer server.Close()

	client := NewClient(ClientOptions{BaseURL: server.URL, HTTPClient: server.Client()})
	_, etag, err := client.Latest(context.Background(), `"etag-1"`)
	if !errors.Is(err, ErrNotModified) {
		t.Fatalf("Latest() error = %v, want ErrNotModified", err)
	}
	if etag != `"etag-1"` {
		t.Fatalf("etag = %q, want original etag", etag)
	}
}

func TestClientLatestRateLimited(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		headers map[string]string
	}{
		{name: "forbidden with zero remaining", status: http.StatusForbidden, headers: map[string]string{"X-RateLimit-Remaining": "0"}},
		{name: "too many requests", status: http.StatusTooManyRequests},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for key, value := range tc.headers {
					w.Header().Set(key, value)
				}
				w.WriteHeader(tc.status)
			}))
			defer server.Close()

			client := NewClient(ClientOptions{BaseURL: server.URL, HTTPClient: server.Client()})
			_, _, err := client.Latest(context.Background(), "")
			if !errors.Is(err, ErrRateLimited) {
				t.Fatalf("Latest() error = %v, want ErrRateLimited", err)
			}
		})
	}
}

func TestClientLatestRateLimitedCarriesReset(t *testing.T) {
	resetAt := time.Now().Add(15 * time.Minute).Truncate(time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(resetAt.Unix(), 10))
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	client := NewClient(ClientOptions{BaseURL: server.URL, HTTPClient: server.Client()})
	_, _, err := client.Latest(context.Background(), "")
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("Latest() error = %v, want ErrRateLimited", err)
	}
	var limitErr *RateLimitError
	if !errors.As(err, &limitErr) {
		t.Fatalf("Latest() error = %v, want *RateLimitError", err)
	}
	if !limitErr.ResetAt.Equal(resetAt) {
		t.Fatalf("ResetAt = %v, want %v", limitErr.ResetAt, resetAt)
	}
	wantTime := resetAt.Local().Format("15:04")
	if !strings.Contains(err.Error(), "自动恢复") || !strings.Contains(err.Error(), wantTime) {
		t.Fatalf("error %q missing reset hint %q", err.Error(), wantTime)
	}
}

const releaseWebLatestPath = "/fishlikewater/shareme/releases/latest"

func TestClientLatestViaRedirect(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != releaseWebLatestPath {
			t.Errorf("unexpected path %q", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("User-Agent"); got != apiUserAgent {
			t.Errorf("User-Agent = %q, want %q", got, apiUserAgent)
		}
		http.Redirect(w, r, server.URL+"/fishlikewater/shareme/releases/tag/v9.9.9", http.StatusFound)
	}))
	defer server.Close()

	client := NewClient(ClientOptions{WebBaseURL: server.URL, HTTPClient: server.Client()})

	windowsRelease, err := client.LatestViaRedirect(context.Background(), "windows", "amd64")
	if err != nil {
		t.Fatalf("LatestViaRedirect(windows) error = %v", err)
	}
	if windowsRelease.TagName != "v9.9.9" || windowsRelease.Body != "" {
		t.Fatalf("unexpected release: %#v", windowsRelease)
	}
	if windowsRelease.HTMLURL != server.URL+"/fishlikewater/shareme/releases/tag/v9.9.9" {
		t.Fatalf("HTMLURL = %q", windowsRelease.HTMLURL)
	}
	artifact, err := SelectAsset(windowsRelease, "windows", "amd64")
	if err != nil {
		t.Fatalf("SelectAsset() error = %v", err)
	}
	wantURL := server.URL + "/fishlikewater/shareme/releases/download/v9.9.9/shareme-setup-9.9.9.exe"
	if artifact.Name != "shareme-setup-9.9.9.exe" || artifact.BrowserDownloadURL != wantURL || artifact.Size != 0 {
		t.Fatalf("unexpected windows artifact: %#v", artifact)
	}
	checksums, err := SelectChecksums(windowsRelease)
	if err != nil {
		t.Fatalf("SelectChecksums() error = %v", err)
	}
	if checksums.BrowserDownloadURL != server.URL+"/fishlikewater/shareme/releases/download/v9.9.9/"+checksumsAssetName {
		t.Fatalf("unexpected checksums asset: %#v", checksums)
	}

	darwinRelease, err := client.LatestViaRedirect(context.Background(), "darwin", "arm64")
	if err != nil {
		t.Fatalf("LatestViaRedirect(darwin) error = %v", err)
	}
	darwinAsset, err := SelectAsset(darwinRelease, "darwin", "arm64")
	if err != nil {
		t.Fatalf("SelectAsset(darwin) error = %v", err)
	}
	if darwinAsset.Name != "shareme-darwin-universal.zip" {
		t.Fatalf("unexpected darwin artifact: %#v", darwinAsset)
	}
}

func TestClientLatestViaRedirectErrors(t *testing.T) {
	tests := []struct {
		name     string
		handler  http.HandlerFunc
		goarch   string
		wantText string
	}{
		{
			name: "non-redirect response",
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, "ok")
			},
			goarch:   "amd64",
			wantText: "状态码 200",
		},
		{
			name: "redirect to non-tag location",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "/fishlikewater/shareme/releases", http.StatusFound)
			},
			goarch:   "amd64",
			wantText: "无法从跳转地址解析发布版本",
		},
		{
			name: "unsupported platform",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "/fishlikewater/shareme/releases/tag/v9.9.9", http.StatusFound)
			},
			goarch:   "mips",
			wantText: "不支持的更新平台",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(tc.handler)
			defer server.Close()
			client := NewClient(ClientOptions{WebBaseURL: server.URL, HTTPClient: server.Client()})
			_, err := client.LatestViaRedirect(context.Background(), "windows", tc.goarch)
			if err == nil || !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("LatestViaRedirect() error = %v, want contains %q", err, tc.wantText)
			}
		})
	}
}

func TestClientLatestUsesEnvWebBase(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != releaseWebLatestPath {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/fishlikewater/shareme/releases/tag/v0.0.4", http.StatusFound)
	}))
	defer server.Close()
	t.Setenv("SHAREME_UPDATE_WEB_BASE", server.URL)

	client := NewClient(ClientOptions{HTTPClient: server.Client()})
	release, err := client.LatestViaRedirect(context.Background(), "linux", "amd64")
	if err != nil {
		t.Fatalf("LatestViaRedirect() error = %v", err)
	}
	if release.TagName != "v0.0.4" {
		t.Fatalf("unexpected release: %#v", release)
	}
}

func TestClientLatestBadJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"tag_name": `)
	}))
	defer server.Close()

	client := NewClient(ClientOptions{BaseURL: server.URL, HTTPClient: server.Client()})
	_, _, err := client.Latest(context.Background(), "")
	if err == nil {
		t.Fatal("expected decode error")
	}
	if errors.Is(err, ErrNotModified) || errors.Is(err, ErrRateLimited) {
		t.Fatalf("unexpected sentinel error: %v", err)
	}
	if !strings.Contains(err.Error(), "解析") {
		t.Fatalf("expected readable parse error, got %v", err)
	}
}

func TestClientLatestTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()

	client := NewClient(ClientOptions{
		BaseURL:    server.URL,
		HTTPClient: &http.Client{Timeout: 20 * time.Millisecond},
	})
	_, _, err := client.Latest(context.Background(), "")
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if !strings.Contains(err.Error(), "请求 GitHub Releases 失败") {
		t.Fatalf("expected readable request error, got %v", err)
	}
}

func TestClientLatestUsesEnvAPIBase(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"tag_name": "v0.0.4", "assets": []}`)
	}))
	defer server.Close()
	t.Setenv("SHAREME_UPDATE_API_BASE", server.URL)

	client := NewClient(ClientOptions{HTTPClient: server.Client()})
	release, _, err := client.Latest(context.Background(), "")
	if err != nil {
		t.Fatalf("Latest() error = %v", err)
	}
	if release.TagName != "v0.0.4" {
		t.Fatalf("unexpected release: %#v", release)
	}
}
