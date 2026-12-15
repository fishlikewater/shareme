package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	testSleepEnv           = "SHAREME_APPLY_TEST_SLEEP_MS"
	testRelaunchMarkerEnv  = "SHAREME_APPLY_TEST_RELAUNCH_MARKER"
	testInstallerMarkerEnv = "SHAREME_TEST_INSTALLER_MARKER"
	testInstallerFailEnv   = "SHAREME_TEST_INSTALLER_FAIL"
)

func TestTryRunApplyIgnoresNormalArgs(t *testing.T) {
	cases := [][]string{
		{"shareme"},
		{"shareme", "--version"},
		{"shareme", "--apply-update-other"},
	}
	for _, args := range cases {
		handled, code := TryRunApply(args)
		if handled || code != 0 {
			t.Fatalf("TryRunApply(%v) = (%v, %d), want (false, 0)", args, handled, code)
		}
	}
}

func TestParseApplyArgs(t *testing.T) {
	parsed, err := parseApplyArgs([]string{
		"--wait-pid", "4321",
		"--target", `C:\Apps\shareme\shareme.exe`,
		"--artifact", "/tmp/update/staging/shareme.exe",
		"--bundle", "--relaunch",
		"--log", "/tmp/logs/update.log",
	})
	if err != nil {
		t.Fatalf("parseApplyArgs: %v", err)
	}
	want := ApplyArgs{
		WaitPID:  4321,
		Target:   `C:\Apps\shareme\shareme.exe`,
		Artifact: "/tmp/update/staging/shareme.exe",
		Bundle:   true,
		Relaunch: true,
		LogPath:  "/tmp/logs/update.log",
	}
	if parsed != want {
		t.Fatalf("parsed = %+v, want %+v", parsed, want)
	}

	parsed, err = parseApplyArgs([]string{
		"--wait-pid", "7",
		"--target", `C:\Program Files\shareme\shareme.exe`,
		"--installer", `C:\Temp\update\shareme-setup-0.0.5.exe`,
		"--relaunch",
	})
	if err != nil {
		t.Fatalf("parseApplyArgs(installer): %v", err)
	}
	want = ApplyArgs{
		WaitPID:   7,
		Target:    `C:\Program Files\shareme\shareme.exe`,
		Installer: `C:\Temp\update\shareme-setup-0.0.5.exe`,
		Relaunch:  true,
	}
	if parsed != want {
		t.Fatalf("parsed = %+v, want %+v", parsed, want)
	}
}

func TestParseApplyArgsRejectsInvalidInput(t *testing.T) {
	cases := map[string][]string{
		"缺少 wait-pid":             {"--target", "/x", "--artifact", "/y"},
		"wait-pid 非数字":            {"--wait-pid", "abc", "--target", "/x", "--artifact", "/y"},
		"缺少 target":               {"--wait-pid", "1", "--artifact", "/y"},
		"缺少 artifact 与 installer": {"--wait-pid", "1", "--target", "/x"},
		"installer 模式缺 target":    {"--wait-pid", "1", "--installer", "/y"},
		"未知参数":                    {"--wait-pid", "1", "--target", "/x", "--artifact", "/y", "--bogus"},
	}
	for name, args := range cases {
		if _, err := parseApplyArgs(args); err == nil {
			t.Fatalf("%s: parseApplyArgs(%v) 期望报错", name, args)
		}
	}
}

func TestApplyFlagArgsRoundTrip(t *testing.T) {
	original := ApplyArgs{
		WaitPID:  99,
		Target:   "/opt/shareme/shareme",
		Artifact: "/tmp/update/staging/shareme",
		Bundle:   true,
		Relaunch: true,
		LogPath:  "/home/user/.shareme/logs/update.log",
	}
	flags := applyFlagArgs(original)
	if len(flags) == 0 || flags[0] != "--apply-update" {
		t.Fatalf("applyFlagArgs = %v, 缺少 --apply-update", flags)
	}
	parsed, err := parseApplyArgs(flags[1:])
	if err != nil {
		t.Fatalf("parseApplyArgs(round trip): %v", err)
	}
	if parsed != original {
		t.Fatalf("round trip = %+v, want %+v", parsed, original)
	}

	installer := ApplyArgs{
		WaitPID:   7,
		Target:    "/opt/shareme/shareme.exe",
		Installer: "/tmp/update/shareme-setup-0.0.5.exe",
		Relaunch:  true,
		LogPath:   "/home/user/.shareme/logs/update.log",
	}
	flags = applyFlagArgs(installer)
	parsed, err = parseApplyArgs(flags[1:])
	if err != nil {
		t.Fatalf("parseApplyArgs(installer round trip): %v", err)
	}
	if parsed != installer {
		t.Fatalf("installer round trip = %+v, want %+v", parsed, installer)
	}
}

