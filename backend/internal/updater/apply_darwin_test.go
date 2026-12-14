//go:build darwin

package updater

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestExtractDMGStagesAppBundle 在 macOS runner 上真实创建 dmg 并解包：
// extractArtifact(.dmg) 应挂载镜像并把卷根 shareme.app 拷入暂存目录。
func TestExtractDMGStagesAppBundle(t *testing.T) {
	dir := t.TempDir()
	pkgRoot := filepath.Join(dir, "root")
	appDir := filepath.Join(pkgRoot, "shareme.app", "Contents", "MacOS")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatalf("mkdir app: %v", err)
	}
	binary := filepath.Join(appDir, "shareme")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write binary: %v", err)
	}

	archive := filepath.Join(dir, "shareme-darwin-test.dmg")
	out, err := exec.Command("hdiutil", "create", "-volname", "shareme", "-srcfolder", pkgRoot,
		"-ov", "-format", "UDZO", archive).CombinedOutput()
	if err != nil {
		t.Fatalf("create dmg: %v: %s", err, out)
	}

	staging := filepath.Join(dir, "staging")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatalf("mkdir staging: %v", err)
	}
	if err := extractArtifact(archive, staging); err != nil {
		t.Fatalf("extractArtifact(dmg): %v", err)
	}
	info, err := os.Stat(filepath.Join(staging, "shareme.app"))
	if err != nil || !info.IsDir() {
		t.Fatalf("staged shareme.app missing: err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(staging, "shareme.app", "Contents", "MacOS", "shareme")); err != nil {
		t.Fatalf("staged binary missing: %v", err)
	}
}
