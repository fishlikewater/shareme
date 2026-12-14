package workbench

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestDesignSpecConstantsMatchV3 锁定与 v3 styles.css 对齐的尺寸常量。
func TestDesignSpecConstantsMatchV3(t *testing.T) {
	cases := []struct {
		name string
		got  float32
		want float32
	}{
		{"radiusCard", radiusCard, 14},
		{"radiusRow", radiusRow, 10},
		{"radiusControl", radiusControl, 8},
		{"radiusBubble", radiusBubble, 12},
		{"buttonMinHeight", buttonMinHeight, 34},
		{"inputHeight", inputHeight, 36},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Fatalf("%s = %v, want %v", tc.name, tc.got, tc.want)
		}
	}
}

// TestControlToneColors 校验按钮/徽标的文字色语义映射。
func TestControlToneColors(t *testing.T) {
	if controlLabelColor(tonePrimary) != onAccent || controlLabelColor(toneDanger) != onAccent {
		t.Fatalf("primary/danger labels must use onAccent")
	}
	if controlLabelColor(toneSecondary) != textColor {
		t.Fatalf("secondary labels must use textColor")
	}
	if controlLabelColor(toneGhost) != secondaryColor {
		t.Fatalf("ghost labels must use secondaryColor")
	}
	if badgeLabelColor(badgeOK) != tealStrong || badgeLabelColor(badgeWarn) != warnText {
		t.Fatalf("badge ok/warn label colors mismatch")
	}
	if badgeLabelColor(badgeNeutral) != secondaryColor || badgeLabelColor(badgeGhost) != mutedColor {
		t.Fatalf("badge neutral/ghost label colors mismatch")
	}
}

// TestStyleHelpersRender 确认助手属性组合可在真实视图中渲染，
// 且不改变 a11y 语义（按钮标签可被 Tester 定位）。
func TestStyleHelpersRender(t *testing.T) {
	pressed := 0
	view := func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.ButtonBase().
				Label("主操作").
				OnClick(func() { pressed++ }).
				Style(controlButtonAttrs(tonePrimary)...).
				Children(func() {
					ui.Text("主操作").Style(buttonLabelAttrs(tonePrimary)...)
				})
			ui.ButtonBase().
				Label("次操作").
				Style(controlButtonAttrs(toneSecondary)...).
				Children(func() {
					ui.Text("次操作").Style(buttonLabelAttrs(toneSecondary)...)
				})
			ui.TextInput(ui.NewSignal("")).
				Placeholder("输入").
				Style(inputAttrs()...)
			ui.Column().
				Style(append(cardAttrs(), s.Padding(18))...).
				Children(func() {
					ui.Text("卡片").Style(append(badgeAttrs(badgeOK), s.TextColor(badgeLabelColor(badgeOK)))...)
				})
		})
	}
	tester := ui.NewTester(view, 420, 360)
	defer tester.Close()
	tester.Frame()
	if !tester.HasText("主操作") || !tester.HasText("卡片") {
		t.Fatalf("helpers failed to render, texts=%q", tester.Texts())
	}
	if err := tester.Click("主操作"); err != nil {
		t.Fatalf("primary button not clickable: %v", err)
	}
	if pressed != 1 {
		t.Fatalf("primary button click = %d, want 1", pressed)
	}
	if err := tester.Focus("输入"); err != nil {
		t.Fatalf("input not focusable: %v", err)
	}
}

// TestMenuStyleHelpersRender 锁定菜单项 12/8 内边：去掉 ItemStyle 后菜单项
// 回到主题默认内边（13px 文本 + 默认 6.7 ≈ 26.7 高），H<28 断言即失败。
func TestMenuStyleHelpersRender(t *testing.T) {
	view := func() {
		ui.ButtonBase().
			Label("菜单锚点").
			Style(s.Padding(8)).
			PopoverMenuButton(func(m *ui.Menu) {
				m.Style(menuPanelAttrs()...)
				m.ItemStyle(menuItemAttrs()...)
				m.Item("复制").OnClick(func() {})
			}).
			Children(func() {
				ui.Text("菜单锚点")
			})
	}
	tester := ui.NewTester(view, 420, 360)
	defer tester.Close()
	if err := tester.Click("菜单锚点"); err != nil {
		t.Fatalf("open menu: %v", err)
	}
	tester.Frame()
	item, ok := tester.Find("复制")
	if !ok {
		t.Fatalf("menu item missing, texts=%q", tester.Texts())
	}
	if item.H < 28 {
		t.Fatalf("menu item height = %v, want 13px text + 8/8 padding", item.H)
	}
}

// v3 滚动条：6px 圆角 thumb、--ms-scrollbar 主题色、无 track。
func TestWorkbenchScrollbarStyleMatchesV3(t *testing.T) {
	style := workbenchScrollbarStyle()
	if style.ThumbWidth != 6 || style.Radius != 999 {
		t.Fatalf("scrollbar = %+v, want 6px/999r", style)
	}
	if style.Thumb != scrollbarColor {
		t.Fatalf("scrollbar thumb color not themed scrollbarColor")
	}
	var zero s.Color
	if style.Track != zero {
		t.Fatalf("scrollbar track should be unset, got %+v", style.Track)
	}
}
