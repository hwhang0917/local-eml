//go:build linux

package main

import (
	"io"
	"log"
	"os"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// The window manager is asked over X11, which covers X sessions and browsers
// running under XWayland. A browser drawing straight to Wayland can't be
// seen, raised or closed by another program.

// canFocusWindows reports whether there is an X display to look for windows
// on at all.
func canFocusWindows() bool { return os.Getenv("DISPLAY") != "" }

// focusAppWindow brings an open Local Eml window to the front and reports
// whether there was one. Where it can't see the window it reports false and
// the caller opens a new one.
func focusAppWindow() bool {
	done := false
	x11Windows(func(x *x11, win xproto.Window, title string) bool {
		if !isAppTitle(title) {
			return true
		}
		// Source 2 marks the request as coming from the user (a pager), so
		// the window manager's focus-stealing guard lets it through.
		launchLog("bringing forward window %q", title)
		done = x.ask(win, "_NET_ACTIVE_WINDOW", 2, xproto.TimeCurrentTime)
		return false
	})
	return done
}

// closeWindowsTitled asks every window with exactly this title to close.
func closeWindowsTitled(title string) {
	x11Windows(func(x *x11, win xproto.Window, got string) bool {
		if got == title {
			x.ask(win, "_NET_CLOSE_WINDOW", xproto.TimeCurrentTime, 2)
		}
		return true
	})
}

type x11 struct {
	conn *xgb.Conn
	root xproto.Window
}

func (x *x11) atom(name string) xproto.Atom {
	r, err := xproto.InternAtom(x.conn, true, uint16(len(name)), name).Reply()
	if err != nil {
		return 0
	}
	return r.Atom
}

// ask sends the window manager a request about win (EWMH client message).
func (x *x11) ask(win xproto.Window, request string, d0, d1 uint32) bool {
	typ := x.atom(request)
	if typ == 0 {
		return false
	}
	ev := xproto.ClientMessageEvent{
		Format: 32,
		Window: win,
		Type:   typ,
		Data:   xproto.ClientMessageDataUnionData32New([]uint32{d0, d1, 0, 0, 0}),
	}
	return xproto.SendEventChecked(x.conn, false, x.root,
		xproto.EventMaskSubstructureNotify|xproto.EventMaskSubstructureRedirect, string(ev.Bytes())).Check() == nil
}

// x11Windows calls fn with every window the window manager manages and its
// title, until fn returns false.
func x11Windows(fn func(x *x11, win xproto.Window, title string) bool) {
	if !canFocusWindows() {
		return
	}
	// The library reports a missing .Xauthority on stderr and carries on;
	// that is normal under XWayland and of no use to the user.
	xgb.Logger = log.New(io.Discard, "", 0)
	conn, err := xgb.NewConn()
	if err != nil {
		return
	}
	defer conn.Close()
	x := &x11{conn: conn, root: xproto.Setup(conn).DefaultScreen(conn).Root}

	clientList := x.atom("_NET_CLIENT_LIST")
	if clientList == 0 {
		return // no window manager that keeps such a list
	}
	netName, utf8 := x.atom("_NET_WM_NAME"), x.atom("UTF8_STRING")
	list, err := xproto.GetProperty(conn, false, x.root, clientList, xproto.AtomWindow, 0, 4096).Reply()
	if err != nil || list.Format != 32 {
		return
	}
	for i := 0; i+4 <= len(list.Value); i += 4 {
		win := xproto.Window(xgb.Get32(list.Value[i:]))
		if !fn(x, win, x11Title(conn, win, netName, utf8)) {
			return
		}
	}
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
