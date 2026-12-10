package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hwhang0917/local-eml/internal/paths"
)

// appTitle is how every page title of the UI starts (web/src/lib/app.ts).
const appTitle = "Local Eml"

// isAppTitle reports whether a window title is a Local Eml page: the app
// name alone or "Local Eml | <page>" (a browser may add its own suffix after
// the page). Anything looser also matches windows that merely mention the
// app, such as "Local Eml - <some other site>" or a folder of that name, and
// the launcher would bring that forward instead of opening the app.
func isAppTitle(title string) bool {
	return title == appTitle || strings.HasPrefix(title, appTitle+" | ")
}

// launchLog notes what a launch did with the window, in the library's log
// folder. A double-click has no console, so this is the only trace of why
// no window appeared. Best effort.
func launchLog(format string, args ...any) {
	p, err := paths.Resolve()
	if err != nil {
		return
	}
	file := filepath.Join(filepath.Dir(p.LogFile()), "launcher.log")
	if info, err := os.Stat(file); err == nil && info.Size() > 256<<10 {
		_ = os.Remove(file)
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s pid=%d v%s %s\n", time.Now().Format(time.RFC3339), os.Getpid(), version, fmt.Sprintf(format, args...))
}
