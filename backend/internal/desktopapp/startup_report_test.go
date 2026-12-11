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

	startup := desktopFailureText(failureKindStartup, errors.New("port already in use"), logPath)
	for _, want := range []string{failureKindStartup, "port already in use", "已在运行", "被占用", logPath} {
		if !strings.Contains(startup, want) {
			t.Fatalf("startup failure text missing %q:\n%s", want, startup)
		}
	}
}
