//go:build !wails

package main

// appWindow is the app's own window in builds with -tags wails (a spike).
// Without the tag there is none, and app mode opens a browser window.
type appWindow struct{}

func newAppWindow(bool) *appWindow     { return nil }
func (*appWindow) run(string) int      { return 0 }
func (*appWindow) quit()               {}
func (*appWindow) setKept(func() bool) {}
