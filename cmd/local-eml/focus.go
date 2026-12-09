package main

import "strings"

// appTitle is how every page title of the UI starts (web/src/lib/app.ts).
const appTitle = "Local Eml"

// isAppTitle reports whether a window title is a Local Eml page: the app
// name alone or "Local Eml | <page>", possibly with a browser's suffix.
func isAppTitle(title string) bool {
	if !strings.HasPrefix(title, appTitle) {
		return false
	}
	rest := title[len(appTitle):]
	return rest == "" || strings.HasPrefix(rest, " | ") || strings.HasPrefix(rest, " - ") || strings.HasPrefix(rest, " — ")
}
