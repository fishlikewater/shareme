package desktopapp

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"time"

	"shareme/backend/internal/buildinfo"
	"shareme/backend/internal/updater"
)

const (
	updateRequestTimeout = 30 * time.Second
)

// 变量而非常量，便于测试缩短自动检查的等待时间。
var (
	updateFirstCheckDelay = 10 * time.Second
	updateCheckPeriod     = 6 * time.Hour
)

var openExternalURL = func(rawURL string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
	case "darwin":
		command = exec.Command("open", rawURL)
	default:
		command = exec.Command("xdg-open", rawURL)
	}
	if err := command.Start(); err != nil {
		return fmt.Errorf("打开浏览器失败: %w", err)
	}
	return command.Process.Release()
}

type AppInfoSnapshot struct {
	Version string `json:"version"`
}

func (a *DesktopApp) GetAppInfo() (AppInfoSnapshot, error) {
	if err := a.StartupError(); err != nil {
		return AppInfoSnapshot{}, err
	}
	return AppInfoSnapshot{Version: buildinfo.Version}, nil
}

func (a *DesktopApp) GetUpdateStatus() (updater.Status, error) {
	if err := a.StartupError(); err != nil {
		return updater.Status{}, err
	}
	service, err := a.updaterService()
	if err != nil {
		return updater.Status{}, err
	}
	return service.Status(), nil
}

func (a *DesktopApp) CheckForUpdate() (updater.Status, error) {
	if err := a.StartupError(); err != nil {
		return updater.Status{}, err
	}
	service, err := a.updaterService()
	if err != nil {
		return updater.Status{}, err
	}
	ctx, cancel := context.WithTimeout(a.commandContext(), updateRequestTimeout)
	defer cancel()
	status, err := service.Check(ctx, true)
	if err == nil {
		a.publishUpdateStatus(status)
	}
	return status, err
}

func (a *DesktopApp) DownloadUpdate() (updater.Status, error) {
	if err := a.StartupError(); err != nil {
		return updater.Status{}, err
	}
	service, err := a.updaterService()
	if err != nil {
		return updater.Status{}, err
	}
	status, err := service.Download(a.commandContext())
	if err == nil {
		a.publishUpdateStatus(status)
	}
	return status, err
}

func (a *DesktopApp) CancelUpdate() bool {
	if err := a.StartupError(); err != nil {
		return false
	}
	service, err := a.updaterService()
	if err != nil {
		return false
	}
	return service.CancelDownload()
}

func (a *DesktopApp) ApplyUpdate() error {
	if err := a.StartupError(); err != nil {
		return err
	}
	service, err := a.updaterService()
	if err != nil {
		return err
	}
	if err := service.Apply(); err != nil {
		return err
	}
	ctx := a.commandContext()
	if quit := a.quit; quit != nil {
		go quit(ctx)
	}
	return nil
}

func (a *DesktopApp) OpenReleasePage() error {
	if err := a.StartupError(); err != nil {
		return err
	}
	releaseURL := updater.ReleasePageURL
	if service, err := a.updaterService(); err == nil {
		if status := service.Status(); status.ReleaseURL != "" {
			releaseURL = status.ReleaseURL
		}
	}
	return openExternalURL(releaseURL)
}

// StartUpdateLoop runs the throttled automatic update check: the first check
// fires shortly after startup, later iterations rely on the service's 24h
// throttle. onStatus receives every successful automatic result; onNotify is
// called at most once per version when a new release becomes available.
func (a *DesktopApp) StartUpdateLoop(onStatus func(updater.Status), onNotify func(updater.Status)) {
	a.updaterMu.Lock()
	a.updaterListener = onStatus
	a.updaterMu.Unlock()
	go func() {
		ctx := a.commandContext()
		if !waitForInterval(ctx, updateFirstCheckDelay) {
			return
		}
		for {
			service, err := a.updaterService()
			if err == nil {
				checkCtx, cancel := context.WithTimeout(ctx, updateRequestTimeout)
				status, checkErr := service.Check(checkCtx, false)
				cancel()
				if checkErr == nil {
					a.publishUpdateStatus(status)
					if onNotify != nil && service.ConsumeNotification() {
						onNotify(status)
					}
				}
			}
			if !waitForInterval(ctx, updateCheckPeriod) {
				return
			}
		}
	}()
}

func (a *DesktopApp) updaterService() (*updater.Service, error) {
	a.updaterMu.Lock()
	defer a.updaterMu.Unlock()
	if a.updaterSvc != nil {
		return a.updaterSvc, nil
	}
	process := a.process()
	if process == nil {
		return nil, errors.New("桌面运行时尚未启动")
	}
	cfg := process.Config()
	a.updaterSvc = updater.NewService(updater.Options{
		DataDir:        cfg.DataDir,
		TempDir:        cfg.TempDir,
		CurrentVersion: buildinfo.Version,
	})
	return a.updaterSvc, nil
}

func (a *DesktopApp) publishUpdateStatus(status updater.Status) {
	a.updaterMu.Lock()
	listener := a.updaterListener
	a.updaterMu.Unlock()
	if listener != nil {
		listener(status)
	}
}

func waitForInterval(ctx context.Context, interval time.Duration) bool {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
