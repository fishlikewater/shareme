package updater

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadStateMissingFile(t *testing.T) {
	saved, err := loadState(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("loadState() error = %v", err)
	}
	if !saved.LastCheckAt.IsZero() || saved.ETag != "" || saved.LatestVersion != "" {
		t.Fatalf("expected zero state, got %#v", saved)
	}
}

func TestSaveAndLoadStateRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "update-state.json")
	checkedAt := time.Date(2026, 12, 4, 10, 30, 0, 0, time.UTC)
	want := state{
		LastCheckAt:     checkedAt,
		ETag:            `"etag-1"`,
		LatestVersion:   "v0.0.4",
		NotifiedVersion: "v0.0.4",
	}
	if err := saveState(path, want); err != nil {
		t.Fatalf("saveState() error = %v", err)
	}
	got, err := loadState(path)
	if err != nil {
		t.Fatalf("loadState() error = %v", err)
	}
	if !got.LastCheckAt.Equal(want.LastCheckAt) {
		t.Fatalf("LastCheckAt = %v, want %v", got.LastCheckAt, want.LastCheckAt)
	}
	if got.ETag != want.ETag || got.LatestVersion != want.LatestVersion || got.NotifiedVersion != want.NotifiedVersion {
		t.Fatalf("round trip mismatch: %#v", got)
	}
}

func TestLoadStateCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update-state.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if _, err := loadState(path); err == nil {
		t.Fatal("expected corrupt state error")
	}
}
