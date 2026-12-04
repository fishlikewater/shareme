package updater

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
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
