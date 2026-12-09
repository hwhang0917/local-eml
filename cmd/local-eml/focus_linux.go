//go:build linux

package main

import (
	"bufio"
	"bytes"
	"os/exec"
	"strings"
)

// focusAppWindow brings an open Local Eml window to the front through wmctrl
// when it is installed (X11 and XWayland windows). Without it, or on a
// Wayland compositor that forbids raising windows, it reports false and the
// caller opens a new window instead.
func focusAppWindow() bool {
	bin, err := exec.LookPath("wmctrl")
	if err != nil {
		return false
	}
	out, err := exec.Command(bin, "-l").Output()
	if err != nil {
		return false
	}
	// Each line: <id> <desktop> <host> <title...>
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 4 {
			continue
		}
		if title := strings.Join(f[3:], " "); isAppTitle(title) {
			return exec.Command(bin, "-i", "-a", f[0]).Run() == nil
		}
	}
	return false
}
