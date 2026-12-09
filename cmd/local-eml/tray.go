package main

import "strings"

// trayOptions wires the tray icon of app mode to the running server.
type trayOptions struct {
	temporary bool
	// open opens another window onto the server.
	open func()
	// exit stops the server now, without waiting for the close grace.
	exit func()
}

// trayText holds the tray menu in the UI's languages. Keep the three in step
// with web/src/locales.
type trayText struct{ tooltip, tooltipTemp, open, exit string }

var trayTexts = map[string]trayText{
	"en": {"Local Eml", "Local Eml (temporary session)", "Open Local Eml", "Exit"},
	"ko": {"Local Eml", "Local Eml (임시 세션)", "Local Eml 열기", "종료"},
	"ja": {"Local Eml", "Local Eml（一時セッション）", "Local Emlを開く", "終了"},
}

// trayTextFor picks the menu language from a locale such as "ko-KR" or
// "ja_JP.UTF-8", falling back to English.
func trayTextFor(locale string) trayText {
	lang := strings.ToLower(locale)
	if i := strings.IndexAny(lang, "-_."); i >= 0 {
		lang = lang[:i]
	}
	if t, ok := trayTexts[lang]; ok {
		return t
	}
	return trayTexts["en"]
}
