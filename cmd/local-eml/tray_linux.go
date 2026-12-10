//go:build linux

package main

import (
	"os"

	"github.com/godbus/dbus/v5"
)

// trayAvailable reports whether a desktop session bus is there to show a
// tray icon on (StatusNotifierItem). A server over SSH or in WSL has none.
func trayAvailable() bool {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" && os.Getenv("XDG_RUNTIME_DIR") == "" {
		return false
	}
	// SessionBus is shared: the tray library reuses this connection.
	_, err := dbus.SessionBus()
	return err == nil
}

func userLocale() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// trayIcon passes the PNG through: the Linux tray decodes it itself.
func trayIcon(png []byte) []byte { return png }

// confirmExit can't ask here: the tray library has no dialogs on Linux. The
// window's own "Leave site?" prompt still guards the close button.
func confirmExit(trayText) bool { return true }
