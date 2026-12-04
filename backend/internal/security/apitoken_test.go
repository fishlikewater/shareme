package security

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLoadOrCreateAPITokenPrefersEnvironment(t *testing.T) {
	t.Setenv("SHAREME_API_TOKEN", "env-token")
	dataDir := t.TempDir()

	token, err := LoadOrCreateAPIToken(dataDir)
	if err != nil {
		t.Fatalf("LoadOrCreateAPIToken() error = %v", err)
	}
	if token != "env-token" {
		t.Fatalf("expected env token, got %q", token)
	}
	if _, err := os.Stat(filepath.Join(dataDir, apiTokenFileName)); !os.IsNotExist(err) {
		t.Fatal("expected env override to skip token file creation")
	}
}

func TestLoadOrCreateAPITokenPersistsAndReusesGeneratedToken(t *testing.T) {
	t.Setenv("SHAREME_API_TOKEN", "")
	dataDir := t.TempDir()

	first, err := LoadOrCreateAPIToken(dataDir)
	if err != nil {
		t.Fatalf("LoadOrCreateAPIToken() error = %v", err)
	}
	if len(first) != 64 {
		t.Fatalf("expected 32-byte hex token, got %q", first)
	}

	persisted, err := os.ReadFile(filepath.Join(dataDir, apiTokenFileName))
	if err != nil {
		t.Fatalf("expected token file to be written: %v", err)
	}
	if string(persisted) != first {
		t.Fatalf("expected persisted token %q, got %q", first, string(persisted))
	}

	// Windows synthesizes permission bits from the read-only attribute, so the
	// 0600 requirement is only observable on POSIX filesystems.
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dataDir, apiTokenFileName))
		if err != nil {
			t.Fatalf("stat token file: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("expected token file mode 0600, got %04o", perm)
		}
	}

	second, err := LoadOrCreateAPIToken(dataDir)
	if err != nil {
		t.Fatalf("second LoadOrCreateAPIToken() error = %v", err)
	}
	if second != first {
		t.Fatalf("expected stable token reuse, got %q then %q", first, second)
	}
}

func TestLoadOrCreateAPITokenRequiresDataDirWithoutEnvironment(t *testing.T) {
	t.Setenv("SHAREME_API_TOKEN", "")

	if _, err := LoadOrCreateAPIToken(""); err == nil {
		t.Fatal("expected error when data dir is empty and no env token is set")
	}
}
