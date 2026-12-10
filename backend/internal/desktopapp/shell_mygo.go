//go:build mygo

package desktopapp

import (
	_ "embed"
	"fmt"
	"log"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	appruntime "shareme/backend/internal/app"
	"shareme/backend/internal/buildinfo"
	"shareme/backend/internal/desktopapp/uiviews/floatball"
	"shareme/backend/internal/desktopapp/uiviews/store"
	"shareme/backend/internal/desktopapp/uiviews/workbench"
	"shareme/backend/internal/updater"
)

//go:embed assets/tray.png
var trayIconPNG []byte

type mygoShell struct {
	desktopApp *DesktopApp
	win        *mygo.Window
	ball       *floatballWindow
	tray       *mygo.Tray
	syncMgr    *workbenchSync
	markRead   *markReadTracker
	quitting   atomic.Bool
}

func newMygoShell(desktopApp *DesktopApp) *mygoShell {
	return &mygoShell{desktopApp: desktopApp}
}

func (s *mygoShell) setup() {
	dataDir := s.desktopApp.Config().DataDir
	workbench.SetSidebarCollapsed(initialWorkbenchCollapsed(dataDir))
	saver := newWorkbenchStateSaver(filepath.Join(dataDir, workbenchStateFile))
	s.markRead = newMarkReadTracker()
	history := newChatHistory(store.Default(), s.desktopApp.ListMessageHistory, s.desktopApp.ListMessageHistoryEndingAt)
	searcher := newChatSearcher(300 * time.Millisecond)
	workbench.SetHooks(workbench.Hooks{
		OnSidebarToggled: saver.Save,
		OnSelectConversation: func(conversationID string) {
			selectConversation(store.Default(), s.markRead, s.desktopApp.MarkConversationRead, conversationID)
			history.Open(conversationID)
		},
		OnLoadOlder: history.LoadOlder,
		OnSendText: func(conversationID, body string) {
			sendChatText(store.Default(), s.desktopApp.SendText, func(conversationID string, ok bool, errMsg string) {
				s.win.Update(func() {
					workbench.NotifySendResult(conversationID, ok, errMsg)
				})
			}, conversationID, body)
		},
		OnDeleteMessage: func(conversationID, messageID string) {
			deleteChatMessage(store.Default(), s.desktopApp.RemoveMessage, func(_ string, err error) {
				s.win.Update(func() {
					workbench.NotifyDeleteResult(conversationID, err)
				})
			}, messageID)
		},
		OnDeleteMessages: func(conversationID string, messageIDs []string) {
			deleteChatMessages(store.Default(), history, s.desktopApp.RemoveMessages, func(conversationID string, err error) {
				s.win.Update(func() {
					workbench.NotifyBulkDeleteResult(conversationID, err)
				})
			}, conversationID, messageIDs)
		},
		OnRenameConversation: func(conversationID, name string) {
			go func() {
				updated, err := s.desktopApp.SetConversationName(conversationID, name)
				if err != nil {
					log.Printf("rename conversation %s: %v", conversationID, err)
				}
				s.win.Update(func() {
					workbench.NotifyRenameResult(conversationID, updated, err)
				})
			}()
		},
		OnSearchText: func(conversationID, query string) {
			searcher.Search(s.desktopApp.SearchMessages, func(conversationID, query string, hits []appruntime.MessageSearchHitSnapshot, err error) {
				s.win.Update(func() {
					workbench.NotifySearchResult(conversationID, query, hits, err)
				})
			}, conversationID, query)
		},
		OnSelectSearchHit: history.JumpToMessage,
		OnJumpLatest:      history.ReloadLatest,
		OnStartPairing: func(peerDeviceID string) {
			go func() {
				updated, err := s.desktopApp.StartPairing(peerDeviceID)
				if err != nil {
					log.Printf("start pairing %s: %v", peerDeviceID, err)
				}
				s.win.Update(func() {
					workbench.NotifyStartPairingResult(peerDeviceID, updated, err)
				})
			}()
		},
		OnAcceptPairing: func(pairingID string) {
			go func() {
				updated, err := s.desktopApp.AcceptPairing(pairingID)
				if err != nil {
					log.Printf("accept pairing %s: %v", pairingID, err)
				}
				s.win.Update(func() {
					workbench.NotifyAcceptPairingResult(pairingID, updated, err)
				})
			}()
		},
		OnConfirmPairing: func(pairingID string) {
			go func() {
				updated, err := s.desktopApp.ConfirmPairing(pairingID)
				if err != nil {
					log.Printf("confirm pairing %s: %v", pairingID, err)
				}
				s.win.Update(func() {
					workbench.NotifyConfirmPairingResult(pairingID, updated, err)
				})
			}()
		},
		OnRejectPairing: func(pairingID string) {
			go func() {
				updated, err := s.desktopApp.RejectPairing(pairingID)
				if err != nil {
					log.Printf("reject pairing %s: %v", pairingID, err)
				}
				s.win.Update(func() {
					workbench.NotifyRejectPairingResult(pairingID, updated, err)
				})
			}()
		},
		OnAddPeerByAddress: func(address string) {
			go func() {
				updated, err := s.desktopApp.AddPeerByAddress(address)
				if err != nil {
					log.Printf("add peer %s: %v", address, err)
				}
				s.win.Update(func() {
					workbench.NotifyAddPeerByAddressResult(address, updated, err)
				})
			}()
		},
		OnSetPeerRemark: func(deviceID, remarkName string) {
			go func() {
				updated, err := s.desktopApp.SetPeerRemark(deviceID, remarkName)
				if err != nil {
					log.Printf("set peer remark %s: %v", deviceID, err)
				}
				s.win.Update(func() {
					workbench.NotifySetPeerRemarkResult(deviceID, updated, err)
				})
			}()
		},
		OnSetPeerPinned: func(deviceID string, pinned bool) {
			go func() {
				updated, err := s.desktopApp.SetPeerPinned(deviceID, pinned)
				if err != nil {
					log.Printf("set peer pinned %s: %v", deviceID, err)
				}
				s.win.Update(func() {
					workbench.NotifySetPeerPinnedResult(deviceID, updated, err)
				})
			}()
		},
		OnDeletePeer: func(deviceID string) {
			go func() {
				err := s.desktopApp.DeletePeer(deviceID)
				if err != nil {
					log.Printf("delete peer %s: %v", deviceID, err)
				}
				s.win.Update(func() {
					workbench.NotifyDeletePeerResult(deviceID, err)
				})
			}()
		},
		OnCreateConversationForPeer: func(peerDeviceID string) {
			go func() {
				conv, err := s.desktopApp.CreateConversation(peerDeviceID, "")
				if err != nil {
					log.Printf("create conversation for %s: %v", peerDeviceID, err)
				}
				s.win.Update(func() {
					workbench.NotifyCreateConversationForPeerResult(peerDeviceID, conv, err)
				})
			}()
		},
	})

	s.win = mygo.NewWindow(mygo.WindowOptions{
		Title:     "shareme",
		Width:     1360,
		Height:    900,
		MinWidth:  1080,
		MinHeight: 720,
		Content:   ui.View(workbench.View),
	})
	s.win.OnClose(func(e *mygo.CloseEvent) {
		if s.quitting.Load() {
			return
		}
		e.PreventDefault()
		s.win.Hide()
	})
	floatball.SetHooks(floatball.Hooks{
		OnToggleWorkbench: s.toggleMainWindow,
		BuildMenu:         s.buildBallMenu,
		OnFileDragOver:    func(over bool) { s.ball.handleFileDragOver(over) },
		OnFileDrop: func(files []string) {
			log.Printf("floatball element drop: %d files", len(files))
			s.ball.quickSendAtPointer(files)
		},
	})
	s.ball = newFloatballWindow(s)
	s.ball.create()
	s.win.OnEnterFullScreen(func() { s.ball.hide() })
	s.win.OnLeaveFullScreen(func() { s.ball.show() })
	store.Default().SetInvalidate(func() {
		s.win.Update(func() {
			store.Default().Version().Update(func(v int) int { return v + 1 })
		})
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "shareme",
		Icon:    trayIconPNG,
		ToolTip: "shareme",
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "打开工作台", Click: func(*mygo.MenuItem, *mygo.Window) { s.showMainWindow() }},
			{Label: "显示浮球", Click: func(*mygo.MenuItem, *mygo.Window) { s.ball.show() }},
			{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { s.quit() }},
		}),
	})
	if err != nil {
		log.Printf("tray unavailable: %v", err)
	} else {
		s.tray = tray
	}
	s.syncMgr = newWorkbenchSync(s.desktopApp.Bootstrap, store.Default(), workbenchSyncInterval)
	s.syncMgr.Start()
}

