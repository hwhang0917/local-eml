//go:build linux

package main

import (
	"io"
	"log"
	"os"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// focusAppWindow brings an open Local Eml window to the front and reports
// whether there was one. It asks the window manager over X11, which covers
// X sessions and browsers running under XWayland. A browser drawing straight
// to Wayland can't be seen or raised by another program, so there it reports
// false and the caller opens a new window.
func focusAppWindow() bool {
	if os.Getenv("DISPLAY") == "" {
		return false
	}
	// The library reports a missing .Xauthority on stderr and carries on;
	// that is normal under XWayland and of no use to the user.
	xgb.Logger = log.New(io.Discard, "", 0)
	conn, err := xgb.NewConn()
	if err != nil {
		return false
	}
	defer conn.Close()
	root := xproto.Setup(conn).DefaultScreen(conn).Root

	atom := func(name string) xproto.Atom {
		r, err := xproto.InternAtom(conn, true, uint16(len(name)), name).Reply()
		if err != nil {
			return 0
		}
		return r.Atom
	}
	clientList, active := atom("_NET_CLIENT_LIST"), atom("_NET_ACTIVE_WINDOW")
	netName, utf8 := atom("_NET_WM_NAME"), atom("UTF8_STRING")
	if clientList == 0 || active == 0 {
		return false // no window manager that takes such requests
	}

	list, err := xproto.GetProperty(conn, false, root, clientList, xproto.AtomWindow, 0, 4096).Reply()
	if err != nil || list.Format != 32 {
		return false
	}
	for i := 0; i+4 <= len(list.Value); i += 4 {
		win := xproto.Window(xgb.Get32(list.Value[i:]))
		if !isAppTitle(x11Title(conn, win, netName, utf8)) {
			continue
		}
		// Source 2 marks the request as coming from the user (a pager), so
		// the window manager's focus-stealing guard lets it through.
		ev := xproto.ClientMessageEvent{
			Format: 32,
			Window: win,
			Type:   active,
			Data:   xproto.ClientMessageDataUnionData32New([]uint32{2, xproto.TimeCurrentTime, 0, 0, 0}),
		}
		err := xproto.SendEventChecked(conn, false, root,
			xproto.EventMaskSubstructureNotify|xproto.EventMaskSubstructureRedirect, string(ev.Bytes())).Check()
		return err == nil
	}
	return false
}

func x11Title(conn *xgb.Conn, win xproto.Window, netName, utf8 xproto.Atom) string {
	if netName != 0 && utf8 != 0 {
		if r, err := xproto.GetProperty(conn, false, win, netName, utf8, 0, 1024).Reply(); err == nil && len(r.Value) > 0 {
			return string(r.Value)
		}
	}
	r, err := xproto.GetProperty(conn, false, win, xproto.AtomWmName, xproto.AtomString, 0, 1024).Reply()
	if err != nil {
		return ""
	}
	return string(r.Value)
}

// canFocusWindows reports whether there is an X display to look for windows
// on at all.
func canFocusWindows() bool { return os.Getenv("DISPLAY") != "" }
