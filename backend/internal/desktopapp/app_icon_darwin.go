//go:build wails3 && darwin

package desktopapp

import _ "embed"

// macOS 使用圆角方形图标源（scripts/generate-mac-icon.ps1 生成），
// Dock 会按 HIG 网格缩放展示。
//
//go:embed assets/app-icon-darwin.png
var appIconPNG []byte
