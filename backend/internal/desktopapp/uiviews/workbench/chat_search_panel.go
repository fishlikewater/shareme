package workbench

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

var (
	searchOpen   = ui.NewSignal(false)
	searchQuery  = ui.NewSignal("")
	searchStatus = ui.NewSignal("idle")
	searchError  = ui.NewSignal("")
	// searchHitsRev 是命中的版本号：Signal 要求可比较值，命中切片
	// 存于包级变量并以版本原子替换驱动列表刷新。
	searchHitsRev  = ui.NewSignal(0)
	searchHitsData []appruntime.MessageSearchHitSnapshot
)

// currentSearchHits 读取当前命中（依赖版本号，可在响应式上下文中使用）。
func currentSearchHits() []appruntime.MessageSearchHitSnapshot {
	searchHitsRev.Get()
	return searchHitsData
}

func setSearchHits(hits []appruntime.MessageSearchHitSnapshot) {
	searchHitsData = hits
	searchHitsRev.Set(searchHitsRev.Get() + 1)
}

func SearchOpenSignal() *ui.Signal[bool] { return searchOpen }

func SearchQuerySignal() *ui.Signal[string] { return searchQuery }

func SearchStatusSignal() *ui.Signal[string] { return searchStatus }

func SearchErrorSignal() *ui.Signal[string] { return searchError }

// SetSearchOpen 开关搜索面板；关闭时复位输入与结果。
func SetSearchOpen(open bool) {
	searchOpen.Set(open)
	if !open {
		resetChatSearch()
	}
}

func resetChatSearch() {
	searchQuery.Set("")
	searchStatus.Set("idle")
	searchError.Set("")
	setSearchHits(nil)
}

// ResetChatSessionOnSwitch 在会话切换时复位全部聊天辅助状态：关闭并
// 清空搜索（避免上一会话命中残留），退出批量管理，关闭重命名与图片
// 查看器对话框。
func ResetChatSessionOnSwitch() {
	searchOpen.Set(false)
	resetChatSearch()
	exitSelectionMode()
	renameOpen.Set(false)
	renameTargetID.Set("")
	renameBusy.Set(false)
	renameError.Set("")
	closeImageViewer()
}

// NotifySearchResult 应用防抖搜索结果：仅当面板打开、查询一致且发起会话
// 与当前聊天窗口一致时生效（串会话/陈旧结果丢弃）。
func NotifySearchResult(conversationID, query string, hits []appruntime.MessageSearchHitSnapshot, err error) {
	if !searchOpen.Get() || strings.TrimSpace(searchQuery.Get()) != query {
		return
	}
	if store.Default().ChatWindow().ConversationID != conversationID {
		return
	}
	if err != nil {
		searchStatus.Set("error")
		searchError.Set("搜索失败")
		setSearchHits(nil)
		return
	}
	searchStatus.Set("done")
	searchError.Set("")
	setSearchHits(hits)
}

// init 注册输入守卫：查询变化即置搜索中状态并交给壳的防抖协调器。
// 包级常驻（不随视图/Tester 生命周期销毁，避免重建后监听丢失）。
func init() {
	ui.Watch(func() string { return searchQuery.Get() }, func(query, _ string) {
		trimmed := strings.TrimSpace(query)
		if trimmed == "" {
			searchStatus.Set("idle")
			searchError.Set("")
			setSearchHits(nil)
			return
		}
		searchStatus.Set("searching")
		searchError.Set("")
		if viewHooks.OnSearchText != nil {
			viewHooks.OnSearchText(store.Default().ChatWindow().ConversationID, trimmed)
		}
	})
}

// chatSearchPanel 绘制会话内搜索面板：输入、状态行与命中列表（点击跳转）。
// 对齐 v3 MessageSearchPanel。
func chatSearchPanel() {
	ui.Column().
		Style(s.Width(s.Fill), s.Gap(6), s.Padding(8), s.Radius(8), s.Background(navActiveBg)).
		Children(func() {
			ui.Row().
				Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).
				Children(func() {
					ui.TextInput(searchQuery).
						Placeholder("搜索当前会话的消息").
						Style(s.Grow(1))
					ui.ButtonBase().
						OnClick(func() { SetSearchOpen(false) }).
						Children(func() {
							ui.Text("×").Style(s.FontSize(12), s.TextColor(secondaryColor))
						})
				})
			ui.Text(func() string {
				switch searchStatus.Get() {
				case "searching":
					return "正在搜索…"
				case "error":
					return searchError.Get()
				case "done":
					if len(currentSearchHits()) == 0 {
						return "未找到匹配消息"
					}
				}
				return ""
			}).Style(s.FontSize(10), s.TextColor(mutedColor))
			ui.List(func() []appruntime.MessageSearchHitSnapshot {
				return currentSearchHits()
			}, func(hit appruntime.MessageSearchHitSnapshot) string {
				return hit.Message.MessageID
			}, func(hit appruntime.MessageSearchHitSnapshot, _ ui.ListRow) {
				searchHitRow(hit)
			}).Style(s.Height(180), s.Width(s.Fill))
		})
}

func searchHitRow(hit appruntime.MessageSearchHitSnapshot) {
	ui.ButtonBase().
		OnClick(func() {
			chatJumpRev.Set(chatJumpRev.Get() + 1)
			if viewHooks.OnSelectSearchHit != nil {
				viewHooks.OnSelectSearchHit(hit)
			}
		}).
		Style(s.Width(s.Fill), s.PaddingX(8), s.PaddingY(4), s.Radius(6)).
		Children(func() {
			ui.Column().
				Style(s.Width(s.Fill), s.Gap(2)).
				Children(func() {
					ui.Text(hit.Message.Body).
						Style(s.FontSize(11), s.TextColor(textColor), s.MaxLines(1))
					ui.Text(searchHitDirectionLabel(hit.Message.Direction)+" · "+FormatChatTime(hit.Message.CreatedAt)).
						Style(s.FontSize(9), s.TextColor(mutedColor))
				})
		})
}
