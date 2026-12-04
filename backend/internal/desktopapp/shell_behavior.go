package desktopapp

func mainWindowShouldHide(visible bool, focused bool) bool {
	return visible && focused
}

// ballHoverRequested 解析前端 ball:hover 事件的载荷：JSON 解码后通常是
// map[string]any，也接受裸布尔值；未知形状按未悬停处理。
func ballHoverRequested(data any) bool {
	switch value := data.(type) {
	case bool:
		return value
	case map[string]any:
		hover, _ := value["hover"].(bool)
		return hover
	}
	return false
}
