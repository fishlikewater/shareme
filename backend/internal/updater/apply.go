package updater

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"shareme/backend/internal/config"
)

const (
	applyWaitTimeout     = 60 * time.Second
	applyPollInterval    = 200 * time.Millisecond
	updateLogFileName    = "update.log"
	installerLogFileName = "installer.log"
	stagingDirName       = "staging"
	replaceAttempts      = 10
	replaceRetryDelay    = 300 * time.Millisecond
)

// ApplyArgs describes the installed target and the staged replacement handed
// to the update helper process. Installer mode runs the verified installer
// silently instead of replacing Artifact directly; HelperPath names the
// executable that performs the update.
type ApplyArgs struct {
	WaitPID    int
	Target     string
	Artifact   string
	Installer  string
	HelperPath string
	Bundle     bool
	Relaunch   bool
	LogPath    string
}

// TryRunApply handles the update helper entry point. It reports whether the
// current process was started as a helper and the exit code to use.
func TryRunApply(args []string) (bool, int) {
	if len(args) < 2 || args[1] != "--apply-update" {
		return false, 0
	}
	parsed, err := parseApplyArgs(args[2:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "shareme 更新助手:", err)
		appendApplyLog(parsed.LogPath, "参数错误: "+err.Error())
		return true, 1
	}
	if err := runApply(parsed); err != nil {
		fmt.Fprintln(os.Stderr, "shareme 更新助手:", err)
		appendApplyLog(parsed.LogPath, "更新失败: "+err.Error())
		return true, 1
	}
	return true, 0
}

// Apply prepares the platform install plan and starts the detached update
// helper, which installs the verified artifact once this process exits. The
// caller is expected to quit the application afterwards.
func (s *Service) Apply() error {
	artifact, _, ok := s.ReadyArtifact()
	if !ok {
		return errors.New("没有可安装的更新包，请先下载")
	}
	args, err := prepareApply(artifact, s.opts.TempDir)
	if err != nil {
		return err
	}
	args.WaitPID = os.Getpid()
	args.Relaunch = true
	args.LogPath = s.applyLogPath()
	return startApplyHelper(args)
}

// stageArtifact extracts the verified artifact into the shared staging
// directory used by platforms that replace files directly.
func stageArtifact(artifact, tempDir string) (string, error) {
	staging := filepath.Join(tempDir, "update", stagingDirName)
	if err := os.RemoveAll(staging); err != nil {
		return "", fmt.Errorf("清理更新暂存目录失败: %w", err)
	}
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return "", fmt.Errorf("创建更新暂存目录失败: %w", err)
	}
	if err := extractArtifact(artifact, staging); err != nil {
		return "", err
	}
	return staging, nil
}

func (s *Service) applyLogPath() string {
	if dir := strings.TrimSpace(s.opts.DataDir); dir != "" {
		return filepath.Join(config.ResolveLayout(dir).LogDir, updateLogFileName)
	}
	return defaultApplyLogPath()
}

