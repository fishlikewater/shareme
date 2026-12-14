package workbench

import (
	s "github.com/egoist/mygo/style"
)

// 工作台调色板：每个颜色都是 LightDark 主题对（浅色现行为主，深色对齐
// v3 styles.css [data-theme="dark"] 变量），由 mygo 引擎按窗口主题在
// 绘制时选择，系统外观变化自动重绘，无需应用层信号。
var (
	bgColor        = s.LightDark(s.RGB(245, 245, 245), s.RGB(20, 22, 24))
	railBg         = s.LightDark(s.RGB(247, 247, 247), s.RGB(24, 26, 29))
	fileCardBg     = s.LightDark(s.RGB(255, 255, 255), s.RGB(31, 34, 38))
	textColor      = s.LightDark(s.RGB(31, 35, 41), s.RGB(232, 234, 237))
	secondaryColor = s.LightDark(s.RGB(78, 85, 97), s.RGB(182, 188, 198))
	mutedColor     = s.LightDark(s.RGB(138, 143, 153), s.RGB(139, 146, 156))
	tealColor      = s.LightDark(s.RGB(15, 118, 110), s.RGB(52, 179, 166))
	onAccent       = s.LightDark(s.RGB(255, 255, 255), s.RGB(16, 36, 32))
	navActiveBg    = s.LightDark(s.RGB(233, 234, 234), s.RGB(42, 46, 52))
)

// 状态与提示色。
var (
	badgeBg     = s.LightDark(s.RGB(229, 72, 77), s.RGB(242, 125, 114))
	statusOK    = s.LightDark(s.RGB(18, 183, 106), s.RGB(45, 212, 167))
	statusWarn  = s.LightDark(s.RGB(247, 144, 9), s.RGB(247, 185, 85))
	statusError = s.LightDark(s.RGB(180, 35, 24), s.RGB(242, 125, 114))
	statusMuted = s.LightDark(s.RGB(184, 188, 194), s.RGB(90, 98, 109))

	errorColor = s.LightDark(s.RGB(180, 35, 24), s.RGB(242, 125, 114))
)

// 结构色：边框、悬停、选中软底与语义补充色（v3 styles.css 变量）。
// borderColor 对应 --ms-border（旧组件仍借用 progressTrackBg 的逐步迁移）。
var (
	borderColor    = s.LightDark(s.RGB(229, 230, 232), s.RGB(44, 48, 54))
	borderStrong   = s.LightDark(s.RGB(216, 218, 221), s.RGB(58, 63, 71))
	hoverBg        = s.LightDark(s.RGB(240, 241, 242), s.RGB(35, 38, 43))
	tealStrong     = s.LightDark(s.RGB(11, 95, 88), s.RGB(95, 208, 195))
	tealSoftBg     = s.LightDark(s.RGB(227, 244, 240), s.RGBA(52, 179, 166, 0.16))
	warnText       = s.LightDark(s.RGB(180, 83, 9), s.RGB(242, 180, 92))
	warnSoftBg     = s.LightDark(s.RGB(254, 243, 199), s.RGBA(242, 180, 92, 0.16))
	chipBg         = s.LightDark(s.RGB(238, 240, 242), s.RGB(38, 42, 47))
	avatarSoftBg   = s.LightDark(s.RGB(223, 231, 229), s.RGB(47, 52, 58))
	errorBorder    = s.LightDark(s.RGB(243, 198, 193), s.RGB(109, 55, 51))
	errorStrong    = s.LightDark(s.RGB(143, 28, 19), s.RGB(255, 180, 171))
	trackBg        = s.LightDark(s.RGBA(31, 35, 41, 0.10), s.RGBA(255, 255, 255, 0.10))
	focusRingColor = s.LightDark(s.RGBA(15, 118, 110, 0.12), s.RGBA(52, 179, 166, 0.28))
)

// 浮层与阴影：对话框遮罩、toast、滚动条与三档阴影颜色。
var (
	overlayBg       = s.LightDark(s.RGBA(15, 18, 22, 0.42), s.RGBA(0, 0, 0, 0.55))
	overlayStrongBg = s.LightDark(s.RGBA(15, 18, 22, 0.78), s.RGBA(0, 0, 0, 0.78))
	// v3 遮罩芯片在两主题同为 16%/28% 白，这里深色略提以满足主题对门禁。
	overlayChipBg      = s.LightDark(s.RGBA(255, 255, 255, 0.16), s.RGBA(255, 255, 255, 0.18))
	overlayChipHoverBg = s.LightDark(s.RGBA(255, 255, 255, 0.28), s.RGBA(255, 255, 255, 0.30))
	toastBg            = s.LightDark(s.RGBA(31, 35, 41, 0.92), s.RGBA(12, 14, 16, 0.95))
	// 遮罩/toast 浮层文字：两主题均在深底上，采用近白主题对。
	overlayText    = s.LightDark(s.RGB(255, 255, 255), s.RGB(245, 247, 248))
	scrollbarColor = s.LightDark(s.RGBA(31, 35, 41, 0.18), s.RGBA(255, 255, 255, 0.18))

	shadowSoftColor   = s.LightDark(s.RGBA(31, 35, 41, 0.04), s.RGBA(0, 0, 0, 0.40))
	shadowColor       = s.LightDark(s.RGBA(31, 35, 41, 0.08), s.RGBA(0, 0, 0, 0.45))
	shadowStrongColor = s.LightDark(s.RGBA(31, 35, 41, 0.18), s.RGBA(0, 0, 0, 0.60))
)

// 进度与发送中状态。
var (
	progressTrackBg = s.LightDark(s.RGB(226, 232, 240), s.RGBA(255, 255, 255, 0.10))
	progressBarBg   = s.LightDark(s.RGB(15, 118, 110), s.RGB(52, 179, 166))
)

// 外观卡主题预览：固定色（浅/深预览不随窗口主题反色，对齐 v3 预览块）。
var (
	themePreviewLightBg  = s.Hex("#f5f5f5")
	themePreviewLightBar = s.Hex("#d8dadd")
	themePreviewDarkBg   = s.Hex("#141618")
	themePreviewDarkBar  = s.Hex("#3a3f47")
)

// 消息气泡：对齐 v3 — 浅色出站为浅青底深字（--ms-bubble-outgoing
// #d9f4ec）、深色为深青底浅字；文字与强调按钮 onAccent 分离。
var (
	bubbleIncomingBg     = s.LightDark(s.RGB(255, 255, 255), s.RGB(38, 42, 47))
	bubbleOutgoingBg     = s.LightDark(s.RGB(217, 244, 236), s.RGB(23, 74, 68))
	bubbleOutgoingText   = s.LightDark(s.RGB(31, 35, 41), s.RGB(232, 234, 237))
	bubbleOutgoingMeta   = s.LightDark(s.RGB(138, 143, 153), s.RGB(139, 146, 156))
	bubbleOutgoingBorder = s.LightDark(s.RGB(15, 118, 110), s.RGB(95, 208, 195))
)
