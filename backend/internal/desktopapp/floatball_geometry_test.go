package desktopapp

import "testing"

var primaryWorkArea = floatballWorkArea{X: 0, Y: 0, Width: 1920, Height: 1040}

const floatballSizeForTest = 72

func TestWorkAreaContaining(t *testing.T) {
	left := floatballWorkArea{X: 0, Y: 0, Width: 1920, Height: 1040}
	right := floatballWorkArea{X: 1920, Y: 0, Width: 2560, Height: 1400}
	areas := []floatballWorkArea{left, right}
	gapAreas := []floatballWorkArea{
		{X: 0, Y: 0, Width: 100, Height: 100},
		{X: 200, Y: 0, Width: 100, Height: 100},
	}

	tests := []struct {
		name     string
		x        int
		y        int
		areas    []floatballWorkArea
		wantArea floatballWorkArea
		wantOK   bool
	}{
		{name: "左侧屏幕中心命中", x: 960, y: 520, areas: areas, wantArea: left, wantOK: true},
		{name: "右侧屏幕中心命中", x: 3200, y: 700, areas: areas, wantArea: right, wantOK: true},
		{name: "屏幕间隙不命中", x: 150, y: 50, areas: gapAreas, wantOK: false},
		{name: "右边界半开区间不命中", x: 1920 + 2560, y: 100, areas: areas, wantOK: false},
		{name: "下边界半开区间不命中", x: 100, y: 1040, areas: areas, wantOK: false},
		{name: "共享边界归后一个屏幕", x: 1920, y: 100, areas: areas, wantArea: right, wantOK: true},
		{name: "空列表不命中", x: 0, y: 0, areas: nil, wantOK: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			area, ok := workAreaContaining(test.x, test.y, test.areas)
			if ok != test.wantOK || (ok && area != test.wantArea) {
				t.Fatalf("workAreaContaining(%d, %d) = (%+v, %v), want (%+v, %v)",
					test.x, test.y, area, ok, test.wantArea, test.wantOK)
			}
		})
	}
}

func TestDockEdgeAt(t *testing.T) {
	tests := []struct {
		name     string
		x        int
		y        int
		wantEdge floatballEdge
		wantDock bool
	}{
		{name: "左边缘阈值内吸附", x: 10, y: 500, wantEdge: floatballEdgeLeft, wantDock: true},
		{name: "左边缘阈值边界吸附", x: 24, y: 500, wantEdge: floatballEdgeLeft, wantDock: true},
		{name: "左边缘阈值外不吸附", x: 32, y: 500, wantEdge: floatballEdgeNone, wantDock: false},
		{name: "右边缘阈值内吸附", x: 1844, y: 500, wantEdge: floatballEdgeRight, wantDock: true},
		{name: "顶部边缘阈值内吸附", x: 1000, y: 10, wantEdge: floatballEdgeTop, wantDock: true},
		{name: "顶部边缘阈值边界吸附", x: 1000, y: 24, wantEdge: floatballEdgeTop, wantDock: true},
		{name: "顶部边缘阈值外不吸附", x: 1000, y: 32, wantEdge: floatballEdgeNone, wantDock: false},
		{name: "角落平手优先左右", x: 10, y: 10, wantEdge: floatballEdgeLeft, wantDock: true},
		{name: "角落取更近的顶部", x: 20, y: 5, wantEdge: floatballEdgeTop, wantDock: true},
		{name: "中间位置不吸附", x: 1000, y: 500, wantEdge: floatballEdgeNone, wantDock: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			edge, docked := dockEdgeAt(test.x, test.y, floatballSizeForTest, floatballSizeForTest, primaryWorkArea, 24)
			if edge != test.wantEdge || docked != test.wantDock {
				t.Fatalf("dockEdgeAt() = (%q, %v), want (%q, %v)", edge, docked, test.wantEdge, test.wantDock)
			}
		})
	}
}

func TestFloatballEdgeSize(t *testing.T) {
	tests := []struct {
		name  string
		edge  floatballEdge
		wantW int
		wantH int
	}{
		{name: "圆球", edge: floatballEdgeNone, wantW: 72, wantH: 72},
		{name: "左竖条", edge: floatballEdgeLeft, wantW: 12, wantH: 72},
		{name: "右竖条", edge: floatballEdgeRight, wantW: 12, wantH: 72},
		{name: "上横条", edge: floatballEdgeTop, wantW: 72, wantH: 12},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w, h := floatballEdgeSize(test.edge, floatballSizeForTest)
			if w != test.wantW || h != test.wantH {
				t.Fatalf("floatballEdgeSize(%q) = (%d, %d), want (%d, %d)", test.edge, w, h, test.wantW, test.wantH)
			}
		})
	}
}

func TestFloatballBarSize(t *testing.T) {
	tests := []struct {
		name      string
		edge      floatballEdge
		thickness int
		wantW     int
		wantH     int
	}{
		{name: "左竖条悬停厚度", edge: floatballEdgeLeft, thickness: floatballBarHoverThickness, wantW: 18, wantH: 72},
		{name: "右竖条悬停厚度", edge: floatballEdgeRight, thickness: floatballBarHoverThickness, wantW: 18, wantH: 72},
		{name: "上横条悬停厚度", edge: floatballEdgeTop, thickness: floatballBarHoverThickness, wantW: 72, wantH: 18},
		{name: "圆球忽略厚度", edge: floatballEdgeNone, thickness: floatballBarHoverThickness, wantW: 72, wantH: 72},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w, h := floatballBarSize(test.edge, floatballSizeForTest, test.thickness)
			if w != test.wantW || h != test.wantH {
				t.Fatalf("floatballBarSize(%q, %d) = (%d, %d), want (%d, %d)", test.edge, test.thickness, w, h, test.wantW, test.wantH)
			}
		})
	}
}

