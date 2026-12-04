//go:build windows

package updater

import (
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

func planInstall(stagingDir string) (ApplyArgs, error) {
	exe, err := currentExecutable()
	if err != nil {
		return ApplyArgs{}, err
	}
	artifact := filepath.Join(stagingDir, "shareme.exe")
	if err := requireFile(artifact, "shareme.exe"); err != nil {
		return ApplyArgs{}, err
	}
	if err := ensureWritableDir(filepath.Dir(exe)); err != nil {
		return ApplyArgs{}, err
	}
	return ApplyArgs{Target: exe, Artifact: artifact}, nil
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
