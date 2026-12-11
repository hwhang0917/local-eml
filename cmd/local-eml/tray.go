package main

import "strings"

// trayOptions wires the tray icon of app mode to the running server.
type trayOptions struct {
	temporary bool
	// kept reports whether a temporary session's mail is being kept, in
	// which case exiting loses nothing.
	kept func() bool
	// open opens another window onto the server.
	open func()
	// exit stops the server now, without waiting for the close grace.
	exit func()
}

// trayText holds the tray menu in the UI's languages. Keep them in step with
// web/src/locales.
type trayText struct{ tooltip, tooltipTemp, open, exit, confirmExit, cancel, confirmCloseAll, closeAll string }

var trayTexts = map[string]trayText{
	"en": {"Local Eml", "Local Eml (temporary session)", "Open Local Eml", "Exit",
		"This is a temporary session. Exiting deletes all of its mail.\n\nExit anyway?", "Cancel",
		"Closing this window also closes the other Local Eml windows and stops Local Eml.", "Close all"},
	"ko": {"Local Eml", "Local Eml (임시 세션)", "Local Eml 열기", "종료",
		"임시 세션입니다. 종료하면 이 세션의 메일이 모두 삭제됩니다.\n\n그래도 종료할까요?", "취소",
		"이 창을 닫으면 다른 Local Eml 창도 함께 닫히고 Local Eml이 종료됩니다.", "모두 닫기"},
	"ja": {"Local Eml", "Local Eml（一時セッション）", "Local Emlを開く", "終了",
		"一時セッションです。終了すると、このセッションのメールはすべて削除されます。\n\n終了しますか？", "キャンセル",
		"このウィンドウを閉じると、ほかのLocal Emlウィンドウも閉じ、Local Emlが終了します。", "すべて閉じる"},
	// Simplified Chinese; every Chinese system gets it until there is a
	// Traditional set to pick from (see trayTextFor).
	"zh": {"Local Eml", "Local Eml（临时会话）", "打开 Local Eml", "退出",
		"这是临时会话。退出会删除此会话中的所有邮件。\n\n仍要退出吗？", "取消",
		"关闭此窗口也会关闭其他 Local Eml 窗口，并停止 Local Eml。", "全部关闭"},
}

// trayTextFor picks the menu language from a locale such as "ko-KR" or
// "ja_JP.UTF-8", falling back to English. Chinese locales ("zh-CN", "zh_TW",
// "zh-Hans-CN") all map to "zh".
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

// losesMail reports whether exiting now throws mail away: a temporary session
// that is not being kept.
func (o trayOptions) losesMail() bool {
	return o.temporary && (o.kept == nil || !o.kept())
}
