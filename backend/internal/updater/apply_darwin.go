//go:build darwin

package updater

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func configureHelperCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func prepareApply(artifact, tempDir string) (ApplyArgs, error) {
	staging, err := stageArtifact(artifact, tempDir)
	if err != nil {
		return ApplyArgs{}, err
	}
	return planInstall(staging)
}

func planInstall(stagingDir string) (ApplyArgs, error) {
	exe, err := currentExecutable()
	if err != nil {
		return ApplyArgs{}, err
	}
	bundle, ok := bundlePathFromExecutable(exe)
	if !ok {
		return ApplyArgs{}, fmt.Errorf("无法从 %s 定位 .app 安装包", exe)
	}
	artifact := filepath.Join(stagingDir, "shareme.app")
	info, err := os.Stat(artifact)
	if err != nil || !info.IsDir() {
		return ApplyArgs{}, errors.New("更新包中缺少 shareme.app")
	}
	if err := ensureWritableDir(filepath.Dir(bundle)); err != nil {
		return ApplyArgs{}, err
	}
	return ApplyArgs{Target: exe, Artifact: artifact, Bundle: true}, nil
}

// replaceInstall swaps the whole .app bundle: the new bundle is copied next to
// the installed one (staging may live on another volume), the old bundle is
// renamed aside, and the new one takes its place. The returned rollback restores
// the old bundle when relaunching fails; commit removes the backup.
func replaceInstall(a ApplyArgs) (func(), func(), error) {
	if !a.Bundle {
		return nil, nil, errors.New("macOS 更新需要整包替换")
	}
	bundle, ok := bundlePathFromExecutable(a.Target)
	if !ok {
		return nil, nil, fmt.Errorf("无法从 %s 定位 .app 安装包", a.Target)
	}
	if info, err := os.Stat(a.Artifact); err != nil || !info.IsDir() {
		return nil, nil, errors.New("更新包中缺少 shareme.app")
	}
	parent := filepath.Dir(bundle)
	if err := ensureWritableDir(parent); err != nil {
		return nil, nil, err
	}
	stamp := time.Now().UnixNano()
	incoming := filepath.Join(parent, fmt.Sprintf(".shareme-new-%d.app", stamp))
	if err := copyDir(a.Artifact, incoming); err != nil {
		_ = os.RemoveAll(incoming)
		return nil, nil, fmt.Errorf("复制新版本失败: %w", err)
	}
	backup := filepath.Join(parent, fmt.Sprintf(".shareme-old-%d.app", stamp))
	if err := os.Rename(bundle, backup); err != nil {
		_ = os.RemoveAll(incoming)
		return nil, nil, fmt.Errorf("备份旧版本失败: %w", err)
	}
	if err := os.Rename(incoming, bundle); err != nil {
		_ = os.Rename(backup, bundle)
		_ = os.RemoveAll(incoming)
		return nil, nil, fmt.Errorf("替换旧版本失败: %w", err)
	}
	rollback := func() {
		_ = os.RemoveAll(bundle)
		_ = os.Rename(backup, bundle)
	}
	commit := func() {
		_ = os.RemoveAll(backup)
	}
	return rollback, commit, nil
}

func relaunchInstall(a ApplyArgs) error {
	bundle, ok := bundlePathFromExecutable(a.Target)
	if !ok {
		return fmt.Errorf("无法从 %s 定位 .app 安装包", a.Target)
	}
	if err := exec.Command("open", "-n", bundle).Run(); err == nil {
		return nil
	}
	return relaunchDirect(a.Target)
}

// extractDMG 只读挂载发布 dmg，把卷根的 shareme.app 拷入暂存目录，
// 供后续整包替换；detach 在拷贝完成后执行（含失败路径）。
func extractDMG(archivePath, destination string) error {
	mountPoint := filepath.Join(destination, ".dmg-mount")
	if err := os.MkdirAll(mountPoint, 0o755); err != nil {
		return fmt.Errorf("创建 dmg 挂载点失败: %w", err)
	}
	out, err := exec.Command("hdiutil", "attach", "-nobrowse", "-readonly", "-noautoopen",
		"-mountpoint", mountPoint, archivePath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("挂载 dmg 失败: %v: %s", err, strings.TrimSpace(string(out)))
	}
	defer exec.Command("hdiutil", "detach", mountPoint, "-quiet").Run()
	source := filepath.Join(mountPoint, "shareme.app")
	if info, err := os.Stat(source); err != nil || !info.IsDir() {
		return errors.New("更新包中缺少 shareme.app")
	}
	if err := copyDir(source, filepath.Join(destination, "shareme.app")); err != nil {
		return fmt.Errorf("复制新版本失败: %w", err)
	}
	return nil
}

func copyDir(source, destination string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm()|0o700)
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		return copyFileWithMode(path, target, info.Mode().Perm())
	})
}

func copyFileWithMode(source, target string, mode fs.FileMode) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	if mode == 0 {
		mode = 0o644
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}
