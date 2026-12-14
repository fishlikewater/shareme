package workbench

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// v3 设计规格：圆角、尺寸与语义（frontend/src/styles.css）。
const (
	radiusCard    float32 = 14
	radiusRow     float32 = 10
	radiusControl float32 = 8
	radiusBubble  float32 = 12

	buttonMinHeight float32 = 34
	inputHeight     float32 = 36
)

// 阴影三档与焦点环，对应 v3 --ms-shadow / -strong / -soft 与 focus-ring。
func shadowSoftAttr() s.Attr {
	return s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: shadowSoftColor})
}

func shadowRaisedAttr() s.Attr {
	return s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: shadowColor})
}

func shadowStrongAttr() s.Attr {
	return s.Shadow(s.BoxShadow{Y: 16, Blur: 40, Color: shadowStrongColor})
}

func focusRingAttr() s.Attr {
	return s.FocusVisible(
		s.BorderColor(tealColor),
		s.Shadow(s.BoxShadow{Spread: 3, Color: focusRingColor}),
	)
}

// controlTone 是 v3 按钮语义变体。
type controlTone int

const (
	tonePrimary controlTone = iota
	toneSecondary
	toneGhost
	toneDanger
)

// controlButtonAttrs 对应 v3 .ms-button：34 高、8 圆角、禁用 55% 透明。
func controlButtonAttrs(tone controlTone) []s.Attr {
	attrs := []s.Attr{
		s.MinHeight(buttonMinHeight), s.PaddingX(14), s.Radius(radiusControl),
		s.Disabled(s.Opacity(0.55)),
	}
	switch tone {
	case tonePrimary:
		return append(attrs, s.Background(tealColor), s.Hover(s.Background(tealStrong)))
	case toneSecondary:
		return append(attrs,
			s.Background(fileCardBg), s.BorderWidth(1), s.BorderColor(borderStrong),
			s.Hover(s.Background(hoverBg)))
	case toneDanger:
		return append(attrs, s.Background(errorColor), s.Hover(s.Background(errorStrong)))
	}
	return append(attrs, s.Background(s.RGBA(0, 0, 0, 0)), s.Hover(s.Background(hoverBg)))
}

// controlLabelColor 按钮文字色：主/危险 onAccent、次级正文色、幽灵次要灰。
func controlLabelColor(tone controlTone) s.Color {
	switch tone {
	case tonePrimary, toneDanger:
		return onAccent
	case toneSecondary:
		return textColor
	}
	return secondaryColor
}

// cardAttrs 对应 v3 卡片：14 圆角、1px 边框、soft 阴影。
func cardAttrs() []s.Attr {
	return []s.Attr{
		s.Radius(radiusCard), s.BorderWidth(1), s.BorderColor(borderColor),
		s.Background(fileCardBg), shadowSoftAttr(),
	}
}

// dialogPanelAttrs 对应 v3 .ms-dialog：420 宽、22 内边、14 圆角、strong 阴影、
// 无边框（v3 仅阴影），直接套在 ui.Dialog 的 panel 上避免引擎默认外层 chrome。
func dialogPanelAttrs() []s.Attr {
	return []s.Attr{
		s.Gap(12), s.Width(420), s.Padding(22), s.Radius(radiusCard),
		s.BorderWidth(0),
		s.Background(fileCardBg), shadowStrongAttr(),
	}
}

// workbenchScrollbarStyle 对齐 v3 滚动条：6px 圆角 thumb、--ms-scrollbar 主题色。
func workbenchScrollbarStyle() ui.ScrollbarStyle {
	return ui.ScrollbarStyle{ThumbWidth: 6, Radius: 999, Thumb: scrollbarColor}
}

// 对话框与表单的文本层级（v3 .ms-dialog__title/__body/__hint）。
func dialogTitleAttrs() []s.Attr {
	return []s.Attr{s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(textColor)}
}

func dialogBodyAttrs() []s.Attr {
	return []s.Attr{s.FontSize(13), s.TextColor(secondaryColor)}
}

func dialogHintAttrs() []s.Attr {
	return []s.Attr{s.FontSize(12), s.TextColor(mutedColor)}
}

func dialogErrorAttrs() []s.Attr {
	return []s.Attr{s.FontSize(12), s.TextColor(errorColor)}
}

// dialogActionsAttrs 对话框底部动作行：右对齐、8 间距。
func dialogActionsAttrs() []s.Attr {
	return []s.Attr{s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.MarginTop(4)}
}

