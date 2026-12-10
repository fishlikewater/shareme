//go:build mygo

package desktopapp

import (
	"context"
	"errors"
	"testing"

	"shareme/backend/internal/updater"
)

func TestDownloadUpdateOutcomeSuccess(t *testing.T) {
	status := updater.Status{Phase: updater.PhaseReady, Progress: 100}
	got, showStatus, commandError := downloadUpdateOutcome(status, nil)
	if !showStatus || got.Phase != updater.PhaseReady || commandError != "" {
		t.Fatalf("success outcome = (%+v,%v,%q)", got, showStatus, commandError)
	}
}

func TestDownloadUpdateOutcomeCancelled(t *testing.T) {
	// 取消下载：Download 返回 context.Canceled 且状态回落 available，
	// 属可预期操作，不得显示命令错误（v3 刷新成功时从不写 commandError）。
	status := updater.Status{Phase: updater.PhaseAvailable, LatestVersion: "1.2.0"}
	got, showStatus, commandError := downloadUpdateOutcome(status, context.Canceled)
	if !showStatus || got.Phase != updater.PhaseAvailable {
		t.Fatalf("cancel outcome = (%+v,%v), want available status shown", got, showStatus)
	}
	if commandError != "" {
		t.Fatalf("cancel must not raise command error, got %q", commandError)
	}
}

func TestDownloadUpdateOutcomeErrorPhase(t *testing.T) {
	// 下载失败：状态已带 error 详情，卡片展示详情，不再叠加命令错误行。
	status := updater.Status{Phase: updater.PhaseError, Error: "校验失败"}
	got, showStatus, commandError := downloadUpdateOutcome(status, errors.New("download failed"))
	if !showStatus || got.Error != "校验失败" || commandError != "" {
		t.Fatalf("error-phase outcome = (%+v,%v,%q)", got, showStatus, commandError)
	}
}

func TestDownloadUpdateOutcomeNoStatus(t *testing.T) {
	// 无状态的系统异常（如运行时未就绪）回退命令错误行。
	_, showStatus, commandError := downloadUpdateOutcome(updater.Status{}, errors.New("桌面运行时尚未启动"))
	if showStatus || commandError != "桌面运行时尚未启动" {
		t.Fatalf("no-status outcome = (%v,%q)", showStatus, commandError)
	}
}

func TestResolveCheckUpdateFailureRefreshFirst(t *testing.T) {
	refreshed := updater.Status{Phase: updater.PhaseUpToDate, CurrentVersion: "1.0.0"}
	refreshes := 0
	status, showStatus, commandError := resolveCheckUpdateFailure(errors.New("network"), func() (updater.Status, error) {
		refreshes++
		return refreshed, nil
	})
	if refreshes != 1 || !showStatus || status.Phase != updater.PhaseUpToDate {
		t.Fatalf("refresh-first outcome = (%+v,%v) refreshes=%d", status, showStatus, refreshes)
	}
	if commandError != "" {
		t.Fatalf("refresh success must not raise command error, got %q", commandError)
	}
}

func TestResolveCheckUpdateFailureBothFail(t *testing.T) {
	_, showStatus, commandError := resolveCheckUpdateFailure(errors.New("network down"), func() (updater.Status, error) {
		return updater.Status{}, errors.New("refresh failed")
	})
	if showStatus || commandError != "network down" {
		t.Fatalf("both-fail outcome = (%v,%q)", showStatus, commandError)
	}
}

// dispatchDownloadOutcome 接线层测试：注入回调后取消只推状态，
// 无状态系统异常才推命令错误（r1 P1-1 回归保护）。
func TestDispatchDownloadOutcomeCancelledPushesStatusOnly(t *testing.T) {
	status := updater.Status{Phase: updater.PhaseAvailable, LatestVersion: "1.2.0"}
	var pushed []updater.Status
	var commandErrors []string
	dispatchDownloadOutcome(status, context.Canceled,
		func(s updater.Status) { pushed = append(pushed, s) },
		func(msg string) { commandErrors = append(commandErrors, msg) })
	if len(pushed) != 1 || pushed[0].Phase != updater.PhaseAvailable {
		t.Fatalf("cancel must push available status, got %+v", pushed)
	}
	if len(commandErrors) != 0 {
		t.Fatalf("cancel must not push command error, got %v", commandErrors)
	}
}

func TestDispatchDownloadOutcomeNoStatusPushesCommandError(t *testing.T) {
	var pushed []updater.Status
	var commandErrors []string
	dispatchDownloadOutcome(updater.Status{}, errors.New("桌面运行时尚未启动"),
		func(s updater.Status) { pushed = append(pushed, s) },
		func(msg string) { commandErrors = append(commandErrors, msg) })
	if len(pushed) != 0 {
		t.Fatalf("no-status failure must not push status, got %+v", pushed)
	}
	if len(commandErrors) != 1 || commandErrors[0] != "桌面运行时尚未启动" {
		t.Fatalf("command errors = %v", commandErrors)
	}
}

func TestDispatchDownloadOutcomeSuccessPushesStatus(t *testing.T) {
	status := updater.Status{Phase: updater.PhaseReady, Progress: 100}
	pushed, commandErrors := 0, 0
	dispatchDownloadOutcome(status, nil,
		func(updater.Status) { pushed++ },
		func(string) { commandErrors++ })
	if pushed != 1 || commandErrors != 0 {
		t.Fatalf("pushed=%d commandErrors=%d", pushed, commandErrors)
	}
}
