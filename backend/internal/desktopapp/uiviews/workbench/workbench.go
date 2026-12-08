package workbench

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"shareme/backend/internal/api"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

// View 是 mygo 壳的调试工作台：只读 store，展示事件序号、快照计数与最近事件。
func View() {
	st := store.Default()
	ui.Column().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(10)).
		Children(func() {
			ui.Text("shareme · mygo 壳调试面板").Style(s.FontSize(20), s.FontWeight(s.Bold))
			ui.Text(func() string {
				st.Version().Get()
				return fmt.Sprintf("事件 seq = %d", st.CurrentSeq())
			})
			ui.Text(func() string {
				st.Version().Get()
				sn := st.Snapshot()
				return fmt.Sprintf("节点 %d · 配对 %d · 会话 %d · 消息 %d · 传输 %d · 健康项 %d",
					len(sn.Peers), len(sn.Pairings), len(sn.Conversations), len(sn.Messages), len(sn.Transfers), len(sn.Health))
			})
			ui.Text(func() string {
				st.Version().Get()
				return "更新：" + st.UpdateStatus()
			})
			ui.Text("最近事件（新在上）：").Style(s.FontWeight(s.Semibold))
			ui.List(
				func() []api.Event {
					st.Version().Get()
					return st.RecentEvents()
				},
				func(ev api.Event) int64 { return ev.EventSeq },
				func(ev api.Event, _ ui.ListRow) {
					ui.Textf("#%d %s", ev.EventSeq, ev.Kind)
				},
			).Style(s.Grow(1))
		})
}
