package updater

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if handled, code := TryRunApply(os.Args); handled {
		os.Exit(code)
	}
	if marker := os.Getenv(testInstallerMarkerEnv); marker != "" {
		if os.Getenv(testInstallerFailEnv) == "1" {
			os.Exit(1)
		}
		_ = os.WriteFile(marker, []byte(strings.Join(os.Args[1:], " ")), 0o644)
		os.Exit(0)
	}
	if marker := os.Getenv(testRelaunchMarkerEnv); marker != "" {
		_ = os.WriteFile(marker, []byte("relaunched"), 0o644)
		os.Exit(0)
	}
	if raw := os.Getenv(testSleepEnv); raw != "" {
		milliseconds, _ := strconv.Atoi(raw)
		time.Sleep(time.Duration(milliseconds) * time.Millisecond)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestApplyHelperReplacesInstallAfterExitAndRelaunches(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS 整包替换依赖真实 .app bundle 与 LaunchServices，由构建与单元测试覆盖")
	}
	dir := t.TempDir()
	testExe, err := os.Executable()
	if err != nil {
		t.Fatalf("定位测试二进制: %v", err)
	}
	testBytes, err := os.ReadFile(testExe)
	if err != nil {
		t.Fatalf("读取测试二进制: %v", err)
	}
	exeName := installedExeName()
	staging := filepath.Join(dir, "staging")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatalf("创建 staging: %v", err)
	}
	artifact := filepath.Join(staging, exeName)
	if err := os.WriteFile(artifact, testBytes, 0o755); err != nil {
		t.Fatalf("写入新版本: %v", err)
	}
	installDir := filepath.Join(dir, "installed")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatalf("创建安装目录: %v", err)
	}
	target := filepath.Join(installDir, exeName)
	if err := os.WriteFile(target, []byte("old-version"), 0o755); err != nil {
		t.Fatalf("写入旧版本: %v", err)
	}
	logPath := filepath.Join(dir, "logs", "update.log")
	marker := filepath.Join(dir, "relaunched.txt")

	oldProcess := startSleepChild(t, 15*time.Second)
	helper := exec.Command(artifact, "--apply-update",
		"--wait-pid", strconv.Itoa(oldProcess.Process.Pid),
		"--target", target,
		"--artifact", artifact,
		"--relaunch",
		"--log", logPath,
	)
	helper.Env = append(os.Environ(), testRelaunchMarkerEnv+"="+marker)
	if err := helper.Start(); err != nil {
		t.Fatalf("启动更新助手: %v", err)
	}

	waitForLogText(t, logPath, "等待进程", 10*time.Second)
	if !processAlive(oldProcess.Process.Pid) {
		t.Fatal("旧进程在断言前意外退出")
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "old-version" {
		t.Fatalf("旧进程退出前 target 已被修改: len=%d, err=%v, log=%s", len(data), err, readTextFile(logPath))
	}

	if err := oldProcess.Process.Kill(); err != nil {
		t.Fatalf("结束后旧进程: %v", err)
	}
	if err := helper.Wait(); err != nil {
		t.Fatalf("更新助手失败: %v\n%s", err, readTextFile(logPath))
	}
	installed, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("读取 target: %v", err)
	}
	if !bytes.Equal(installed, testBytes) {
		t.Fatal("target 内容未替换为新版本")
	}
	waitForFile(t, marker, 5*time.Second)
	if data, _ := os.ReadFile(marker); string(data) != "relaunched" {
		t.Fatalf("重启标记内容 = %q", data)
	}
	logText := readTextFile(logPath)
	for _, want := range []string{"等待进程", "开始替换", "已启动新版本"} {
		if !strings.Contains(logText, want) {
			t.Fatalf("update.log 缺少 %q:\n%s", want, logText)
		}
	}
}

func TestApplyHelperKeepsTargetWhenArtifactMissing(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS 整包替换由单元测试覆盖")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, installedExeName())
	if err := os.WriteFile(target, []byte("old-version"), 0o755); err != nil {
		t.Fatalf("写入旧版本: %v", err)
	}
	logPath := filepath.Join(dir, "logs", "update.log")
	missing := filepath.Join(dir, "missing", "shareme")

	oldProcess := startSleepChild(t, 100*time.Millisecond)
	helper := exec.Command(os.Args[0], "--apply-update",
		"--wait-pid", strconv.Itoa(oldProcess.Process.Pid),
		"--target", target,
		"--artifact", missing,
		"--log", logPath,
	)
	err := helper.Run()
	if err == nil {
		t.Fatal("更新包缺失时助手应返回非零退出码")
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("助手退出错误 = %v, want exit code 1", err)
	}
	data, readErr := os.ReadFile(target)
	if readErr != nil || string(data) != "old-version" {
		t.Fatalf("替换失败后旧版本应保持不变: %q, err = %v", data, readErr)
	}
	if logText := readTextFile(logPath); !strings.Contains(logText, "更新失败") {
		t.Fatalf("update.log 缺少失败记录:\n%s", logText)
	}
}

