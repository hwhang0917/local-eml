//go:build wails

package main

import (
	"log/slog"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/hwhang0917/local-eml/web"
)

// SPIKE: app mode in a window of its own (Wails v3) instead of a borrowed
// browser window. Built only with -tags wails.

// appWindow is the app's own window, its tray icon, and the lock that keeps
// a second launch from opening another.
type appWindow struct {
	app       *application.App
	temporary bool
	mu        sync.Mutex
	window    *application.WebviewWindow
}

// newAppWindow claims the single-instance lock. A second launch of a normal
// (not temporary) session never returns from here: Wails hands its launch to
// the first one, which brings its window forward, and exits.
func newAppWindow(temporary bool) *appWindow {
	w := &appWindow{temporary: temporary}
	opts := application.Options{
		Name:        "Local Eml",
		Description: "Private, local .eml archive and viewer",
		Icon:        web.AppIcon,
		LogLevel:    slog.LevelWarn,
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	}
	if !temporary {
		opts.SingleInstance = &application.SingleInstanceOptions{
			UniqueID: "dev.runfridge.local-eml",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				w.show()
			},
		}
	}
	w.app = application.New(opts)
	return w
}

func (w *appWindow) show() {
	w.mu.Lock()
	win := w.window
	w.mu.Unlock()
	if win == nil {
		return
	}
	win.Show()
	win.Restore()
	win.Focus()
}

// run opens the window on url and blocks until the app quits: the window was
// closed, or Exit was picked in the tray menu.
func (w *appWindow) run(url string) int {
	win := w.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Local Eml",
		Width:     1280,
		Height:    860,
		MinWidth:  640,
		MinHeight: 480,
		URL:       url,
	})
	w.mu.Lock()
	w.window = win
	w.mu.Unlock()

	text := trayTextFor(userLocale())
	tray := w.app.SystemTray.New()
	tray.SetIcon(web.AppIcon)
	tip := text.tooltip
	if w.temporary {
		tip = text.tooltipTemp
	}
	tray.SetTooltip(tip)
	menu := w.app.NewMenu()
	menu.Add(text.open).OnClick(func(*application.Context) { w.show() })
	menu.AddSeparator()
	menu.Add(text.exit).OnClick(func(*application.Context) { w.app.Quit() })
	tray.SetMenu(menu)
	tray.OnClick(w.show)

	if err := w.app.Run(); err != nil {
		slog.Error("app window", "err", err)
		return 1
	}
	return 0
}

// quit closes the window from outside (the server is shutting down).
func (w *appWindow) quit() { w.app.Quit() }
