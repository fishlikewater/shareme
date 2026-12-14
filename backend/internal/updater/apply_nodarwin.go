//go:build !darwin

package updater

import "fmt"

// extractDMG 仅在 macOS 可用；其他平台永远不会按资产名选中 dmg，
// 这里提供 stub 保证跨平台编译。
func extractDMG(string, string) error {
	return fmt.Errorf("当前平台不支持 dmg 更新包")
}
