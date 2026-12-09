//go:build !windows && !linux

package main

// focusAppWindow can't find another app's window here without asking for
// macOS Automation access, so a second launch opens a new window.
func focusAppWindow() bool { return false }