func (s *mygoShell) showMainWindow() {
	s.win.Show()
	s.win.Focus()
}

func (s *mygoShell) toggleMainWindow() {
	// 与 v3 一致：可见且聚焦才隐藏；可见但未聚焦（被其他应用盖住）时拉到前台。
	if mainWindowShouldHide(s.win.IsVisible(), s.win.IsFocused()) {
		s.win.Hide()
		return
	}
	s.showMainWindow()
}

func (s *mygoShell) quit() {
	if s.quitting.Swap(true) {
		return
	}
	if s.syncMgr != nil {
		s.syncMgr.Stop()
	}
	if s.ball != nil {
		s.ball.stopTimers()
	}
	mygo.App.Quit()
}

func (s *mygoShell) applyUpdateStatus(status updater.Status) {
	store.Default().SetUpdateStatus(updateStatusSummary(status))
}

func (s *mygoShell) notifyUpdateAvailable(status updater.Status) {
	store.Default().SetUpdateStatus("发现新版本：" + updateStatusSummary(status))
}

func (s *mygoShell) buildBallMenu(m *ui.Menu) {
	m.Item("打开工作台").OnClick(s.showMainWindow)
	m.Item("浮球置顶").Checked(s.ball.isAlwaysOnTop()).OnClick(func() {
		s.ball.setAlwaysOnTop(!s.ball.isAlwaysOnTop())
	})
	m.Item("检查更新").OnClick(s.checkForUpdateManually)
	m.Separator()
	m.Item("关于").OnClick(s.showAboutDialog)
	m.Item("退出").OnClick(s.quit)
}

