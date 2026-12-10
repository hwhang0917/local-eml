//go:build wails

package main

import (
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/hwhang0917/local-eml/internal/paths"
	"github.com/hwhang0917/local-eml/web"
)

// redactURL drops the sign-in code from a URL before it is logged.
func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.RawQuery = ""
	return u.String()
}

// SPIKE: app mode in a window of its own (Wails v3) instead of a borrowed
// browser window. Built only with -tags wails.

// appWindow is the app's own window, its tray icon, and the lock that keeps
// a second launch from opening another.
type appWindow struct {
	app       *application.App
	temporary bool
	log       *slog.Logger
	mu        sync.Mutex
	window    *application.WebviewWindow
}

// newAppWindow claims the single-instance lock. A second launch of a normal
// (not temporary) session never returns from here: Wails hands its launch to
// the first one, which brings its window forward, and exits.
func newAppWindow(temporary bool) *appWindow {
	w := &appWindow{temporary: temporary}
	// A double-click has no console, so everything the window does, and any
	// crash, goes to logs/app-window.log.
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if f := openWindowLog(); f != nil {
		_ = debug.SetCrashOutput(f, debug.CrashOptions{})
		logger = slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: slog.LevelDebug})).
			With("pid", os.Getpid(), "version", version)
	}
	w.log = logger
	logger.Info("launch", "args", os.Args[1:], "temporary", temporary)
	opts := application.Options{
		Name:        "Local Eml",
		Description: "Private, local .eml archive and viewer",
		Icon:        web.AppIcon,
		Logger:      logger,
		LogLevel:    slog.LevelDebug,
		PanicHandler: func(d *application.PanicDetails) {
			logger.Error("panic", "err", d.Error, "stack", d.FullStackTrace)
		},
		ErrorHandler:   func(err error) { logger.Error("wails error", "err", err) },
		WarningHandler: func(msg string) { logger.Warn("wails warning", "msg", msg) },
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	}
	if !temporary {
		opts.SingleInstance = &application.SingleInstanceOptions{
			UniqueID: "dev.runfridge.local-eml",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				logger.Info("second launch; bringing the window forward")
				w.show()
			},
		}
	}
	w.app = application.New(opts)
	logger.Info("app created; this is the first instance")
	return w
}

// openWindowLog opens logs/app-window.log in the library folder, starting it
// afresh once it has grown large.
func openWindowLog() *os.File {
	p, err := paths.Resolve()
	if err != nil {
		return nil
	}
	dir := filepath.Dir(p.LogFile())
	if os.MkdirAll(dir, 0o700) != nil {
		return nil
	}
	file := filepath.Join(dir, "app-window.log")
	if info, err := os.Stat(file); err == nil && info.Size() > 1<<20 {
		_ = os.Remove(file)
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil
	}
	return f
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
	w.log.Info("window created", "url", redactURL(url))
	for name, ev := range map[string]events.WindowEventType{
		"window shown": events.Common.WindowShow, "window closing": events.Common.WindowClosing,
		"window page ready": events.Common.WindowRuntimeReady,
	} {
		win.OnWindowEvent(ev, func(*application.WindowEvent) { w.log.Info(name) })
	}
	// Make sure the window really is on screen once the app is up; a window
	// created before the event loop runs has been seen to stay hidden.
	w.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		w.log.Info("app started; showing the window")
		w.show()
	})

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

	err := w.app.Run()
	w.log.Info("app ended", "err", err)
	if err != nil {
		slog.Error("app window", "err", err)
		return 1
	}
	return 0
}

// quit closes the window from outside (the server is shutting down).
func (w *appWindow) quit() { w.app.Quit() }