func parseApplyArgs(args []string) (ApplyArgs, error) {
	flags := flag.NewFlagSet("apply-update", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	waitPID := flags.Int("wait-pid", 0, "")
	target := flags.String("target", "", "")
	artifact := flags.String("artifact", "", "")
	installer := flags.String("installer", "", "")
	bundle := flags.Bool("bundle", false, "")
	relaunch := flags.Bool("relaunch", false, "")
	logPath := flags.String("log", "", "")
	if err := flags.Parse(args); err != nil {
		return ApplyArgs{}, fmt.Errorf("更新助手参数错误: %w", err)
	}
	parsed := ApplyArgs{
		WaitPID:   *waitPID,
		Target:    strings.TrimSpace(*target),
		Artifact:  strings.TrimSpace(*artifact),
		Installer: strings.TrimSpace(*installer),
		Bundle:    *bundle,
		Relaunch:  *relaunch,
		LogPath:   strings.TrimSpace(*logPath),
	}
	if parsed.WaitPID <= 0 {
		return parsed, errors.New("更新助手缺少有效的 --wait-pid")
	}
	if parsed.Target == "" {
		return parsed, errors.New("更新助手缺少 --target")
	}
	if parsed.Artifact == "" && parsed.Installer == "" {
		return parsed, errors.New("更新助手缺少 --artifact 或 --installer")
	}
	return parsed, nil
}

func applyFlagArgs(a ApplyArgs) []string {
	args := []string{
		"--apply-update",
		"--wait-pid", strconv.Itoa(a.WaitPID),
		"--target", a.Target,
	}
	if a.Artifact != "" {
		args = append(args, "--artifact", a.Artifact)
	}
	if a.Installer != "" {
		args = append(args, "--installer", a.Installer)
	}
	if a.Bundle {
		args = append(args, "--bundle")
	}
	if a.Relaunch {
		args = append(args, "--relaunch")
	}
	if a.LogPath != "" {
		args = append(args, "--log", a.LogPath)
	}
	return args
}

func runApply(a ApplyArgs) error {
	if a.LogPath == "" {
		a.LogPath = defaultApplyLogPath()
	}
	appendApplyLog(a.LogPath, fmt.Sprintf("更新助手启动，等待进程 %d 退出", a.WaitPID))
	if err := waitProcessExit(a.WaitPID, applyWaitTimeout); err != nil {
		return err
	}
	if a.Installer != "" {
		return runInstallerApply(a)
	}
	return runReplaceApply(a)
}

func runInstallerApply(a ApplyArgs) error {
	appendApplyLog(a.LogPath, "旧进程已退出，运行安装包 "+a.Installer)
	installerLog := filepath.Join(filepath.Dir(a.LogPath), installerLogFileName)
	command := exec.Command(a.Installer,
		"/VERYSILENT",
		"/SUPPRESSMSGBOXES",
		"/NORESTART",
		"/CURRENTUSER",
		"/LOG="+installerLog,
	)
	command.Dir = filepath.Dir(a.Installer)
	if err := command.Run(); err != nil {
		return fmt.Errorf("安装包执行失败: %w", err)
	}
	appendApplyLog(a.LogPath, "安装包执行完成，安装器将启动新版本")
	return nil
}

func runReplaceApply(a ApplyArgs) error {
	appendApplyLog(a.LogPath, "旧进程已退出，开始替换 "+a.Target)
	rollback, commit, err := replaceInstall(a)
	if err != nil {
		return err
	}
	if a.Relaunch {
		if err := relaunchInstall(a); err != nil {
			rollback()
			return err
		}
		appendApplyLog(a.LogPath, "已启动新版本")
	}
	commit()
	return nil
}

func startApplyHelper(a ApplyArgs) error {
	helper := a.HelperPath
	if helper == "" {
		helper = a.Artifact
	}
	command := exec.Command(helper, applyFlagArgs(a)...)
	command.Dir = filepath.Dir(helper)
	configureHelperCommand(command)
	if err := command.Start(); err != nil {
		return fmt.Errorf("启动更新助手失败: %w", err)
	}
	return command.Process.Release()
}

func waitProcessExit(pid int, timeout time.Duration) error {
	if pid <= 0 {
		return nil
	}
	deadline := time.Now().Add(timeout)
	for processAlive(pid) {
		if time.Now().After(deadline) {
			return fmt.Errorf("等待旧进程 %d 退出超时（%s）", pid, timeout)
		}
		time.Sleep(applyPollInterval)
	}
	return nil
}

func appendApplyLog(path, message string) {
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	fmt.Fprintf(file, "%s %s\n", time.Now().Format(time.RFC3339), message)
}

func defaultApplyLogPath() string {
	layout, err := config.ResolveDefaultLayout()
	if err != nil {
		return ""
	}
	return filepath.Join(layout.LogDir, updateLogFileName)
}

func currentExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("定位当前程序失败: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Clean(exe), nil
}

func ensureWritableDir(dir string) error {
	probe, err := os.CreateTemp(dir, ".shareme-install-check-*")
	if err != nil {
		return fmt.Errorf("安装目录不可写：%s（请从 Release 页面手动下载安装）: %w", dir, err)
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return nil
}

func requireFile(path, name string) error {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return fmt.Errorf("更新包中缺少可执行文件 %s", name)
	}
	return nil
}

// bundlePathFromExecutable derives the .app bundle directory from an executable
// path of the form <bundle>.app/Contents/MacOS/<name>.
func bundlePathFromExecutable(exePath string) (string, bool) {
	cleaned := filepath.Clean(exePath)
	macosDir := filepath.Dir(cleaned)
	contentsDir := filepath.Dir(macosDir)
	bundleDir := filepath.Dir(contentsDir)
	if filepath.Base(macosDir) != "MacOS" || filepath.Base(contentsDir) != "Contents" {
		return "", false
	}
	if !strings.HasSuffix(strings.ToLower(filepath.Base(bundleDir)), ".app") {
		return "", false
	}
	return bundleDir, true
}

func replaceFileWithRetries(source, target string, attempts int, delay time.Duration) error {
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		lastErr = replaceFile(source, target)
		if lastErr == nil {
			return nil
		}
		if attempt < attempts-1 {
			time.Sleep(delay)
		}
	}
	return fmt.Errorf("替换安装文件失败（目标可能仍被占用）: %w", lastErr)
}

