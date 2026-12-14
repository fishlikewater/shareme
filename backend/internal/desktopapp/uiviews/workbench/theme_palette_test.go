package workbench

import (
	"os"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
)

// TestPaletteColorsFollowTheme 锁定全部工作台颜色的浅/深取值：
// 每个命名色必须是 LightDark 主题对（引擎随窗口主题重绘），
// 深色值与 v3 styles.css [data-theme="dark"] 变量对齐。
func TestPaletteColorsFollowTheme(t *testing.T) {
	cases := []struct {
		name  string
		got   s.Color
		light s.Color
		dark  s.Color
	}{
		{"bgColor", bgColor, s.RGB(245, 245, 245), s.RGB(20, 22, 24)},
		{"railBg", railBg, s.RGB(247, 247, 247), s.RGB(24, 26, 29)},
		{"fileCardBg", fileCardBg, s.RGB(255, 255, 255), s.RGB(31, 34, 38)},
		{"textColor", textColor, s.RGB(31, 35, 41), s.RGB(232, 234, 237)},
		{"secondaryColor", secondaryColor, s.RGB(78, 85, 97), s.RGB(182, 188, 198)},
		{"mutedColor", mutedColor, s.RGB(138, 143, 153), s.RGB(139, 146, 156)},
		{"tealColor", tealColor, s.RGB(15, 118, 110), s.RGB(52, 179, 166)},
		{"onAccent", onAccent, s.RGB(255, 255, 255), s.RGB(16, 36, 32)},
		{"navActiveBg", navActiveBg, s.RGB(233, 234, 234), s.RGB(42, 46, 52)},
		{"badgeBg", badgeBg, s.RGB(229, 72, 77), s.RGB(242, 125, 114)},
		{"statusOK", statusOK, s.RGB(18, 183, 106), s.RGB(45, 212, 167)},
		{"statusWarn", statusWarn, s.RGB(247, 144, 9), s.RGB(247, 185, 85)},
		{"statusError", statusError, s.RGB(180, 35, 24), s.RGB(242, 125, 114)},
		{"statusMuted", statusMuted, s.RGB(184, 188, 194), s.RGB(90, 98, 109)},
		{"errorColor", errorColor, s.RGB(180, 35, 24), s.RGB(242, 125, 114)},
		{"progressTrackBg", progressTrackBg, s.RGB(226, 232, 240), s.RGBA(255, 255, 255, 0.10)},
		{"progressBarBg", progressBarBg, s.RGB(15, 118, 110), s.RGB(52, 179, 166)},
		{"bubbleIncomingBg", bubbleIncomingBg, s.RGB(255, 255, 255), s.RGB(38, 42, 47)},
		{"bubbleOutgoingBg", bubbleOutgoingBg, s.RGB(217, 244, 236), s.RGB(23, 74, 68)},
		{"bubbleOutgoingText", bubbleOutgoingText, s.RGB(31, 35, 41), s.RGB(232, 234, 237)},
		{"bubbleOutgoingMeta", bubbleOutgoingMeta, s.RGB(138, 143, 153), s.RGB(139, 146, 156)},
		{"bubbleOutgoingBorder", bubbleOutgoingBorder, s.RGB(15, 118, 110), s.RGB(95, 208, 195)},
		{"borderColor", borderColor, s.RGB(229, 230, 232), s.RGB(44, 48, 54)},
		{"borderStrong", borderStrong, s.RGB(216, 218, 221), s.RGB(58, 63, 71)},
		{"hoverBg", hoverBg, s.RGB(240, 241, 242), s.RGB(35, 38, 43)},
		{"tealStrong", tealStrong, s.RGB(11, 95, 88), s.RGB(95, 208, 195)},
		{"tealSoftBg", tealSoftBg, s.RGB(227, 244, 240), s.RGBA(52, 179, 166, 0.16)},
		{"warnText", warnText, s.RGB(180, 83, 9), s.RGB(242, 180, 92)},
		{"warnSoftBg", warnSoftBg, s.RGB(254, 243, 199), s.RGBA(242, 180, 92, 0.16)},
		{"chipBg", chipBg, s.RGB(238, 240, 242), s.RGB(38, 42, 47)},
		{"avatarSoftBg", avatarSoftBg, s.RGB(223, 231, 229), s.RGB(47, 52, 58)},
		{"errorBorder", errorBorder, s.RGB(243, 198, 193), s.RGB(109, 55, 51)},
		{"errorStrong", errorStrong, s.RGB(143, 28, 19), s.RGB(255, 180, 171)},
		{"trackBg", trackBg, s.RGBA(31, 35, 41, 0.10), s.RGBA(255, 255, 255, 0.10)},
		{"focusRingColor", focusRingColor, s.RGBA(15, 118, 110, 0.12), s.RGBA(52, 179, 166, 0.28)},
		{"overlayBg", overlayBg, s.RGBA(15, 18, 22, 0.42), s.RGBA(0, 0, 0, 0.55)},
		{"overlayStrongBg", overlayStrongBg, s.RGBA(15, 18, 22, 0.78), s.RGBA(0, 0, 0, 0.78)},
		{"overlayChipBg", overlayChipBg, s.RGBA(255, 255, 255, 0.16), s.RGBA(255, 255, 255, 0.18)},
		{"overlayChipHoverBg", overlayChipHoverBg, s.RGBA(255, 255, 255, 0.28), s.RGBA(255, 255, 255, 0.30)},
		{"overlayText", overlayText, s.RGB(255, 255, 255), s.RGB(245, 247, 248)},
		{"toastBg", toastBg, s.RGBA(31, 35, 41, 0.92), s.RGBA(12, 14, 16, 0.95)},
		{"scrollbarColor", scrollbarColor, s.RGBA(31, 35, 41, 0.18), s.RGBA(255, 255, 255, 0.18)},
		{"shadowSoftColor", shadowSoftColor, s.RGBA(31, 35, 41, 0.04), s.RGBA(0, 0, 0, 0.40)},
		{"shadowColor", shadowColor, s.RGBA(31, 35, 41, 0.08), s.RGBA(0, 0, 0, 0.45)},
		{"shadowStrongColor", shadowStrongColor, s.RGBA(31, 35, 41, 0.18), s.RGBA(0, 0, 0, 0.60)},
	}
	for _, tc := range cases {
		if !tc.got.Themed() {
			t.Fatalf("%s is not a theme pair; dark appearance would not follow the desktop", tc.name)
		}
		light, dark, ok := tc.got.Pair()
		if !ok {
			t.Fatalf("%s Pair() not a LightDark pair", tc.name)
		}
		if light != tc.light || dark != tc.dark {
			t.Fatalf("%s pair = (%+v,%+v), want (%+v,%+v)", tc.name, light, dark, tc.light, tc.dark)
		}
		if tc.light == tc.dark {
			t.Fatalf("%s light and dark are identical, dark appearance would not change", tc.name)
		}
	}
}

