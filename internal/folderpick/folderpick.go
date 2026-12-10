// Package folderpick opens the operating system's own "choose a folder"
// window for the local user, and returns the full path they picked.
//
// A browser can't do this: its folder picker hands the page the files, never
// the path, and Local Eml's server needs a path it can write backups to. The
// server runs on the same computer as the person, so it asks the desktop:
// PowerShell's FolderBrowserDialog on Windows (and from WSL, where the person
// sits at Windows), AppleScript's choose folder on macOS, and zenity or
// kdialog on a Linux desktop. Nothing here needs CGO.
package folderpick

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"unicode/utf16"
)

// ErrCancelled is returned when the person closes the window without picking.
var ErrCancelled = errors.New("no folder chosen")

// ErrUnavailable is returned when this computer has no way to show the window.
var ErrUnavailable = errors.New("no folder picker on this computer")

// picker is one way to show the window: the command to run and how to turn
// its output into a path.
type picker struct {
	name string
	args []string
	// post turns trimmed stdout into a path (WSL turns C:\ into /mnt/c/).
	post func(ctx context.Context, out string) (string, error)
}

// Available reports whether Pick can show a window here. interactive is
// whether the server runs in the person's own session; a Windows service
// runs in session 0, where nobody would ever see the window.
func Available(interactive bool) bool {
	_, ok := find(interactive, "", "")
	return ok
}

// Pick shows the window, starting at start when it is a folder, and blocks
// until the person picks a folder or closes it.
func Pick(ctx context.Context, interactive bool, title, start string) (string, error) {
	p, ok := find(interactive, title, start)
	if !ok {
		return "", ErrUnavailable
	}
	cmd := exec.CommandContext(ctx, p.name, p.args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	path := strings.TrimRight(out.String(), "\r\n")
	path = strings.TrimSpace(path)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil || path == "" {
		var ee *exec.ExitError
		// zenity, kdialog and osascript all exit 1 on Cancel.
		if path == "" && (err == nil || errors.As(err, &ee)) {
			return "", ErrCancelled
		}
		return "", errors.New(strings.TrimSpace(errb.String() + " " + err.Error()))
	}
	if p.post != nil {
		return p.post(ctx, path)
	}
	return path, nil
}

func find(interactive bool, title, start string) (picker, bool) {
	switch runtime.GOOS {
	case "windows":
		if !interactive {
			return picker{}, false
		}
		ps, err := exec.LookPath("powershell.exe")
		if err != nil {
			return picker{}, false
		}
		return picker{name: ps, args: psArgs(title, start)}, true
	case "darwin":
		osa, err := exec.LookPath("osascript")
		if err != nil {
			return picker{}, false
		}
		script := `POSIX path of (choose folder with prompt ` + appleString(title)
		if isDir(start) {
			script += ` default location (POSIX file ` + appleString(start) + `)`
		}
		script += `)`
		return picker{name: osa, args: []string{"-e", script}, post: func(_ context.Context, out string) (string, error) {
			if len(out) > 1 {
				out = strings.TrimSuffix(out, "/")
			}
			return out, nil
		}}, true
	case "linux":
		// WSL first: the person is at the Windows desktop, even when the
		// server runs under systemd with no display of its own.
		if isWSL() {
			if ps := wslPowerShell(); ps != "" {
				winStart := ""
				if isDir(start) {
					if out, err := exec.Command("wslpath", "-w", start).Output(); err == nil {
						winStart = strings.TrimSpace(string(out))
					}
				}
				return picker{name: ps, args: psArgs(title, winStart), post: wslToLinux}, true
			}
		}
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return picker{}, false
		}
		if z, err := exec.LookPath("zenity"); err == nil {
			args := []string{"--file-selection", "--directory", "--title=" + title}
			if isDir(start) {
				args = append(args, "--filename="+strings.TrimSuffix(start, "/")+"/")
			}
			return picker{name: z, args: args}, true
		}
		if k, err := exec.LookPath("kdialog"); err == nil {
			s := start
			if !isDir(s) {
				s = "."
			}
			return picker{name: k, args: []string{"--title", title, "--getexistingdirectory", s}}, true
		}
	}
	return picker{}, false
}

// psArgs runs a FolderBrowserDialog owned by an invisible topmost form, so
// the window comes up in front of the browser rather than behind it. The
// script goes in as -EncodedCommand, so no path or title needs quoting for a
// shell, and the path comes back as UTF-8.
func psArgs(title, start string) []string {
	script := `Add-Type -AssemblyName System.Windows.Forms
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$f = New-Object System.Windows.Forms.FolderBrowserDialog
$f.Description = ` + psString(title) + `
$f.ShowNewFolderButton = $true
$start = ` + psString(start) + `
if ($start -and (Test-Path -LiteralPath $start -PathType Container)) { $f.SelectedPath = $start }
$owner = New-Object System.Windows.Forms.Form -Property @{ TopMost = $true; ShowInTaskbar = $false }
if ($f.ShowDialog($owner) -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::Out.Write($f.SelectedPath) }
$owner.Dispose()`
	u := utf16.Encode([]rune(script))
	b := make([]byte, len(u)*2)
	for i, c := range u {
		b[2*i], b[2*i+1] = byte(c), byte(c>>8)
	}
	return []string{"-NoProfile", "-NonInteractive", "-STA", "-EncodedCommand", base64.StdEncoding.EncodeToString(b)}
}

// psString quotes s as a PowerShell single-quoted string.
func psString(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// appleString quotes s as an AppleScript string.
func appleString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func isDir(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func isWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	b, err := os.ReadFile("/proc/sys/kernel/osrelease")
	return err == nil && strings.Contains(strings.ToLower(string(b)), "microsoft")
}

// wslPowerShell finds powershell.exe. A systemd service in WSL often lacks
// the Windows folders in PATH, so the usual place is tried too.
func wslPowerShell() string {
	if p, err := exec.LookPath("powershell.exe"); err == nil {
		return p
	}
	const usual = "/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe"
	if _, err := os.Stat(usual); err == nil {
		return usual
	}
	return ""
}

// wslToLinux turns the Windows path PowerShell printed into the WSL one the
// server can write to, such as E:\Mail Backup into /mnt/e/Mail Backup.
func wslToLinux(ctx context.Context, win string) (string, error) {
	out, err := exec.CommandContext(ctx, "wslpath", "-u", win).Output()
	if err != nil {
		return "", errors.New("can't use " + win + " from WSL: " + err.Error())
	}
	return strings.TrimSpace(string(out)), nil
}
