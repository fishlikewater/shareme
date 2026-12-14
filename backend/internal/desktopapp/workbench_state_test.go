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

func TestInitialWorkbenchState(t *testing.T) {
	dataDir := t.TempDir()

	state := initialWorkbenchState(dataDir)
	if state.SidebarCollapsed || state.ThemeDark {
		t.Fatalf("missing state = %+v, want zero state", state)
	}

	path := filepath.Join(dataDir, workbenchStateFile)
	if err := saveWorkbenchState(path, workbenchState{SidebarCollapsed: true, ThemeDark: true}); err != nil {
		t.Fatal(err)
	}
	state = initialWorkbenchState(dataDir)
	if !state.SidebarCollapsed || !state.ThemeDark {
		t.Fatalf("persisted state = %+v, want collapsed+dark", state)
	}

	if err := os.WriteFile(path, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	state = initialWorkbenchState(dataDir)
	if state.SidebarCollapsed || state.ThemeDark {
		t.Fatalf("corrupt state = %+v, want zero fallback", state)
	}
}

func TestWorkbenchStateSaverPersistsLatest(t *testing.T) {
	path := filepath.Join(t.TempDir(), workbenchStateFile)
	saver := newWorkbenchStateSaver(path, workbenchState{})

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

func TestInitialWorkbenchThemeDark(t *testing.T) {
	dataDir := t.TempDir()

	state := initialWorkbenchState(dataDir)
	if state.ThemeDark {
		t.Fatalf("missing state: initial = true, want light")
	}

	path := filepath.Join(dataDir, workbenchStateFile)
	if err := saveWorkbenchState(path, workbenchState{ThemeDark: true}); err != nil {
		t.Fatal(err)
	}
	if state := initialWorkbenchState(dataDir); !state.ThemeDark {
		t.Fatalf("persisted dark: initial = false, want true")
	}

	if err := os.WriteFile(path, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if state := initialWorkbenchState(dataDir); state.ThemeDark {
		t.Fatalf("corrupt state: initial = true, want light fallback")
	}
}

func TestWorkbenchStateSaverMergesFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), workbenchStateFile)
	saver := newWorkbenchStateSaver(path, workbenchState{})
	saver.SaveTheme(true)
	saver.SaveSidebar(true)

	deadline := time.Now().Add(3 * time.Second)
	for {
		state, ok, err := loadWorkbenchState(path)
		if ok && err == nil && state.ThemeDark && state.SidebarCollapsed {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("final state = %+v (ok=%v, err=%v), want dark+collapsed", state, ok, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestWorkbenchStateSaverPreservesUntouchedField 复现重启场景：saver 以磁盘
// 状态为种子，重启后只切换折叠不得把主题写回默认值（反之亦然）。
func TestWorkbenchStateSaverPreservesUntouchedField(t *testing.T) {
	path := filepath.Join(t.TempDir(), workbenchStateFile)
	persisted := workbenchState{SidebarCollapsed: true, ThemeDark: true}
	if err := saveWorkbenchState(path, persisted); err != nil {
		t.Fatal(err)
	}

	saver := newWorkbenchStateSaver(path, persisted)
	saver.SaveSidebar(false)

	deadline := time.Now().Add(3 * time.Second)
	for {
		state, ok, err := loadWorkbenchState(path)
		if ok && err == nil && !state.SidebarCollapsed && state.ThemeDark {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("theme preference clobbered after unrelated sidebar toggle: %+v (ok=%v, err=%v)", state, ok, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
