//go:build wails && !linux && !windows

package main

// windowAvailable is always true on macOS: WKWebView is part of the system.
func windowAvailable() (ok bool, why string) { return true, "" }
