package desktopapp

import (
	_ "embed"
	"errors"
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
	"shareme/backend/internal/localfile"
	"shareme/backend/internal/updater"
)

//go:embed assets/tray.png
var trayIconPNG []byte

//go:embed assets/app-icon.png
var appIconPNG []byte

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
	initialState := initialWorkbenchState(dataDir)
	workbench.SetSidebarCollapsed(initialState.SidebarCollapsed)
	workbench.SetThemePreference(initialState.ThemeDark)
	saver := newWorkbenchStateSaver(filepath.Join(dataDir, workbenchStateFile), initialState)
	s.markRead = newMarkReadTracker()
	history := newChatHistory(store.Default(), s.desktopApp.ListMessageHistory, s.desktopApp.ListMessageHistoryEndingAt)
	searcher := newChatSearcher(300 * time.Millisecond)
	workbench.SetHooks(workbench.Hooks{
		OnSidebarToggled: saver.SaveSidebar,
		OnThemeToggled:   saver.SaveTheme,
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
		OnSendFile: func(conversationID string) {
			go func() {
				_, err := s.desktopApp.SendFile(conversationID)
				if err != nil && !errors.Is(err, localfile.ErrPickerCancelled) {
					log.Printf("send file: %v", err)
				}
				s.win.Update(func() {
					if err != nil && errors.Is(err, localfile.ErrPickerCancelled) {
						workbench.NotifyPickFileCancelled()
						return
					}
					workbench.NotifyFileSendResult(conversationID, err == nil)
				})
			}()
		},
		OnPickLocalFile: func(conversationID string) {
			go func() {
				file, err := s.desktopApp.PickLocalFile()
				if err != nil && !errors.Is(err, localfile.ErrPickerCancelled) {
					log.Printf("pick local file: %v", err)
				}
				s.win.Update(func() {
					if err != nil && errors.Is(err, localfile.ErrPickerCancelled) {
						workbench.NotifyPickFileCancelled()
						return
					}
					workbench.NotifyPickLocalFileResult(conversationID, file, err)
				})
			}()
		},
		OnSendAcceleratedFile: func(conversationID, localFileID string) {
			go func() {
				_, err := s.desktopApp.SendAcceleratedFile(conversationID, localFileID)
				if err != nil {
					log.Printf("send accelerated file: %v", err)
				}
				s.win.Update(func() {
					workbench.NotifyFileSendResult(conversationID, err == nil)
				})
			}()
		},
		OnSendDroppedFile: func(conversationID, path string) {
			go func() {
				_, err := s.desktopApp.SendFilePath(conversationID, path)
				if err != nil {
					log.Printf("send dropped file: %v", err)
				}
				s.win.Update(func() {
					workbench.NotifyFileSendResult(conversationID, err == nil)
				})
			}()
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
		OnRevealInExplorer: func(path string) {
			go func() {
				err := revealInFileManager(path)
				if err != nil {
					log.Printf("reveal file %q: %v", path, err)
				}
				s.win.Update(func() {
					workbench.NotifyRevealFileResult(err)
				})
			}()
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
		OnDeleteConversation: func(conversationID string) {
			go func() {
				err := s.desktopApp.DeleteConversation(conversationID)
				if err != nil {
					log.Printf("delete conversation %s: %v", conversationID, err)
				}
				s.win.Update(func() {
					workbench.NotifyDeleteConversationResult(conversationID, err)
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
		OnSaveSettings: func(settings appruntime.SettingsSnapshot) {
			go func() {
				updated, err := s.desktopApp.UpdateSettings(settings)
				if err != nil {
					log.Printf("update settings: %v", err)
				}
				s.win.Update(func() {
					workbench.NotifySaveSettingsResult(updated, err)
				})
			}()
		},
		OnCheckUpdate: func() {
			go func() {
				status, err := s.desktopApp.CheckForUpdate()
				showStatus, commandError := true, ""
				if err != nil {
					log.Printf("check update: %v", err)
					status, showStatus, commandError = resolveCheckUpdateFailure(err, s.desktopApp.GetUpdateStatus)
				}
				s.win.Update(func() {
					if commandError != "" {
						workbench.NotifyUpdateCommandError(commandError)
						return
					}
					if showStatus {
						workbench.NotifyUpdateStatus(status)
					}
				})
			}()
		},
		OnDownloadUpdate: func() {
			go func() {
				done := make(chan struct{})
				go s.pollUpdateStatus(done)
				status, err := s.desktopApp.DownloadUpdate()
				close(done)
				if err != nil {
					log.Printf("download update: %v", err)
				}
				s.win.Update(func() {
					dispatchDownloadOutcome(status, err, workbench.NotifyUpdateStatus, workbench.NotifyUpdateCommandError)
				})
			}()
		},
		OnCancelUpdate: func() {
			go func() {
				if !s.desktopApp.CancelUpdate() {
					log.Printf("cancel update: nothing to cancel")
				}
				status, err := s.desktopApp.GetUpdateStatus()
				if err != nil {
					log.Printf("refresh update status: %v", err)
					return
				}
				s.win.Update(func() {
					workbench.NotifyUpdateStatus(status)
				})
			}()
		},
		OnApplyUpdate: func() {
			go func() {
				err := s.desktopApp.ApplyUpdate()
				if err != nil {
					log.Printf("apply update: %v", err)
					s.win.Update(func() {
						workbench.NotifyApplyUpdateResult(err)
					})
					return
				}
				s.win.Update(func() {
					workbench.NotifyApplyUpdateResult(nil)
				})
			}()
		},
		OnOpenReleasePage: func() {
			go func() {
				if err := s.desktopApp.OpenReleasePage(); err != nil {
					log.Printf("open release page: %v", err)
					s.win.Update(func() {
						workbench.NotifyUpdateCommandError(err.Error())
					})
				}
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
	if err := s.win.SetIcon(appIconPNG); err != nil {
		log.Printf("set window icon: %v", err)
	}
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
	workbench.BeginSettingsLoad()
	go s.loadInitialSettings()
	// 旧桌面壳的前端在挂载后回调 UiReady；原生壳在窗口与视图就绪后同点标记，
	// 保持 SHAREME_UI_READY_MARKER 冒烟契约。
	if err := s.desktopApp.UiReady(); err != nil {
		log.Printf("mark ui ready: %v", err)
	}
}

// loadInitialSettings 首帧并行加载本机设置、版本与更新状态；
// 任一失败仅记录日志（设置页按未加载态呈现）。
func (s *mygoShell) loadInitialSettings() {
	settings, settingsErr := s.desktopApp.GetSettings()
	appInfo, appInfoErr := s.desktopApp.GetAppInfo()
	status, statusErr := s.desktopApp.GetUpdateStatus()
	if settingsErr != nil {
		log.Printf("load settings: %v", settingsErr)
	}
	if appInfoErr != nil {
		log.Printf("load app info: %v", appInfoErr)
	}
	if statusErr != nil {
		log.Printf("load update status: %v", statusErr)
	}
	s.win.Update(func() {
		workbench.NotifySettingsLoaded(settings, settingsErr)
		if appInfoErr == nil {
			workbench.NotifyAppInfo(appInfo.Version)
		}
		if statusErr == nil {
			workbench.NotifyUpdateStatus(status)
		}
	})
}

// downloadUpdateOutcome 把下载命令结果映射为面板动作：带 phase 的结果
// （取消→available、失败→error+详情、成功→ready）只呈现状态；无 phase
// 的系统异常才回退命令错误行（对齐 v3：刷新成功时从不写 commandError）。
func downloadUpdateOutcome(status updater.Status, err error) (updater.Status, bool, string) {
	if status.Phase != "" {
		return status, true, ""
	}
	if err != nil {
		return updater.Status{}, false, err.Error()
	}
	return updater.Status{}, false, ""
}

// resolveCheckUpdateFailure 在检查失败时优先刷新状态（v3 语义：刷新成功
// 展示状态、不写命令错误）；刷新也失败才回退命令错误行。
func resolveCheckUpdateFailure(err error, refresh func() (updater.Status, error)) (updater.Status, bool, string) {
	if refreshed, refreshErr := refresh(); refreshErr == nil {
		return refreshed, true, ""
	}
	if err != nil {
		return updater.Status{}, false, err.Error()
	}
	return updater.Status{}, false, ""
}

// dispatchDownloadOutcome 把下载结果分发给回调：取消/失败只推状态
// （阶段与详情由状态承载），无状态系统异常才推命令错误行。分发逻辑
// 独立于 workbench 全局 Notify，便于注入回调单测接线层。
func dispatchDownloadOutcome(status updater.Status, err error, onStatus func(updater.Status), onCommandError func(string)) {
	status, showStatus, commandError := downloadUpdateOutcome(status, err)
	if commandError != "" {
		onCommandError(commandError)
	}
	if showStatus {
		onStatus(status)
	}
}

// pollUpdateStatus 在下载期间每 500ms 刷新一次更新状态（对齐 v3 轮询），
// done 关闭后退出。
func (s *mygoShell) pollUpdateStatus(done <-chan struct{}) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			status, err := s.desktopApp.GetUpdateStatus()
			if err != nil {
				continue
			}
			s.win.Update(func() {
				workbench.NotifyUpdateStatus(status)
			})
		}
	}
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
	s.win.Update(func() {
		workbench.NotifyUpdateStatus(status)
	})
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
