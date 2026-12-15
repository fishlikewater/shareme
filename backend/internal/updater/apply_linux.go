//go:build linux

package updater

import (
	"os/exec"
	"path/filepath"
	"syscall"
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
	artifact := filepath.Join(stagingDir, "usr", "bin", "shareme")
	if err := requireFile(artifact, "shareme"); err != nil {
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
