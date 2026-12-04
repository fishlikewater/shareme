package desktopapp

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
)

var serviceNamePattern = regexp.MustCompile(`SERVICE_NAME\s*=\s*"([^"]+)"`)

// Wails v3 以 "<Go 包导入路径>.<类型名>.<方法名>" 注册绑定方法；移动
// DesktopApp 所在包时，前端调用名必须同步，否则工作台所有命令都会
// 报 unknown bound method name。
func TestWails3ServiceNameMatchesBindingFQN(t *testing.T) {
	serviceType := reflect.TypeOf(DesktopApp{})
	want := serviceType.PkgPath() + "." + serviceType.Name()

	source, err := os.ReadFile(filepath.Join("..", "..", "..", "frontend", "src", "lib", "wails3-api.ts"))
	if err != nil {
		t.Fatalf("read frontend service name source: %v", err)
	}
	match := serviceNamePattern.FindStringSubmatch(string(source))
	if match == nil {
		t.Fatalf("SERVICE_NAME not found in frontend/src/lib/wails3-api.ts")
	}
	if got := match[1]; got != want {
		t.Fatalf("frontend SERVICE_NAME %q does not match Wails v3 binding FQN %q; update frontend/src/lib/wails3-api.ts when the DesktopApp package path changes", got, want)
	}
}
