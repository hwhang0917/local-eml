//go:build windows

package main

import (
	"encoding/binary"

	"golang.org/x/sys/windows"
)

func trayAvailable() bool { return true }

func userLocale() string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(langs) == 0 {
		return ""
	}
	return langs[0]
}

// trayIcon wraps a PNG in a one-image .ico, which is what the Windows tray
// loads. Windows reads PNG-compressed icon images since Vista.
func trayIcon(png []byte) []byte {
	if len(png) == 0 {
		return nil
	}
	const headerSize = 6 + 16
	ico := make([]byte, headerSize, headerSize+len(png))
	binary.LittleEndian.PutUint16(ico[2:], 1) // type: icon
	binary.LittleEndian.PutUint16(ico[4:], 1) // one image
	// Width and height 0 mean "read them from the image"; 64px is stated so
	// the shell picks a good size without decoding first.
	ico[6], ico[7] = 64, 64
	binary.LittleEndian.PutUint16(ico[10:], 1)  // planes
	binary.LittleEndian.PutUint16(ico[12:], 32) // bits per pixel
	binary.LittleEndian.PutUint32(ico[14:], uint32(len(png)))
	binary.LittleEndian.PutUint32(ico[18:], headerSize)
	return append(ico, png...)
}

// confirmExit asks before a temporary session is thrown away.
func confirmExit(text trayText) bool {
	const (
		mbYesNo         = 0x00000004
		mbIconWarning   = 0x00000030
		mbDefButton2    = 0x00000100
		mbSetForeground = 0x00010000
		mbTopmost       = 0x00040000
		idYes           = 6
	)
	msg, err1 := windows.UTF16PtrFromString(text.confirmExit)
	title, err2 := windows.UTF16PtrFromString(text.tooltipTemp)
	if err1 != nil || err2 != nil {
		return true
	}
	ret, _ := windows.MessageBox(0, msg, title, mbYesNo|mbIconWarning|mbDefButton2|mbSetForeground|mbTopmost)
	return ret == idYes
}
