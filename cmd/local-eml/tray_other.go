//go:build !windows && !linux

package main

// startTray does nothing here. On macOS the tray library needs cgo, and the
// release builds are pure Go; closing the window still stops the server
// after closeGrace.
func startTray(trayOptions) (stop func()) { return func() {} }