func TestBundlePathFromExecutable(t *testing.T) {
	exe := filepath.Join(string(filepath.Separator), "Applications", "shareme.app", "Contents", "MacOS", "shareme")
	bundle, ok := bundlePathFromExecutable(exe)
	if !ok {
		t.Fatalf("bundlePathFromExecutable(%q) 未识别 .app 路径", exe)
	}
	want := filepath.Join(string(filepath.Separator), "Applications", "shareme.app")
	if bundle != want {
		t.Fatalf("bundle = %q, want %q", bundle, want)
	}

	plain := filepath.Join(string(filepath.Separator), "usr", "bin", "shareme")
	if _, ok := bundlePathFromExecutable(plain); ok {
		t.Fatalf("bundlePathFromExecutable(%q) 不应识别为 .app", plain)
	}
}

func TestExtractZip(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "update.zip")
	writeZip(t, archive, map[string]string{
		"shareme.exe":        "new-binary",
		"shareme-helper.exe": "helper-binary",
	})
	staging := filepath.Join(dir, "staging")
	if err := extractArtifact(archive, staging); err != nil {
		t.Fatalf("extractArtifact: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(staging, "shareme.exe"))
	if err != nil || string(data) != "new-binary" {
		t.Fatalf("shareme.exe = %q, err = %v", data, err)
	}
}

func TestExtractZipRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "update.zip")
	writeZip(t, archive, map[string]string{"../escape.txt": "evil"})
	err := extractArtifact(archive, filepath.Join(dir, "staging"))
	if err == nil || !strings.Contains(err.Error(), "非法路径") {
		t.Fatalf("extractArtifact 应拒绝路径穿越, err = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "escape.txt")); statErr == nil {
		t.Fatal("路径穿越文件被写入目标目录之外")
	}
}

