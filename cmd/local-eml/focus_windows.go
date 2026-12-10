//go:build windows

package main

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procIsIconic                 = user32.NewProc("IsIconic")
	procShowWindow               = user32.NewProc("ShowWindow")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	procKeybdEvent               = user32.NewProc("keybd_event")
	procPostMessageW             = user32.NewProc("PostMessageW")
)

// chromiumWindowClass is the class of every Chrome and Edge top-level window,
// --app windows included.
const chromiumWindowClass = "Chrome_WidgetWin_1"

const (
	swRestore      = 9
	wmClose        = 0x0010
	vkMenu         = 0x12 // Alt
	keyeventfKeyUp = 0x0002
)

// focusAppWindow brings an open Local Eml window to the front and reports
// whether there was one. Every page title starts with the app name, and the
// --app window shows the page title alone; a browser window whose current
// tab is Local Eml matches too, which is just as good.
func focusAppWindow() bool {
	var found uintptr
	chromiumWindows(func(hwnd uintptr, title string) bool {
		if !isAppTitle(title) {
			return true
		}
		found = hwnd
		launchLog("bringing forward window %q", title)
		return false
	})
	if found == 0 {
		return false
	}
	if min, _, _ := procIsIconic.Call(found); min != 0 {
		_, _, _ = procShowWindow.Call(found, swRestore)
	}
	if ok, _, _ := procSetForegroundWindow.Call(found); ok == 0 {
		// Windows refuses when it thinks this process isn't the one the
		// user is working with. A key press is input from this process, so
		// tapping Alt (which does nothing by itself) earns the right.
		_, _, _ = procKeybdEvent.Call(vkMenu, 0, 0, 0)
		_, _, _ = procKeybdEvent.Call(vkMenu, 0, keyeventfKeyUp, 0)
		_, _, _ = procSetForegroundWindow.Call(found)
	}
	return true
}

// closeWindowsTitled asks every browser window with exactly this title to
// close, the same as clicking its X.
func closeWindowsTitled(title string) {
	chromiumWindows(func(hwnd uintptr, got string) bool {
		if got == title {
			_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
		}
		return true
	})
}

// chromiumWindows calls fn with every visible Chrome or Edge window and its
// title, until fn returns false.
func chromiumWindows(fn func(hwnd uintptr, title string) bool) {
	cb := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
			return 1
		}
		if windowString(procGetClassNameW, hwnd) != chromiumWindowClass {
			return 1
		}
		if fn(hwnd, windowString(procGetWindowTextW, hwnd)) {
			return 1
		}
		return 0 // stop
	})
	_, _, _ = procEnumWindows.Call(cb, 0)
}

func windowString(proc *windows.LazyProc, hwnd uintptr) string {
	buf := make([]uint16, 512)
	n, _, _ := proc.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf[:n])
}

// allowForeground lets pid bring a window to the front. Windows only lets
// the process the user just started do that, and a double-click relaunches
// itself without a console, so the first copy hands the right on.
func allowForeground(pid int) {
	_, _, _ = procAllowSetForegroundWindow.Call(uintptr(pid))
}

func canFocusWindows() bool { return true }
