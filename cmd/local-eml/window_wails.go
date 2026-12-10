//go:build wails

package main

import (
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"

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

// App mode in a window of its own (Wails v3) instead of one borrowed from
// Edge or Chrome. A borrowed window can't be told apart from the browser's
// other windows, so "is it open", "bring it forward" and "close it" were all
// guesses by window title. Its own window answers them properly, and a
// second launch is handed to the first by the single-instance lock.
//
// Built with -tags wails (the release builds are). The server is unchanged:
// the window loads it over HTTP like a browser would.

// windowEnv picks the window: "browser" forces a browser window, for a
// desktop where the app's own window misbehaves.
const windowEnv = "LOCAL_EML_WINDOW"

// appWindow is the app's own window, its tray icon, and the lock that keeps
// a second launch from opening another.
type appWindow struct {
	app       *application.App
	temporary bool
	log       *slog.Logger
	// kept reports whether a temporary session's mail is being kept.
	kept      func() bool
	confirmed atomic.Bool
	mu        sync.Mutex
	window    *application.WebviewWindow
}

// newAppWindow claims the single-instance lock. A second launch of a normal
// (not temporary) session never returns from here: Wails hands its launch to
// the first one, which brings its window forward, and exits.
//
// It returns nil when the app can't show a window of its own here, and the
// caller opens a browser window instead.
func newAppWindow(temporary bool) *appWindow {
	if strings.EqualFold(os.Getenv(windowEnv), "browser") {
		launchLog("%s=browser: using a browser window", windowEnv)
		return nil
	}
	if ok, why := windowAvailable(); !ok {
		launchLog("no app window (%s): using a browser window", why)
		return nil
	}
	w := &appWindow{temporary: temporary}
	// A double-click has no console, so everything the window does, and any
	// crash, goes to logs/app-window.log.
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if f := openWindowLog(); f != nil {
		_ = debug.SetCrashOutput(f, debug.CrashOptions{})
		logger = slog.New(slog.NewTextHandler(f, nil)).
			With("pid", os.Getpid(), "version", version)
	}
	w.log = logger
	logger.Info("launch", "args", os.Args[1:], "temporary", temporary)
	opts := application.Options{
		Name:        "Local Eml",
		Description: "Private, local .eml archive and viewer",
		Icon:        web.AppIcon,
		Logger:      logger,
		LogLevel:    slog.LevelInfo,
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
	menu.Add(text.exit).OnClick(func(*application.Context) { w.requestExit(text) })
	// The close button of a temporary session asks first: closing deletes
	// its mail.
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if w.losesMail() && !w.confirmed.Load() {
			e.Cancel()
			w.requestExit(text)
		}
	})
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

func (w *appWindow) setKept(kept func() bool) { w.kept = kept }

func (w *appWindow) losesMail() bool {
	return w.temporary && (w.kept == nil || !w.kept())
}

// requestExit quits, after asking when that throws a temporary session's
// mail away.
func (w *appWindow) requestExit(text trayText) {
	if !w.losesMail() {
		w.app.Quit()
		return
	}
	w.show()
	d := w.app.Dialog.Question().SetTitle(text.tooltipTemp).SetMessage(text.confirmExit)
	yes := d.AddButton(text.exit)
	yes.OnClick(func() {
		w.log.Info("temporary session: exit confirmed")
		w.confirmed.Store(true)
		w.app.Quit()
	})
	no := d.AddButton(text.cancel)
	d.SetDefaultButton(no)
	d.SetCancelButton(no)
	w.mu.Lock()
	win := w.window
	w.mu.Unlock()
	if win != nil {
		d.AttachToWindow(win)
	}
	d.Show()
}

// quit closes the window from outside (the server is shutting down).
func (w *appWindow) quit() {
	w.confirmed.Store(true)
	w.app.Quit()
}