func replaceFile(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("读取更新文件失败: %w", err)
	}
	defer in.Close()
	temp, err := os.CreateTemp(filepath.Dir(target), ".shareme-update-*")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tempPath := temp.Name()
	_, copyErr := io.Copy(temp, in)
	closeErr := temp.Close()
	if copyErr != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("写入临时文件失败: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("写入临时文件失败: %w", closeErr)
	}
	if err := os.Chmod(tempPath, 0o755); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("设置执行权限失败: %w", err)
	}
	if err := os.Rename(tempPath, target); err != nil {
		_ = os.Remove(tempPath)
		return err
	}
	return nil
}

func relaunchDirect(target string) error {
	command := exec.Command(target)
	command.Dir = filepath.Dir(target)
	if err := command.Start(); err != nil {
		return fmt.Errorf("启动新版本失败: %w", err)
	}
	return command.Process.Release()
}

func extractArtifact(archivePath, destination string) error {
	lower := strings.ToLower(archivePath)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		return extractZip(archivePath, destination)
	case strings.HasSuffix(lower, ".dmg"):
		return extractDMG(archivePath, destination)
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return extractTarGz(archivePath, destination)
	case strings.HasSuffix(lower, ".deb"):
		return extractDeb(archivePath, destination)
	default:
		return fmt.Errorf("不支持的更新包格式: %s", filepath.Base(archivePath))
	}
}

func extractDeb(archivePath, destination string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("打开更新包失败: %w", err)
	}
	defer file.Close()

	magic := make([]byte, 8)
	if _, err := io.ReadFull(file, magic); err != nil || string(magic) != "!<arch>\n" {
		return fmt.Errorf("更新包格式无效: %s", filepath.Base(archivePath))
	}
	for {
		header := make([]byte, 60)
		if _, err := io.ReadFull(file, header); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return fmt.Errorf("读取更新包目录失败: %w", err)
		}
		if string(header[58:60]) != "`\n" {
			return fmt.Errorf("更新包格式无效: %s", filepath.Base(archivePath))
		}
		name := strings.TrimSuffix(strings.TrimSpace(string(header[0:16])), "/")
		size, err := strconv.ParseInt(strings.TrimSpace(string(header[48:58])), 10, 64)
		if err != nil || size < 0 {
			return fmt.Errorf("更新包目录项无效: %s", name)
		}
		if name == "data.tar.gz" {
			gzReader, err := gzip.NewReader(io.LimitReader(file, size))
			if err != nil {
				return fmt.Errorf("解压更新包失败: %w", err)
			}
			extractErr := extractTarStream(tar.NewReader(gzReader), destination)
			closeErr := gzReader.Close()
			if extractErr != nil {
				return extractErr
			}
			if closeErr != nil {
				return fmt.Errorf("解压更新包失败: %w", closeErr)
			}
			return nil
		}
		if strings.HasPrefix(name, "data.tar") {
			return fmt.Errorf("不支持的更新包压缩格式: %s", name)
		}
		if _, err := io.CopyN(io.Discard, file, size); err != nil {
			return fmt.Errorf("读取更新包目录失败: %w", err)
		}
		if size%2 == 1 {
			if _, err := file.Seek(1, io.SeekCurrent); err != nil {
				return fmt.Errorf("读取更新包目录失败: %w", err)
			}
		}
	}
	return fmt.Errorf("更新包缺少 data.tar.gz: %s", filepath.Base(archivePath))
}

