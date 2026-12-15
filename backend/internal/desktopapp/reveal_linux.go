//go:build linux

package desktopapp

import (
	"os/exec"
	"path/filepath"
)

// revealInFileManager 在 Linux 上用默认文件管理器打开文件所在目录
// （xdg-open 无统一的「选中文件」协议，定位到父目录）。
func revealInFileManager(path string) error {
	return exec.Command("xdg-open", filepath.Dir(path)).Run()
}
