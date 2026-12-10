//go:build !windows && !linux

package main

// focusAppWindow can't find another app's window here without asking for
// macOS Automation access, so a second launch opens a new window.
func focusAppWindow() bool { return false }

// canFocusWindows is false: there is no point waiting for a window that
// can't be found.
func canFocusWindows() bool { return false }

// closeWindowsTitled does nothing: there is no tray menu to exit from here.
func closeWindowsTitled(string) {}