func TestExtractTarGz(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "update.tar.gz")
	writeTarGz(t, archive, []tarEntry{
		{name: "./shareme", content: "new-linux-binary", mode: 0o755},
		{name: "./shareme-helper", content: "helper", mode: 0o755},
	})
	staging := filepath.Join(dir, "staging")
	if err := extractArtifact(archive, staging); err != nil {
		t.Fatalf("extractArtifact: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(staging, "shareme"))
	if err != nil || string(data) != "new-linux-binary" {
		t.Fatalf("shareme = %q, err = %v", data, err)
	}
}

func TestExtractDeb(t *testing.T) {
	dir := t.TempDir()
	dataArchive := filepath.Join(dir, "data.tar.gz")
	writeTarGz(t, dataArchive, []tarEntry{
		{name: "./usr/bin/shareme", content: "deb-linux-binary", mode: 0o755},
		{name: "./usr/share/applications/shareme.desktop", content: "[Desktop Entry]", mode: 0o644},
	})
	data, err := os.ReadFile(dataArchive)
	if err != nil {
		t.Fatalf("读取 data.tar.gz: %v", err)
	}
	archive := filepath.Join(dir, "update.deb")
	writeDeb(t, archive, []debMember{
		{name: "debian-binary", content: []byte("2.0\n")},
		{name: "control.tar.gz", content: []byte("control")},
		{name: "data.tar.gz", content: data},
	})
	staging := filepath.Join(dir, "staging")
	if err := extractArtifact(archive, staging); err != nil {
		t.Fatalf("extractArtifact: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(staging, "usr", "bin", "shareme"))
	if err != nil || string(got) != "deb-linux-binary" {
		t.Fatalf("usr/bin/shareme = %q, err = %v", got, err)
	}
}

func TestExtractDebRejectsMissingDataMember(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "update.deb")
	writeDeb(t, archive, []debMember{
		{name: "debian-binary", content: []byte("2.0\n")},
	})
	err := extractArtifact(archive, filepath.Join(dir, "staging"))
	if err == nil || !strings.Contains(err.Error(), "缺少 data.tar.gz") {
		t.Fatalf("extractArtifact 应拒绝缺少 data.tar.gz 的 deb, err = %v", err)
	}
}

func TestExtractDebRejectsUnsupportedDataCompression(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "update.deb")
	writeDeb(t, archive, []debMember{
		{name: "debian-binary", content: []byte("2.0\n")},
		{name: "data.tar.xz", content: []byte("xz-data")},
	})
	err := extractArtifact(archive, filepath.Join(dir, "staging"))
	if err == nil || !strings.Contains(err.Error(), "不支持的更新包压缩格式") {
		t.Fatalf("extractArtifact 应拒绝 xz 数据压缩, err = %v", err)
	}
}

func TestExtractArtifactRejectsUnknownFormat(t *testing.T) {
	err := extractArtifact(filepath.Join(t.TempDir(), "update.rar"), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "不支持的更新包格式") {
		t.Fatalf("extractArtifact 应拒绝未知格式, err = %v", err)
	}
}

func TestEnsureWritableDirReportsMissingDir(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing", "dir")
	err := ensureWritableDir(missing)
	if err == nil || !strings.Contains(err.Error(), "安装目录不可写") {
		t.Fatalf("ensureWritableDir(%q) = %v, want 不可写错误", missing, err)
	}
}

func TestWaitProcessExitTimeout(t *testing.T) {
	child := startSleepChild(t, 5*time.Second)
	err := waitProcessExit(child.Process.Pid, 150*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "超时") {
		t.Fatalf("waitProcessExit 应超时, err = %v", err)
	}
}

func TestWaitProcessExitAfterProcessGone(t *testing.T) {
	child := startSleepChild(t, 100*time.Millisecond)
	if err := waitProcessExit(child.Process.Pid, 5*time.Second); err != nil {
		t.Fatalf("waitProcessExit: %v", err)
	}
}

func startSleepChild(t *testing.T, sleep time.Duration) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%d", testSleepEnv, sleep.Milliseconds()))
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动测试子进程失败: %v", err)
	}
	go func() { _ = cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	return cmd
}

type tarEntry struct {
	name    string
	content string
	mode    int64
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("创建 zip: %v", err)
	}
	writer := zip.NewWriter(file)
	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("写入 zip 条目 %s: %v", name, err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatalf("写入 zip 内容 %s: %v", name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("关闭 zip: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("关闭 zip 文件: %v", err)
	}
}

func writeTarGz(t *testing.T, path string, entries []tarEntry) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("创建 tar.gz: %v", err)
	}
	gzWriter := gzip.NewWriter(file)
	tarWriter := tar.NewWriter(gzWriter)
	for _, entry := range entries {
		header := &tar.Header{
			Name:     entry.name,
			Mode:     entry.mode,
			Size:     int64(len(entry.content)),
			Typeflag: tar.TypeReg,
		}
		if err := tarWriter.WriteHeader(header); err != nil {
			t.Fatalf("写入 tar 头 %s: %v", entry.name, err)
		}
		if _, err := tarWriter.Write([]byte(entry.content)); err != nil {
			t.Fatalf("写入 tar 内容 %s: %v", entry.name, err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatalf("关闭 tar: %v", err)
	}
	if err := gzWriter.Close(); err != nil {
		t.Fatalf("关闭 gzip: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("关闭 tar.gz 文件: %v", err)
	}
}

type debMember struct {
	name    string
	content []byte
}

func writeDeb(t *testing.T, path string, members []debMember) {
	t.Helper()
	var buf bytes.Buffer
	buf.WriteString("!<arch>\n")
	for _, member := range members {
		header := fmt.Sprintf("%-16s%-12s%-6s%-6s%-8s%-10d`\n", member.name, "0", "0", "0", "100644", len(member.content))
		if len(header) != 60 {
			t.Fatalf("ar 头长度 = %d, want 60", len(header))
		}
		buf.WriteString(header)
		buf.Write(member.content)
		if len(member.content)%2 == 1 {
			buf.WriteByte('\n')
		}
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("写入 deb: %v", err)
	}
}