func extractZip(archivePath, destination string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("打开更新包失败: %w", err)
	}
	defer reader.Close()
	for _, entry := range reader.File {
		target, err := safeJoin(destination, entry.Name)
		if err != nil {
			return err
		}
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("创建更新目录失败: %w", err)
			}
			continue
		}
		if !entry.Mode().IsRegular() {
			return fmt.Errorf("更新包包含不支持的文件类型: %s", entry.Name)
		}
		if err := extractZipFile(entry, target); err != nil {
			return err
		}
	}
	return nil
}

func extractZipFile(entry *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("创建更新目录失败: %w", err)
	}
	permissions := entry.Mode().Perm()
	if permissions == 0 {
		permissions = 0o644
	}
	source, err := entry.Open()
	if err != nil {
		return fmt.Errorf("读取更新包条目 %s 失败: %w", entry.Name, err)
	}
	defer source.Close()
	output, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, permissions)
	if err != nil {
		return fmt.Errorf("写入更新文件 %s 失败: %w", entry.Name, err)
	}
	_, copyErr := io.Copy(output, source)
	closeErr := output.Close()
	if copyErr != nil {
		return fmt.Errorf("写入更新文件 %s 失败: %w", entry.Name, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("写入更新文件 %s 失败: %w", entry.Name, closeErr)
	}
	return nil
}

func extractTarGz(archivePath, destination string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("打开更新包失败: %w", err)
	}
	defer file.Close()
	gzReader, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("解压更新包失败: %w", err)
	}
	defer gzReader.Close()
	return extractTarStream(tar.NewReader(gzReader), destination)
}

func extractTarStream(reader *tar.Reader, destination string) error {
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("解压更新包失败: %w", err)
		}
		target, err := safeJoin(destination, header.Name)
		if err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("创建更新目录失败: %w", err)
			}
		case tar.TypeReg:
			if err := extractTarFile(reader, header, target); err != nil {
				return err
			}
		default:
			return fmt.Errorf("更新包包含不支持的文件类型: %s", header.Name)
		}
	}
}

func extractTarFile(reader io.Reader, header *tar.Header, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("创建更新目录失败: %w", err)
	}
	permissions := header.FileInfo().Mode().Perm()
	if permissions == 0 {
		permissions = 0o644
	}
	output, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, permissions)
	if err != nil {
		return fmt.Errorf("写入更新文件 %s 失败: %w", header.Name, err)
	}
	_, copyErr := io.Copy(output, reader)
	closeErr := output.Close()
	if copyErr != nil {
		return fmt.Errorf("写入更新文件 %s 失败: %w", header.Name, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("写入更新文件 %s 失败: %w", header.Name, closeErr)
	}
	return nil
}

func safeJoin(destination, name string) (string, error) {
	cleaned := filepath.Clean(filepath.FromSlash(name))
	if cleaned == "." {
		return destination, nil
	}
	if filepath.IsAbs(cleaned) || filepath.VolumeName(cleaned) != "" {
		return "", fmt.Errorf("更新包包含非法路径: %s", name)
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("更新包包含非法路径: %s", name)
	}
	return filepath.Join(destination, cleaned), nil
}

func noop() {}
