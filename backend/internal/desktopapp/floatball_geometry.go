package desktopapp

type floatballWorkArea struct {
	X      int
	Y      int
	Width  int
	Height int
}

type floatballEdge string

const (
	floatballEdgeNone  floatballEdge = ""
	floatballEdgeLeft  floatballEdge = "left"
	floatballEdgeRight floatballEdge = "right"
	floatballEdgeTop   floatballEdge = "top"

	// 吸附条默认 12px：8px 的灰色细条与壁纸几乎融为一体，用户容易「丢失」
	// 浮球；悬停加粗到 18px 提供可抓取反馈。
	floatballBarThickness      = 12
	floatballBarHoverThickness = 18
)

func normalizeFloatballEdge(value string) floatballEdge {
	switch floatballEdge(value) {
	case floatballEdgeLeft, floatballEdgeRight, floatballEdgeTop:
		return floatballEdge(value)
	}
	return floatballEdgeNone
}

// dockEdgeAt 返回窗口最近的可吸附边缘；距离超过阈值时不吸附。
// 角落同时命中时取距离更近的边，平手优先左右（竖条）。
func dockEdgeAt(x, y, width, height int, area floatballWorkArea, threshold int) (floatballEdge, bool) {
	distanceLeft := x - area.X
	distanceRight := area.X + area.Width - (x + width)
	distanceTop := y - area.Y

	edge := floatballEdgeNone
	best := threshold + 1
	if distanceLeft <= threshold && distanceLeft < best {
		edge, best = floatballEdgeLeft, distanceLeft
	}
	if distanceRight <= threshold && distanceRight < best {
		edge, best = floatballEdgeRight, distanceRight
	}
	if distanceTop <= threshold && distanceTop < best {
		edge, best = floatballEdgeTop, distanceTop
	}
	return edge, edge != floatballEdgeNone
}

func floatballEdgeSize(edge floatballEdge, ballSize int) (int, int) {
	return floatballBarSize(edge, ballSize, floatballBarThickness)
}

func floatballBarSize(edge floatballEdge, ballSize int, thickness int) (int, int) {
	switch edge {
	case floatballEdgeLeft, floatballEdgeRight:
		return thickness, ballSize
	case floatballEdgeTop:
		return ballSize, thickness
	}
	return ballSize, ballSize
}

func dockedPosition(x, y, barWidth, barHeight int, area floatballWorkArea, edge floatballEdge, margin int) (int, int) {
	switch edge {
	case floatballEdgeLeft:
		x = area.X + margin
		y = clampAxis(y, area.Y, area.Y+area.Height-barHeight)
	case floatballEdgeRight:
		x = area.X + area.Width - barWidth - margin
		y = clampAxis(y, area.Y, area.Y+area.Height-barHeight)
	case floatballEdgeTop:
		y = area.Y + margin
		x = clampAxis(x, area.X, area.X+area.Width-barWidth)
	}
	return x, y
}

func clampAxis(value, min, max int) int {
	if max < min {
		max = min
	}
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

// expandFloatballPosition 计算吸附条恢复圆球后的左上角坐标：保持条中心不动，
// 再夹入工作区，避免贴右/下边缘展开时露出屏幕外。
func expandFloatballPosition(x, y, barWidth, barHeight, ballSize int, area floatballWorkArea) (int, int) {
	return clampPositionToArea(
		x+(barWidth-ballSize)/2,
		y+(barHeight-ballSize)/2,
		ballSize,
		ballSize,
		area,
	)
}

func clampPositionToArea(x, y, width, height int, area floatballWorkArea) (int, int) {
	maxX := area.X + area.Width - width
	if maxX < area.X {
		maxX = area.X
	}
	maxY := area.Y + area.Height - height
	if maxY < area.Y {
		maxY = area.Y
	}
	if x < area.X {
		x = area.X
	}
	if x > maxX {
		x = maxX
	}
	if y < area.Y {
		y = area.Y
	}
	if y > maxY {
		y = maxY
	}
	return x, y
}

func restoreFloatballPosition(state floatballState, width, height int, areas []floatballWorkArea) (int, int) {
	if len(areas) == 0 {
		return state.X, state.Y
	}
	for _, area := range areas {
		if pointInWorkArea(state.X, state.Y, area) {
			return clampPositionToArea(state.X, state.Y, width, height, area)
		}
	}
	return clampPositionToArea(state.X, state.Y, width, height, areas[0])
}

func pointInWorkArea(x, y int, area floatballWorkArea) bool {
	return x >= area.X && x < area.X+area.Width && y >= area.Y && y < area.Y+area.Height
}

func workAreaContaining(x, y int, areas []floatballWorkArea) (floatballWorkArea, bool) {
	for _, area := range areas {
		if pointInWorkArea(x, y, area) {
			return area, true
		}
	}
	return floatballWorkArea{}, false
}
