package desktopapp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFloatballStateRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", floatballStateFile)

	if err := saveFloatballState(path, floatballState{X: 1840, Y: 320, Mode: string(floatballEdgeLeft)}); err != nil {
		t.Fatalf("saveFloatballState() error = %v", err)
	}

	state, ok, err := loadFloatballState(path)
	if err != nil {
		t.Fatalf("loadFloatballState() error = %v", err)
	}
	if !ok {
		t.Fatal("expected saved state to be loaded")
	}
	if state.X != 1840 || state.Y != 320 || state.Mode != string(floatballEdgeLeft) {
		t.Fatalf("unexpected loaded state: %#v", state)
	}
}

func TestLoadFloatballStateLegacyWithoutMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), floatballStateFile)
	if err := os.WriteFile(path, []byte(`{"x":120,"y":240}`), 0o600); err != nil {
		t.Fatalf("failed to write legacy state: %v", err)
	}

	state, ok, err := loadFloatballState(path)
	if err != nil {
		t.Fatalf("loadFloatballState() error = %v", err)
	}
	if !ok {
		t.Fatal("expected legacy state to be loaded")
	}
	if state.Mode != string(floatballEdgeNone) {
		t.Fatalf("expected legacy state without mode to normalize to none, got %q", state.Mode)
	}
}

func TestLoadFloatballStateUnknownModeNormalized(t *testing.T) {
	path := filepath.Join(t.TempDir(), floatballStateFile)
	if err := os.WriteFile(path, []byte(`{"x":10,"y":20,"mode":"bottom"}`), 0o600); err != nil {
		t.Fatalf("failed to write state: %v", err)
	}

	state, ok, err := loadFloatballState(path)
	if err != nil {
		t.Fatalf("loadFloatballState() error = %v", err)
	}
	if !ok {
		t.Fatal("expected state to be loaded")
	}
	if state.Mode != string(floatballEdgeNone) {
		t.Fatalf("expected unknown mode to normalize to none, got %q", state.Mode)
	}
}

func TestLoadFloatballStateMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), floatballStateFile)

	_, ok, err := loadFloatballState(path)
	if err != nil {
		t.Fatalf("loadFloatballState() error = %v", err)
	}
	if ok {
		t.Fatal("expected missing state file to be treated as first launch")
	}
}

func TestLoadFloatballStateCorruptedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), floatballStateFile)
	if err := os.WriteFile(path, []byte("{invalid-json"), 0o600); err != nil {
		t.Fatalf("failed to write corrupted state: %v", err)
	}

	if _, _, err := loadFloatballState(path); err == nil {
		t.Fatal("expected corrupted state file to return an error")
	}
}

func TestSaveFloatballStateCreatesMissingDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "dir", floatballStateFile)

	if err := saveFloatballState(path, floatballState{X: 8, Y: 0}); err != nil {
		t.Fatalf("saveFloatballState() error = %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected state file to exist: %v", err)
	}
}