func TestDockedPosition(t *testing.T) {
	margin := 8
	tests := []struct {
		name  string
		edge  floatballEdge
		x     int
		y     int
		wantX int
		wantY int
	}{
		{name: "左竖条贴左边", edge: floatballEdgeLeft, x: 5, y: 500, wantX: 8, wantY: 500},
		{name: "左竖条纵向钳制", edge: floatballEdgeLeft, x: 5, y: 2000, wantX: 8, wantY: 968},
		{name: "右竖条贴右边", edge: floatballEdgeRight, x: 1900, y: 500, wantX: 1900, wantY: 500},
		{name: "右竖条纵向钳制", edge: floatballEdgeRight, x: 1900, y: -30, wantX: 1900, wantY: 0},
		{name: "上横条贴顶边", edge: floatballEdgeTop, x: 1000, y: 5, wantX: 1000, wantY: 8},
		{name: "上横条横向钳制", edge: floatballEdgeTop, x: 1910, y: 5, wantX: 1848, wantY: 8},
		{name: "未吸附保持原位", edge: floatballEdgeNone, x: 1000, y: 500, wantX: 1000, wantY: 500},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			barW, barH := floatballEdgeSize(test.edge, floatballSizeForTest)
			x, y := dockedPosition(test.x, test.y, barW, barH, primaryWorkArea, test.edge, margin)
			if x != test.wantX || y != test.wantY {
				t.Fatalf("dockedPosition() = (%d, %d), want (%d, %d)", x, y, test.wantX, test.wantY)
			}
		})
	}
}

func TestDockedPositionKeepsSmallAreaNonNegative(t *testing.T) {
	area := floatballWorkArea{X: 0, Y: 0, Width: 40, Height: 40}
	for _, edge := range []floatballEdge{floatballEdgeLeft, floatballEdgeRight, floatballEdgeTop} {
		barW, barH := floatballEdgeSize(edge, floatballSizeForTest)
		x, y := dockedPosition(10, 10, barW, barH, area, edge, 8)
		if x < 0 || y < 0 {
			t.Fatalf("expected non-negative position for %q in small area, got (%d, %d)", edge, x, y)
		}
	}
}

func TestRestoreFloatballPosition(t *testing.T) {
	secondary := floatballWorkArea{X: 1920, Y: 0, Width: 1280, Height: 1024}
	areas := []floatballWorkArea{primaryWorkArea, secondary}

	tests := []struct {
		name  string
		state floatballState
		wantX int
		wantY int
	}{
		{name: "主屏位置保持", state: floatballState{X: 100, Y: 200}, wantX: 100, wantY: 200},
		{name: "副屏位置保持", state: floatballState{X: 2000, Y: 300}, wantX: 2000, wantY: 300},
		{name: "越界回退主屏并钳制", state: floatballState{X: 5000, Y: 5000}, wantX: 1848, wantY: 968},
		{name: "负坐标回退主屏", state: floatballState{X: -50, Y: -50}, wantX: 0, wantY: 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			x, y := restoreFloatballPosition(test.state, floatballSizeForTest, floatballSizeForTest, areas)
			if x != test.wantX || y != test.wantY {
				t.Fatalf("restoreFloatballPosition() = (%d, %d), want (%d, %d)", x, y, test.wantX, test.wantY)
			}
		})
	}
}

func TestRestoreFloatballPositionWithBarSize(t *testing.T) {
	areas := []floatballWorkArea{primaryWorkArea}

	leftW, leftH := floatballEdgeSize(floatballEdgeLeft, floatballSizeForTest)
	if x, y := restoreFloatballPosition(floatballState{X: 5000, Y: 5000}, leftW, leftH, areas); x != 1908 || y != 968 {
		t.Fatalf("left bar restore = (%d, %d), want (1908, 968)", x, y)
	}

	topW, topH := floatballEdgeSize(floatballEdgeTop, floatballSizeForTest)
	if x, y := restoreFloatballPosition(floatballState{X: 5000, Y: 5000}, topW, topH, areas); x != 1848 || y != 1028 {
		t.Fatalf("top bar restore = (%d, %d), want (1848, 1028)", x, y)
	}
}

func TestExpandFloatballPosition(t *testing.T) {
	tests := []struct {
		name  string
		x     int
		y     int
		w     int
		h     int
		wantX int
		wantY int
	}{
		{name: "左竖条展开夹入左边", x: 8, y: 500, w: 8, h: 72, wantX: 0, wantY: 500},
		{name: "右竖条展开夹入右边", x: 1904, y: 500, w: 8, h: 72, wantX: 1848, wantY: 500},
		{name: "上横条展开夹入顶边", x: 1000, y: 8, w: 72, h: 8, wantX: 1000, wantY: 0},
		{name: "条中心不动", x: 600, y: 400, w: 8, h: 72, wantX: 568, wantY: 400},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			x, y := expandFloatballPosition(test.x, test.y, test.w, test.h, floatballSizeForTest, primaryWorkArea)
			if x != test.wantX || y != test.wantY {
				t.Fatalf("expandFloatballPosition() = (%d, %d), want (%d, %d)", x, y, test.wantX, test.wantY)
			}
		})
	}
}

func TestRestoreFloatballPositionWithoutScreens(t *testing.T) {
	state := floatballState{X: 120, Y: 240}
	x, y := restoreFloatballPosition(state, floatballSizeForTest, floatballSizeForTest, nil)
	if x != 120 || y != 240 {
		t.Fatalf("expected original position without screens, got (%d, %d)", x, y)
	}
}
