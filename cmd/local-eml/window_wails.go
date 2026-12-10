//go:build wails

package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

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
	asking    atomic.Bool
	// ack is sent to when the page says it is showing the close question.
	ack  chan struct{}
	text trayText

	mu     sync.Mutex
	window *application.WebviewWindow
	// origin is the server the windows show ("http://127.0.0.1:7878"); only
	// its pages may talk to the app.
	origin string
	// children are the extra windows opened from the first one.
	children map[uint]*application.WebviewWindow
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
	w := &appWindow{
		temporary: temporary,
		ack:       make(chan struct{}, 1),
		text:      trayTextFor(userLocale()),
		children:  map[uint]*application.WebviewWindow{},
	}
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
		RawMessageHandler: func(win application.Window, msg string, from *application.OriginInfo) {
			w.onMessage(win, msg, from)
		},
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
	w.mu.Lock()
	w.origin = originOf(url)
	w.mu.Unlock()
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

	text := w.text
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
	// Exit closes every window. It asks first only when that deletes a
	// temporary session's mail.
	menu.Add(text.exit).OnClick(func(*application.Context) {
		if w.losesMail() {
			w.askClose(closeTemporary)
			return
		}
		w.app.Quit()
	})
	// Closing the first window ends the app, so it asks first when that
	// deletes a temporary session's mail or takes other windows with it.
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if w.confirmed.Load() {
			return
		}
		if reason := w.closeReason(); reason != "" {
			e.Cancel()
			w.askClose(reason)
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

// Why closing the first window needs a yes.
const (
	closeTemporary = "temporary" // it deletes a temporary session's mail
	closeWindows   = "windows"   // it closes the other windows too
)

func (w *appWindow) closeReason() string {
	if w.losesMail() {
		return closeTemporary
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.children) > 0 {
		return closeWindows
	}
	return ""
}

// askClose asks before the app closes. The page in the first window shows
// the question in the app's own style and answers "close-confirmed". A page
// that can't (the sign-in page, or an older server's pages) doesn't
// acknowledge, and the system's plain dialog asks instead.
func (w *appWindow) askClose(reason string) {
	if !w.asking.CompareAndSwap(false, true) {
		w.show()
		return
	}
	go func() {
		defer w.asking.Store(false)
		w.show()
		select {
		case <-w.ack:
		default:
		}
		w.mu.Lock()
		win, n := w.window, len(w.children)
		w.mu.Unlock()
		if win != nil {
			tell(win, map[string]any{"type": "confirm-close", "reason": reason, "windows": n})
		}
		select {
		case <-w.ack:
		case <-time.After(1500 * time.Millisecond):
			w.log.Info("the page did not take the close question; using the system dialog")
			application.InvokeSync(func() { w.askCloseNative(reason) })
		}
	}()
}

func (w *appWindow) askCloseNative(reason string) {
	title, msg, yesText := w.text.tooltipTemp, w.text.confirmExit, w.text.exit
	if reason == closeWindows {
		title, msg, yesText = w.text.tooltip, w.text.confirmCloseAll, w.text.closeAll
	}
	d := w.app.Dialog.Question().SetTitle(title).SetMessage(msg)
	yes := d.AddButton(yesText)
	yes.OnClick(w.closeConfirmed)
	no := d.AddButton(w.text.cancel)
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

func (w *appWindow) closeConfirmed() {
	w.log.Info("close confirmed")
	w.confirmed.Store(true)
	w.app.Quit()
}

// tell sends the page in win a message: a "local-eml:host" event (see
// web/src/lib/host.ts).
func tell(win application.Window, msg map[string]any) {
	b, err := json.Marshal(msg)
	if err != nil {
		return
	}
	win.ExecJS(`window.dispatchEvent(new CustomEvent("local-eml:host",{detail:` + string(b) + `}))`)
}

// originOf returns the scheme and host of a URL, or "".
func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// onMessage handles what a page posts to the app: "local-eml:<verb>
// <argument>". Only the server's own pages are listened to.
func (w *appWindow) onMessage(win application.Window, msg string, from *application.OriginInfo) {
	verb, arg, _ := strings.Cut(msg, " ")
	if !strings.HasPrefix(verb, "local-eml:") {
		return
	}
	w.mu.Lock()
	origin, main := w.origin, w.window
	w.mu.Unlock()
	if from == nil || origin == "" || originOf(from.Origin) != origin {
		return
	}
	isMain := main != nil && win.ID() == main.ID()
	switch verb {
	case "local-eml:hello":
		tell(win, map[string]any{"type": "hello", "main": isMain})
	case "local-eml:open":
		// A new-tab link. The server's own pages get another app window;
		// anything else belongs in the browser.
		u, err := url.Parse(arg)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return
		}
		if originOf(arg) == origin {
			w.openChild(arg)
		} else {
			openDefault(arg)
		}
	case "local-eml:title":
		if arg = strings.TrimSpace(arg); arg != "" && len(arg) <= 300 {
			win.SetTitle(arg)
		}
	case "local-eml:ack":
		select {
		case w.ack <- struct{}{}:
		default:
		}
	case "local-eml:close-confirmed":
		if isMain {
			w.closeConfirmed()
		}
	}
}

// openChild opens another window on a page of the server.
func (w *appWindow) openChild(url string) {
	win := w.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Local Eml",
		Width:     1100,
		Height:    800,
		MinWidth:  640,
		MinHeight: 480,
		URL:       url,
	})
	id := win.ID()
	w.mu.Lock()
	w.children[id] = win
	n := len(w.children)
	w.mu.Unlock()
	w.log.Info("window opened from a link", "windows", n+1)
	win.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		w.mu.Lock()
		delete(w.children, id)
		w.mu.Unlock()
	})
	win.Show()
	win.Focus()
}

// quit closes the window from outside (the server is shutting down).
func (w *appWindow) quit() {
	w.confirmed.Store(true)
	w.app.Quit()
}
