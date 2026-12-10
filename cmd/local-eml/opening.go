package main

import (
	"os"
	"path/filepath"
	"time"

	"github.com/hwhang0917/local-eml/internal/paths"
)

// A browser window takes a moment to appear after it is started. A second
// launch inside that moment (a double double-click) finds no window to bring
// forward yet and would open another. So whoever opens a window leaves a
// stamp first, and a launch that finds a fresh stamp waits for that window
// instead.

// openSettle is how long a just-started window may take to show up.
const openSettle = 10 * time.Second

func openingStamp() string {
	if p, err := paths.Resolve(); err == nil {
		if _, err := os.Stat(p.Base); err == nil {
			return filepath.Join(p.Base, "window-opening")
		}
	}
	return filepath.Join(os.TempDir(), "local-eml-window-opening")
}

// claimOpening leaves the stamp and reports whether this launch is the one
// to open a window. When another launch left a fresh one, it reports how
// much longer that launch's window may take.
func claimOpening(stamp string, now time.Time) (mine bool, wait time.Duration) {
	for range 2 {
		f, err := os.OpenFile(stamp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			f.Close()
			return true, 0
		}
		info, err := os.Stat(stamp)
		if err != nil {
			continue // it went away between the two calls; try again
		}
		if age := now.Sub(info.ModTime()); age >= 0 && age < openSettle {
			return false, openSettle - age
		}
		_ = os.Remove(stamp) // left over from an earlier launch
	}
	// The stamp can't be written (a read-only folder): just open.
	return true, 0
}

// focusOrOpen brings the open Local Eml window forward, waiting for one that
// another launch is opening right now, and only opens a window itself when
// there is none.
func focusOrOpen(open func()) {
	if !canFocusWindows() {
		open()
		return
	}
	focusOrOpenWith(openingStamp(), focusAppWindow, open)
}

func focusOrOpenWith(stamp string, focus func() bool, open func()) {
	if focus() {
		return
	}
	mine, wait := claimOpening(stamp, time.Now())
	if !mine {
		launchLog("another launch is opening a window; waiting up to %s for it", wait.Round(time.Second))
		deadline := time.Now().Add(wait)
		for time.Now().Before(deadline) {
			time.Sleep(200 * time.Millisecond)
			if focus() {
				return
			}
		}
		// That window never came (the browser failed, or it can't be seen
		// from here, as on macOS): open one after all.
		_ = os.Remove(stamp)
		_, _ = claimOpening(stamp, time.Now())
	}
	open()
}
