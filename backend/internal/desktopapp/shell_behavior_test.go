package desktopapp

import "testing"

func TestMainWindowShouldHide(t *testing.T) {
	tests := []struct {
		name    string
		visible bool
		focused bool
		want    bool
	}{
		{name: "可见且聚焦时隐藏", visible: true, focused: true, want: true},
		{name: "可见但失焦时只聚焦不隐藏", visible: true, focused: false, want: false},
		{name: "隐藏时显示", visible: false, focused: false, want: false},
		{name: "隐藏但聚焦异常时不隐藏", visible: false, focused: true, want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := mainWindowShouldHide(test.visible, test.focused); got != test.want {
				t.Fatalf("mainWindowShouldHide(%v, %v) = %v, want %v", test.visible, test.focused, got, test.want)
			}
		})
	}
}

func TestBallHoverRequested(t *testing.T) {
	tests := []struct {
		name string
		data any
		want bool
	}{
		{name: "map 悬停", data: map[string]any{"hover": true}, want: true},
		{name: "map 移出", data: map[string]any{"hover": false}, want: false},
		{name: "裸布尔", data: true, want: true},
		{name: "未知形状按未悬停", data: "hover", want: false},
		{name: "nil 载荷", data: nil, want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ballHoverRequested(test.data); got != test.want {
				t.Fatalf("ballHoverRequested(%v) = %v, want %v", test.data, got, test.want)
			}
		})
	}
}
