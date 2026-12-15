//go:build darwin

package desktopapp

import "os/exec"

// revealInFileManager 在 macOS 访达中定位并选中文件。
func revealInFileManager(path string) error {
	return exec.Command("open", "-R", path).Run()
}
