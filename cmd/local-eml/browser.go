package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/hwhang0917/local-eml/internal/netguard"
	"github.com/hwhang0917/local-eml/internal/paths"
	"github.com/hwhang0917/local-eml/internal/server"
)

// probeExisting reports whether a local-eml server already answers on port —
// app mode reuses it instead of racing a second instance onto the same DB.
// Any other program on the port, even one with its own /healthz, is not one.
func probeExisting(port int) bool {
	_, ok := probeHealth(port)
	return ok
}

// probeHealth asks the server on port who it is. windows is how many
// browsers have the app open there; servers before that field report none.
func probeHealth(port int) (windows int, ok bool) {
	c := netguard.LoopbackClient(time.Second)
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", port))
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, false
	}
	var h struct {
		Status, App, Version string
		Windows              int
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&h) != nil || h.Status != "ok" {
		return 0, false
	}
	// Versions before the app field reported only status and version.
	return h.Windows, h.App == server.HealthApp || (h.App == "" && h.Version != "")
}

// showExisting puts the server on port in front of the user: the Local Eml
// window that is already open when one can be found, else a new window.
func showExisting(port int) {
	// Not tied to the server's count of open windows: a window on the
	// sign-in page holds no stream, and an older server reports no count.
	focusOrOpen(func() { openWindow(existingServerURL(port)) })
}

// findExisting returns the port of a running local-eml server, or 0 when
// none answers. The port this library's server wrote down comes first, since
// it may be any port; then the range serve falls back through, which also
// finds a server on another library, such as a service inside WSL.
// libraryServer returns the port of the server running on this library (the
// one that holds its lock and wrote its port down) when it answers as
// local-eml, else 0. Unlike findExisting it ignores servers on other
// libraries, such as a service inside WSL.
func libraryServer() int {
	p, err := paths.Resolve()
	if err != nil {
		return 0
	}
	if port := recordedPort(p); port != 0 && probeExisting(port) {
		return port
	}
	return 0
}

func findExisting() int {
	if port := libraryServer(); port != 0 {
		return port
	}
	for port := defaultPort; port < defaultPort+portAttempts; port++ {
		if probeExisting(port) {
			return port
		}
	}
	return 0
}

// openWindow opens url in a chromeless --app window when a chromium-family
// browser is around, else falls back to the default browser.
func openWindow(url string) {
	if bin := chromiumBin(); bin != "" {
		err := exec.Command(bin, "--app="+url).Start()
		if err == nil {
			launchLog("opened an app window with %s", bin)
			return
		}
		launchLog("could not start %s: %v", bin, err)
	}
	launchLog("opening the default browser")
	openDefault(url)
}

func chromiumBin() string {
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		// An unset variable would leave a relative path, which Stat resolves
		// against the current folder: whatever msedge.exe happens to sit
		// there would be run.
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			if dir := os.Getenv(env); filepath.IsAbs(dir) {
				candidates = append(candidates, filepath.Join(dir, `Microsoft\Edge\Application\msedge.exe`))
			}
		}
		candidates = append(candidates, "msedge", "chrome")
	case "darwin":
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		}
	default:
		candidates = []string{"google-chrome", "chromium", "chromium-browser", "brave-browser", "microsoft-edge"}
	}
	for _, c := range candidates {
		if strings.ContainsAny(c, `/\`) {
			if _, err := os.Stat(c); err == nil {
				return c
			}
			continue
		}
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}

func openDefault(url string) {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}
