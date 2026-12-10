//go:build wails && linux

package main

import (
	"os"

	"github.com/ebitengine/purego"
	"github.com/godbus/dbus/v5"
)

// windowAvailable reports whether the app can show a window of its own: a
// desktop to draw on, the session bus that the single-instance check and the
// tray icon use, and GTK 4 with WebKitGTK 6.0. Without any of them (a server
// over SSH, an older distribution) app mode opens a browser window instead.
func windowAvailable() (ok bool, why string) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return false, "no display"
	}
	if _, err := dbus.SessionBus(); err != nil {
		return false, "no session bus: " + err.Error()
	}
	for _, lib := range []string{"libgtk-4.so.1", "libwebkitgtk-6.0.so.4"} {
		if _, err := purego.Dlopen(lib, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			return false, lib + " is not installed"
		}
	}
	return true, ""
}