// TestThemePreviewColorsAreFixed 外观卡预览色为固定色，不随窗口主题变化。
func TestThemePreviewColorsAreFixed(t *testing.T) {
	fixed := []struct {
		name string
		got  s.Color
		want s.Color
	}{
		{"themePreviewLightBg", themePreviewLightBg, s.Hex("#f5f5f5")},
		{"themePreviewLightBar", themePreviewLightBar, s.Hex("#d8dadd")},
		{"themePreviewDarkBg", themePreviewDarkBg, s.Hex("#141618")},
		{"themePreviewDarkBar", themePreviewDarkBar, s.Hex("#3a3f47")},
	}
	for _, tc := range fixed {
		if tc.got != tc.want {
			t.Fatalf("%s = %+v, want %+v", tc.name, tc.got, tc.want)
		}
	}
}

// TestBubbleSemanticsSplitFromAccent 出站气泡文字必须独立于 onAccent：
// onAccent 深色为强调色上的深墨字，落在深色气泡上不可读。
func TestBubbleSemanticsSplitFromAccent(t *testing.T) {
	if bubbleOutgoingText == onAccent {
		t.Fatalf("bubbleOutgoingText must differ from onAccent")
	}
	if bubbleIncomingBg == onAccent {
		t.Fatalf("bubbleIncomingBg must differ from onAccent")
	}
}

// TestWorkbenchSourcesUseThemedPalette 自动守卫 AC-337：工作台非测试源码
// 除透明占位外不得出现裸色值；theme_palette.go 内的每个色值必须位于
// s.LightDark(...) 实参中（即属于主题对定义）。
func TestWorkbenchSourcesUseThemedPalette(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") ||
			strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		src := string(data)
		if name == "theme_palette.go" {
			for _, line := range strings.Split(src, "\n") {
				bare := strings.Contains(line, "s.RGB(") || strings.Contains(line, "s.RGBA(")
				if bare && !strings.Contains(line, "s.LightDark(") {
					t.Fatalf("%s has a bare color literal outside s.LightDark: %q", name, line)
				}
			}
			continue
		}
		if n := strings.Count(src, "s.RGB(") + strings.Count(src, "s.RGBA(") - strings.Count(src, "s.RGBA(0, 0, 0, 0)") + strings.Count(src, "s.Hex("); n > 0 {
			t.Fatalf("%s has %d bare color literal(s); define them in theme_palette.go", name, n)
		}
	}
}
