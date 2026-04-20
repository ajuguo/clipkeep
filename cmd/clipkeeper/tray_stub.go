//go:build !windows

package main

type trayController interface {
	updatePaused(bool)
	shutdown()
}

type noopTray struct{}

func registerTray(app *DesktopApp) {
	app.tray = noopTray{}
}

func (noopTray) updatePaused(bool) {}

func (noopTray) shutdown() {}
