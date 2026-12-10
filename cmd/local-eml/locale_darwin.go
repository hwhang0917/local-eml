//go:build darwin

package main

import (
	"os/exec"
	"strings"
)

func userLocale() string {
	out, err := exec.Command("defaults", "read", "-g", "AppleLocale").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
