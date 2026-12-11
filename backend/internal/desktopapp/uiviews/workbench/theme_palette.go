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
	avatarBg       = s.LightDark(s.RGB(15, 118, 110), s.RGB(52, 179, 166))
)

// 状态与提示色。
var (
	badgeBg     = s.LightDark(s.RGB(229, 72, 77), s.RGB(242, 125, 114))
	statusOK    = s.LightDark(s.RGB(18, 183, 106), s.RGB(45, 212, 167))
	statusWarn  = s.LightDark(s.RGB(247, 144, 9), s.RGB(247, 185, 85))
	statusError = s.LightDark(s.RGB(180, 35, 24), s.RGB(242, 125, 114))
	statusMuted = s.LightDark(s.RGB(184, 188, 194), s.RGB(90, 98, 109))

	errorColor  = s.LightDark(s.RGB(180, 35, 24), s.RGB(242, 125, 114))
	errorSoftBg = s.LightDark(s.RGBA(180, 35, 24, 0.08), s.RGBA(242, 125, 114, 0.16))
	dangerBg    = s.LightDark(s.RGB(220, 80, 60), s.RGB(242, 125, 114))
)

// 进度与发送中状态。
var (
	progressTrackBg  = s.LightDark(s.RGB(226, 232, 240), s.RGBA(255, 255, 255, 0.10))
	progressBarBg    = s.LightDark(s.RGB(15, 118, 110), s.RGB(52, 179, 166))
	sendButtonBusyBg = s.LightDark(s.RGB(148, 163, 184), s.RGB(90, 98, 109))
)

// 消息气泡：出站气泡与强调色按钮分离，深色下气泡压暗、文字转浅，
// 避免 onAccent 的深色墨字落在深色气泡上。
var (
	bubbleIncomingBg     = s.LightDark(s.RGB(255, 255, 255), s.RGB(38, 42, 47))
	bubbleOutgoingBg     = s.LightDark(s.RGB(15, 118, 110), s.RGB(23, 74, 68))
	bubbleOutgoingText   = s.LightDark(s.RGB(255, 255, 255), s.RGB(217, 244, 236))
	bubbleOutgoingMeta   = s.LightDark(s.RGB(209, 245, 240), s.RGB(178, 226, 216))
	bubbleOutgoingBorder = s.LightDark(s.RGB(8, 70, 66), s.RGB(95, 208, 195))
)
