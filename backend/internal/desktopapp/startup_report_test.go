package desktopapp

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDesktopLogPath(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("LocalAppData", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HOME", cache)

	got := desktopLogPath()
	if !strings.HasSuffix(got, filepath.Join("shareme", "logs", "desktop.log")) {
		t.Fatalf("log path %q does not end with shareme/logs/desktop.log", got)
	}
	if runtime.GOOS == "windows" {
		want := filepath.Join(cache, "shareme", "logs", "desktop.log")
		if got != want {
			t.Fatalf("log path = %q, want %q", got, want)
		}
	}
}

func TestAppendLogLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "logs", "desktop.log")
	if err := appendLogLine(path, "line one"); err != nil {
		t.Fatalf("append first line: %v", err)
	}
	if err := appendLogLine(path, "line two"); err != nil {
		t.Fatalf("append second line: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log file: %v", err)
	}
	if got, want := string(data), "line one\nline two\n"; got != want {
		t.Fatalf("log content = %q, want %q", got, want)
	}
}

func TestDesktopFailureText(t *testing.T) {
	logPath := filepath.Join("data", "logs", "desktop.log")

	webview := desktopFailureText(failureKindWebview, errors.New("loader missing"), logPath)
	for _, want := range []string{failureKindWebview, "loader missing", "WebView2 运行时", logPath} {
		if !strings.Contains(webview, want) {
			t.Fatalf("webview failure text missing %q:\n%s", want, webview)
		}
	}

	startup := desktopFailureText(failureKindStartup, errors.New("port already in use"), logPath)
	for _, want := range []string{failureKindStartup, "port already in use", "已在运行", "被占用", logPath} {
		if !strings.Contains(startup, want) {
			t.Fatalf("startup failure text missing %q:\n%s", want, startup)
		}
	}
}

func TestEnsureWebviewDataDir(t *testing.T) {
	if err := ensureWebviewDataDir(""); err != nil {
		t.Fatalf("empty path should be skipped, got %v", err)
	}

	dir := filepath.Join(t.TempDir(), "shareme", "webview2")
	if err := ensureWebviewDataDir(dir); err != nil {
		t.Fatalf("writable dir rejected: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".desktop-probe")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("probe file should be removed, stat err = %v", err)
	}

	blocked := filepath.Join(t.TempDir(), "webview2")
	if err := os.WriteFile(blocked, []byte("x"), 0o644); err != nil {
		t.Fatalf("prepare blocking file: %v", err)
	}
	if err := ensureWebviewDataDir(blocked); err == nil {
		t.Fatalf("file occupying data dir path should fail")
	}
}

func TestDesktopWebviewDataPath(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("LocalAppData", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HOME", cache)

	got := desktopWebviewDataPath()
	if got == "" {
		t.Fatalf("webview data path must not be empty when user cache dir is available")
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("webview data path %q is not absolute", got)
	}
	if base := filepath.Base(got); base != "webview2" {
		t.Fatalf("webview data path %q does not end with webview2", got)
	}
	if dir := filepath.Base(filepath.Dir(got)); dir != "shareme" {
		t.Fatalf("webview data path %q is not under shareme", got)
	}
	if runtime.GOOS == "windows" {
		want := filepath.Join(cache, "shareme", "webview2")
		if got != want {
			t.Fatalf("webview data path = %q, want %q", got, want)
		}
	}
}
