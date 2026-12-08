//go:build mygo

package desktopapp

import (
	"context"
	"fmt"

	"github.com/egoist/mygo"

	"shareme/backend/internal/api"
	"shareme/backend/internal/desktop"
	"shareme/backend/internal/desktopapp/uiviews/store"
)

type mygoDialogs struct{}

func (mygoDialogs) OpenFile(ctx context.Context) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: nil, Title: "选择要发送的文件"})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", fmt.Errorf("未选择文件")
	}
	return paths[0], nil
}

func defaultDesktopDeps() desktopAppDeps {
	return desktopAppDeps{
		emitter: desktop.EventEmitterFunc(func(_ context.Context, _ string, payload ...any) {
			for _, p := range payload {
				if ev, ok := p.(api.Event); ok {
					store.Dispatch(ev)
				}
			}
		}),
		dialogs: mygoDialogs{},
		quit: func(context.Context) {
			// 关窗钩子默认只隐藏窗口；退出前先置位，否则 App.Quit 关闭窗口时
			// 会被 PreventDefault 取消，运行时致命错误与更新退出都会退不掉。
			if shell := activeShellMygo.Load(); shell != nil {
				shell.quitting.Store(true)
			}
			mygo.App.Quit()
		},
	}
}