func TestApplyInstallerRunsSetupAfterExit(t *testing.T) {
	dir := t.TempDir()
	testExe, err := os.Executable()
	if err != nil {
		t.Fatalf("定位测试二进制: %v", err)
	}
	testBytes, err := os.ReadFile(testExe)
	if err != nil {
		t.Fatalf("读取测试二进制: %v", err)
	}
	updateDir := filepath.Join(dir, "update")
	if err := os.MkdirAll(updateDir, 0o755); err != nil {
		t.Fatalf("创建更新目录: %v", err)
	}
	installer := filepath.Join(updateDir, "shareme-setup-0.0.5.exe")
	if err := os.WriteFile(installer, testBytes, 0o755); err != nil {
		t.Fatalf("写入假安装包: %v", err)
	}
	target := filepath.Join(dir, installedExeName())
	if err := os.WriteFile(target, []byte("old-version"), 0o755); err != nil {
		t.Fatalf("写入旧版本: %v", err)
	}
	logPath := filepath.Join(dir, "logs", "update.log")
	marker := filepath.Join(dir, "installer-args.txt")

	oldProcess := startSleepChild(t, 15*time.Second)
	helper := exec.Command(os.Args[0], "--apply-update",
		"--wait-pid", strconv.Itoa(oldProcess.Process.Pid),
		"--target", target,
		"--installer", installer,
		"--log", logPath,
	)
	helper.Env = append(os.Environ(), testInstallerMarkerEnv+"="+marker)
	if err := helper.Start(); err != nil {
		t.Fatalf("启动更新助手: %v", err)
	}

	waitForLogText(t, logPath, "等待进程", 10*time.Second)
	observeDeadline := time.Now().Add(1200 * time.Millisecond)
	for time.Now().Before(observeDeadline) {
		if _, statErr := os.Stat(marker); !os.IsNotExist(statErr) {
			t.Fatalf("旧进程退出前安装包已被运行, stat error = %v", statErr)
		}
		if logText := readTextFile(logPath); strings.Contains(logText, "运行安装包") {
			t.Fatalf("旧进程退出前已开始运行安装包:\n%s", logText)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !processAlive(oldProcess.Process.Pid) {
		t.Fatal("旧进程在断言前意外退出")
	}

	if err := oldProcess.Process.Kill(); err != nil {
		t.Fatalf("结束后旧进程: %v", err)
	}
	if err := helper.Wait(); err != nil {
		t.Fatalf("更新助手失败: %v\n%s", err, readTextFile(logPath))
	}
	waitForFile(t, marker, 5*time.Second)
	args := readTextFile(marker)
	for _, want := range []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/CURRENTUSER", "/LOG="} {
		if !strings.Contains(args, want) {
			t.Fatalf("安装包参数缺少 %q: %s", want, args)
		}
	}
	if !strings.Contains(args, "installer.log") {
		t.Fatalf("安装包 /LOG 未指向 installer.log: %s", args)
	}
	logText := readTextFile(logPath)
	for _, want := range []string{"运行安装包", "安装包执行完成"} {
		if !strings.Contains(logText, want) {
			t.Fatalf("update.log 缺少 %q:\n%s", want, logText)
		}
	}
	if data, readErr := os.ReadFile(target); readErr != nil || string(data) != "old-version" {
		t.Fatalf("安装包模式不应直接替换 exe: %q, err = %v", data, readErr)
	}
}

func TestApplyInstallerFailsWithReadableError(t *testing.T) {
	dir := t.TempDir()
	testExe, err := os.Executable()
	if err != nil {
		t.Fatalf("定位测试二进制: %v", err)
	}
	testBytes, err := os.ReadFile(testExe)
	if err != nil {
		t.Fatalf("读取测试二进制: %v", err)
	}
	installer := filepath.Join(dir, "shareme-setup-0.0.5.exe")
	if err := os.WriteFile(installer, testBytes, 0o755); err != nil {
		t.Fatalf("写入假安装包: %v", err)
	}
	target := filepath.Join(dir, installedExeName())
	if err := os.WriteFile(target, []byte("old-version"), 0o755); err != nil {
		t.Fatalf("写入旧版本: %v", err)
	}
	logPath := filepath.Join(dir, "logs", "update.log")
	marker := filepath.Join(dir, "installer-args.txt")

	oldProcess := startSleepChild(t, 100*time.Millisecond)
	helper := exec.Command(os.Args[0], "--apply-update",
		"--wait-pid", strconv.Itoa(oldProcess.Process.Pid),
		"--target", target,
		"--installer", installer,
		"--log", logPath,
	)
	helper.Env = append(os.Environ(),
		testInstallerMarkerEnv+"="+marker,
		testInstallerFailEnv+"=1",
	)
	err = helper.Run()
	if err == nil {
		t.Fatal("安装包失败时助手应返回非零退出码")
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("助手退出错误 = %v, want exit code 1", err)
	}
	if logText := readTextFile(logPath); !strings.Contains(logText, "安装包执行失败") {
		t.Fatalf("update.log 缺少失败记录:\n%s", logText)
	}
	if data, readErr := os.ReadFile(target); readErr != nil || string(data) != "old-version" {
		t.Fatalf("失败后不应修改 target: %q, err = %v", data, readErr)
	}
}

func installedExeName() string {
	if runtime.GOOS == "windows" {
		return "shareme.exe"
	}
	return "shareme"
}

func waitForFile(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("等待文件出现超时: %s", path)
}

func waitForLogText(t *testing.T, path, want string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if strings.Contains(readTextFile(path), want) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("等待日志内容 %q 超时:\n%s", want, readTextFile(path))
}

func readTextFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}
