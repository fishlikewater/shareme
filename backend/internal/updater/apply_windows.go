//go:build windows

package updater

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func processAlive(pid int) bool {
	handle, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(handle)
	event, err := syscall.WaitForSingleObject(handle, 0)
	if err != nil {
		return false
	}
	return event == syscall.WAIT_TIMEOUT
}

func configureHelperCommand(cmd *exec.Cmd) {}

// prepareApply copies the running executable aside as the update helper; the
// helper runs the verified installer silently after this process exits.
func prepareApply(artifact, tempDir string) (ApplyArgs, error) {
	exe, err := currentExecutable()
	if err != nil {
		return ApplyArgs{}, err
	}
	if err := requireFile(artifact, "shareme-setup.exe"); err != nil {
		return ApplyArgs{}, err
	}
	helperDir := filepath.Join(tempDir, "update", "helper")
	if err := os.MkdirAll(helperDir, 0o755); err != nil {
		return ApplyArgs{}, fmt.Errorf("创建更新助手目录失败: %w", err)
	}
	helper := filepath.Join(helperDir, "shareme-update-setup.exe")
	if err := replaceFile(exe, helper); err != nil {
		return ApplyArgs{}, fmt.Errorf("准备更新助手失败: %w", err)
	}
	return ApplyArgs{Target: exe, Installer: artifact, HelperPath: helper}, nil
}

func replaceInstall(a ApplyArgs) (func(), func(), error) {
	if err := replaceFileWithRetries(a.Artifact, a.Target, replaceAttempts, replaceRetryDelay); err != nil {
		return nil, nil, err
	}
	return noop, noop, nil
}

func relaunchInstall(a ApplyArgs) error {
	return relaunchDirect(a.Target)
}
