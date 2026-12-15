//go:build windows

package desktopapp

import (
	"fmt"
	"os/exec"
	"syscall"
)

// revealCommandLine 构造资源管理器定位文件的原生命令行：/select 的逗号
// 必须紧贴路径引号，explorer 才能选中目标文件。
func revealCommandLine(path string) string {
	return fmt.Sprintf(`explorer.exe /select,"%s"`, path)
}

// revealInFileManager 在 Windows 资源管理器中打开并选中文件。
func revealInFileManager(path string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: revealCommandLine(path)}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
