package desktopapp

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadWorkbenchStateMissingDefaultsExpanded(t *testing.T) {
	path := filepath.Join(t.TempDir(), workbenchStateFile)

	state, ok, err := loadWorkbenchState(path)
	if err != nil {
		t.Fatalf("load missing state: %v", err)
	}
	if ok || state.SidebarCollapsed {
		t.Fatalf("missing file = (%+v, ok=%v), want zero state and ok=false", state, ok)
	}
}

func TestWorkbenchStateRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), workbenchStateFile)

	if err := saveWorkbenchState(path, workbenchState{SidebarCollapsed: true}); err != nil {
		t.Fatalf("save: %v", err)
	}
	state, ok, err := loadWorkbenchState(path)
	if err != nil || !ok || !state.SidebarCollapsed {
		t.Fatalf("load = (%+v, ok=%v, err=%v), want collapsed state", state, ok, err)
	}

	if err := saveWorkbenchState(path, workbenchState{SidebarCollapsed: false}); err != nil {
		t.Fatalf("save expanded: %v", err)
	}
	state, ok, err = loadWorkbenchState(path)
	if err != nil || !ok || state.SidebarCollapsed {
		t.Fatalf("load = (%+v, ok=%v, err=%v), want expanded state", state, ok, err)
	}
}

func TestSaveWorkbenchStateCreatesDirs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "dir", workbenchStateFile)

	if err := saveWorkbenchState(path, workbenchState{SidebarCollapsed: true}); err != nil {
		t.Fatalf("save into nested dir: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("state file not written: %v", err)
	}
}

func TestLoadWorkbenchStateCorruptFallsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), workbenchStateFile)
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	state, ok, err := loadWorkbenchState(path)
	if err == nil {
		t.Fatalf("corrupt state: err = nil, want error")
	}
	if ok || state.SidebarCollapsed {
		t.Fatalf("corrupt state = (%+v, ok=%v), want zero state and ok=false", state, ok)
	}
}

func TestLoadWorkbenchStateUnreadable(t *testing.T) {
	// 目录当文件读：读取失败必须返回 error 而不是静默展开。
	path := t.TempDir()

	_, ok, err := loadWorkbenchState(path)
	if err == nil {
		t.Fatalf("reading a directory: err = nil, want error")
	}
	if ok {
		t.Fatalf("reading a directory: ok = true, want false")
	}
}

func TestSaveWorkbenchStateError(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 父路径是普通文件：MkdirAll 失败。
	err := saveWorkbenchState(filepath.Join(blocker, workbenchStateFile), workbenchState{SidebarCollapsed: true})
	if err == nil {
		t.Fatalf("save under a file: err = nil, want error")
	}
}

func TestInitialWorkbenchCollapsed(t *testing.T) {
	dataDir := t.TempDir()

	if got := initialWorkbenchCollapsed(dataDir); got {
		t.Fatalf("missing state: initial = true, want expanded")
	}

	path := filepath.Join(dataDir, workbenchStateFile)
	if err := saveWorkbenchState(path, workbenchState{SidebarCollapsed: true}); err != nil {
		t.Fatal(err)
	}
	if got := initialWorkbenchCollapsed(dataDir); !got {
		t.Fatalf("persisted collapsed: initial = false, want true")
	}

	if err := os.WriteFile(path, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := initialWorkbenchCollapsed(dataDir); got {
		t.Fatalf("corrupt state: initial = true, want expanded fallback")
	}
}

func TestWorkbenchStateSaverPersistsLatest(t *testing.T) {
	path := filepath.Join(t.TempDir(), workbenchStateFile)
	saver := newWorkbenchStateSaver(path)

	for i := 0; i < 50; i++ {
		saver.Save(i%2 == 0)
	}
	saver.Save(false)

	deadline := time.Now().Add(3 * time.Second)
	for {
		state, ok, err := loadWorkbenchState(path)
		if ok && err == nil && !state.SidebarCollapsed {
			return
		}
		if time.Now().After(deadline) {
			got := "(missing)"
			if ok {
				got = "collapsed=" + boolText(state.SidebarCollapsed)
			}
			t.Fatalf("final state = %s (ok=%v, err=%v), want expanded", got, ok, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func boolText(v bool) string {
	if v {
		return "true"
	}
	return "false"
}
