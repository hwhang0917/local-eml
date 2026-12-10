//go:build windows || linux

package main

import (
	"log/slog"
	"runtime"
	"sync"

	"fyne.io/systray"

	"github.com/hwhang0917/local-eml/web"
)

// startTray shows the app-mode tray icon, with a menu to open another window
// or to exit. It returns the func that removes it again. Where there is no
// tray to show it in, app mode just runs without one.
//
// macOS has no tray icon: the library behind it needs cgo there, and the
// release builds are pure Go.
func startTray(opts trayOptions) (stop func()) {
	if !trayAvailable() {
		slog.Info("no system tray; running without a tray icon")
		return func() {}
	}
	text := trayTextFor(userLocale())
	icon := trayIcon(web.AppIcon)
	var once sync.Once
	go func() {
		// The Windows message loop must stay on the thread that made the
		// tray's window.
		runtime.LockOSThread()
		defer func() {
			if r := recover(); r != nil {
				slog.Warn("tray icon stopped", "panic", r)
			}
		}()
		systray.Run(func() {
			if len(icon) > 0 {
				systray.SetIcon(icon)
			}
			tip := text.tooltip
			if opts.temporary {
				tip = text.tooltipTemp
			}
			systray.SetTooltip(tip)
			open := systray.AddMenuItem(text.open, "")
			systray.AddSeparator()
			exit := systray.AddMenuItem(text.exit, "")
			// A left click opens a window too, like most tray apps.
			systray.SetOnTapped(func() { go opts.open() })
			go func() {
				for {
					select {
					case <-open.ClickedCh:
						go opts.open()
					case <-exit.ClickedCh:
						if opts.losesMail() && !confirmExit(text) {
							continue
						}
						opts.exit()
						return
					}
				}
			}()
		}, nil)
	}()
	return func() { once.Do(systray.Quit) }
}
