//go:build windows

package updater

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPrepareApplyBuildsInstallerHelper(t *testing.T) {
	dir := t.TempDir()
	updateDir := filepath.Join(dir, "update")
	if err := os.MkdirAll(updateDir, 0o755); err != nil {
		t.Fatalf("创建更新目录: %v", err)
	}
	artifact := filepath.Join(updateDir, "shareme-setup-0.0.5.exe")
	if err := os.WriteFile(artifact, []byte("setup-payload"), 0o644); err != nil {
		t.Fatalf("写入安装包: %v", err)
	}

	args, err := prepareApply(artifact, dir)
	if err != nil {
		t.Fatalf("prepareApply: %v", err)
	}
	if args.Installer != artifact {
		t.Fatalf("Installer = %q, want %q", args.Installer, artifact)
	}
	exe, err := currentExecutable()
	if err != nil {
		t.Fatalf("currentExecutable: %v", err)
	}
	if args.Target != exe {
		t.Fatalf("Target = %q, want %q", args.Target, exe)
	}
	if args.Artifact != "" {
		t.Fatalf("安装包模式不应携带 Artifact，got %q", args.Artifact)
	}
	if args.HelperPath == "" {
		t.Fatal("HelperPath 为空")
	}
	helperBytes, err := os.ReadFile(args.HelperPath)
	if err != nil {
		t.Fatalf("读取 helper: %v", err)
	}
	exeBytes, err := os.ReadFile(exe)
	if err != nil {
		t.Fatalf("读取当前 exe: %v", err)
	}
	if !bytes.Equal(helperBytes, exeBytes) {
		t.Fatal("helper 应为当前 exe 的字节副本")
	}
}

func TestPrepareApplyRequiresInstallerArtifact(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "update", "shareme-setup-0.0.5.exe")
	if _, err := prepareApply(missing, dir); err == nil {
		t.Fatal("安装包缺失时 prepareApply 应报错")
	}
}
