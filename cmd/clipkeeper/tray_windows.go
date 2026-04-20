//go:build windows

package main

import (
	_ "embed"
	"sync"

	"github.com/getlantern/systray"
)

//go:embed assets/icon.ico
var trayIcon []byte

type trayController interface {
	updatePaused(bool)
	shutdown()
}

type windowsTray struct {
	app       *DesktopApp
	ready     chan struct{}
	quitOnce  sync.Once
	pauseItem *systray.MenuItem
}

func registerTray(app *DesktopApp) {
	tray := &windowsTray{
		app:   app,
		ready: make(chan struct{}),
	}
	app.tray = tray
	systray.Register(tray.onReady, tray.onExit)
}

func (t *windowsTray) onReady() {
	systray.SetIcon(trayIcon)
	systray.SetTooltip("ClipKeeper")

	showItem := systray.AddMenuItem("打开历史", "显示主窗口")
	t.pauseItem = systray.AddMenuItem("暂停监听", "暂停或恢复剪切板监听")
	systray.AddSeparator()
	quitItem := systray.AddMenuItem("退出", "退出 ClipKeeper")

	close(t.ready)

	go func() {
		for {
			select {
			case <-showItem.ClickedCh:
				t.app.ShowFromTray()
			case <-t.pauseItem.ClickedCh:
				t.app.TogglePaused()
			case <-quitItem.ClickedCh:
				t.app.QuitFromTray()
				return
			}
		}
	}()
}

func (t *windowsTray) onExit() {}

func (t *windowsTray) updatePaused(paused bool) {
	<-t.ready
	if paused {
		t.pauseItem.SetTitle("恢复监听")
		return
	}
	t.pauseItem.SetTitle("暂停监听")
}

func (t *windowsTray) shutdown() {
	t.quitOnce.Do(func() {
		select {
		case <-t.ready:
			systray.Quit()
		default:
		}
	})
}
