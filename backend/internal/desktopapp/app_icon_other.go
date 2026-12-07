//go:build wails3 && !darwin

package desktopapp

import _ "embed"

//go:embed assets/app-icon.png
var appIconPNG []byte