func (s *mygoShell) checkForUpdateManually() {
	go func() {
		status, err := s.desktopApp.CheckForUpdate()
		if err != nil {
			s.showInfoDialog("检查更新失败", err.Error())
			return
		}
		switch status.Phase {
		case updater.PhaseAvailable:
			s.showInfoDialog("发现新版本", fmt.Sprintf(
				"shareme %s 已发布，可在“设置 → 软件更新”中下载安装。", status.LatestVersion))
		case updater.PhaseUpToDate:
			s.showInfoDialog("检查更新", "当前已是最新版本。")
		case updater.PhaseError:
			s.showInfoDialog("检查更新失败", status.Error)
		default:
			s.showInfoDialog("检查更新", "更新状态已刷新。")
		}
	}()
}

func (s *mygoShell) showAboutDialog() {
	s.showInfoDialog("关于 shareme", fmt.Sprintf(
		"shareme 局域网文件与消息传输\nMyGo 原生桌面版 · 版本 %s", buildinfo.Version))
}

// showInfoDialog 在 goroutine 中弹消息框：Dialog.Message 会阻塞到关闭。
func (s *mygoShell) showInfoDialog(title, message string) {
	go func() {
		if _, err := mygo.Dialog.Message(mygo.MessageOptions{
			Type:    mygo.MessageInfo,
			Title:   title,
			Message: message,
			Buttons: []string{"确定"},
		}); err != nil {
			log.Printf("info dialog %q: %v", title, err)
		}
	}()
}

func updateStatusSummary(status updater.Status) string {
	if status.Error != "" {
		return "更新失败：" + status.Error
	}
	if status.LatestVersion != "" && status.LatestVersion != status.CurrentVersion {
		return fmt.Sprintf("可用新版本 %s（当前 %s）", status.LatestVersion, status.CurrentVersion)
	}
	if status.Phase != "" {
		return "更新状态：" + status.Phase
	}
	return "更新：空闲"
}