// buttonLabelAttrs 按钮文字：13 号 500 重，颜色随语义变体。
func buttonLabelAttrs(tone controlTone) []s.Attr {
	return []s.Attr{s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(controlLabelColor(tone))}
}

// inputAttrs 对应 v3 输入框：36 高、8 圆角、strong 边框；
// 悬停转 teal 边、键盘焦点显示 3px ring。
func inputAttrs() []s.Attr {
	return []s.Attr{
		s.Height(inputHeight), s.Radius(radiusControl),
		s.BorderWidth(1), s.BorderColor(borderStrong),
		s.Background(fileCardBg),
		s.Hover(s.BorderColor(tealColor)),
		focusRingAttr(),
	}
}

// badgeTone 是 v3 .ms-badge 语义变体。
type badgeTone int

const (
	badgeNeutral badgeTone = iota
	badgeOK
	badgeWarn
	badgeGhost
)

// badgeAttrs 对应 v3 .ms-badge：999 圆角、11 号、2/8 内边。
func badgeAttrs(tone badgeTone) []s.Attr {
	attrs := []s.Attr{
		s.PaddingX(8), s.PaddingY(2), s.Radius(999),
		s.FontSize(11),
	}
	switch tone {
	case badgeOK:
		return append(attrs, s.Background(tealSoftBg))
	case badgeWarn:
		return append(attrs, s.Background(warnSoftBg))
	case badgeGhost:
		return append(attrs, s.Background(s.RGBA(0, 0, 0, 0)), s.BorderWidth(1), s.BorderColor(borderStrong))
	}
	return append(attrs, s.Background(chipBg))
}

// badgeLabelColor 徽标文字色与 badgeAttrs 的语义配套。
func badgeLabelColor(tone badgeTone) s.Color {
	switch tone {
	case badgeOK:
		return tealStrong
	case badgeWarn:
		return warnText
	case badgeGhost:
		return mutedColor
	}
	return secondaryColor
}

// rowHoverAttr 行/按钮类容器的悬停底色（v3 --ms-hover）。
func rowHoverAttr() s.Attr {
	return s.Hover(s.Background(hoverBg))
}

// emptyCardAttrs 对齐 v3 .ms-empty-card：虚线 1px border-strong、12 圆角、
// 20/12 内边、12px 灰字居中，撑满所在列。
func emptyCardAttrs() []s.Attr {
	return []s.Attr{
		s.Width(s.Fill),
		s.PaddingX(12), s.PaddingY(20),
		s.Radius(12),
		s.BorderWidth(1), s.BorderColor(borderStrong), s.BorderStyle(s.Dashed),
		s.Align(s.Center),
	}
}

// emptyCard 绘制 v3 虚线空态卡（文案可由信号驱动）。
func emptyCard(text func() string) {
	ui.Box().
		Style(emptyCardAttrs()...).
		Children(func() {
			ui.Text(text).Style(s.FontSize(12), s.TextColor(mutedColor), s.TextAlign(s.Center))
		})
}

// toastAttrs 对齐 v3 .ms-toast：底部居中、16/10 内边、10 圆角、strong 阴影、
// 12px 反色文字（消息底色 toastBg）。
func toastAttrs() []s.Attr {
	return []s.Attr{
		s.Attach(s.AnchorBottom, s.AnchorBottom),
		s.Bottom(28),
		s.MaxWidth(520),
		s.PaddingX(16), s.PaddingY(10),
		s.Radius(10),
		s.Background(toastBg),
		shadowStrongAttr(),
		s.Align(s.Center),
	}
}

// menuPanelAttrs 对齐 v3 浮层菜单面板：surface 底、12 圆角、1px 边框、
// raised 阴影，最小宽度保证短菜单不塌缩。
func menuPanelAttrs() []s.Attr {
	return []s.Attr{
		s.MinWidth(160), s.Radius(radiusBubble),
		s.BorderWidth(1), s.BorderColor(borderColor),
		s.Background(fileCardBg),
		shadowRaisedAttr(),
	}
}

// menuItemAttrs 对齐 v3 菜单项行：8/12 内边、6 圆角（悬停高亮由引擎主题提供）。
func menuItemAttrs() []s.Attr {
	return []s.Attr{s.PaddingX(12), s.PaddingY(8), s.Radius(6)}
}
