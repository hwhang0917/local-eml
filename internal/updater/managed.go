package updater

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Manager names the package manager that installed a binary. A managed copy
// must not replace itself: the manager records which version it installed, so
// an in-place swap would leave it reporting the wrong version and fighting the
// next upgrade. System packages also live in a root-owned folder the running
// user can't write to anyway.
type Manager string

const (
	NotManaged Manager = ""
	Winget     Manager = "winget"
	Scoop      Manager = "scoop"
	Homebrew   Manager = "homebrew"
	// System is a .deb, .rpm or AUR package, which puts the binary in /usr/bin.
	System Manager = "system"
)

// wingetDirs are the folders winget installs portable packages into (per-user
// and machine-wide) and the folder of command aliases it puts on PATH. Matched
// case-insensitively anywhere in the path, since the drive and user vary.
var wingetDirs = []string{"/winget/packages/", "/winget/links/"}

var (
	// <prefix>/Cellar/local-eml/<version>/bin/local-eml
	brewCellar = regexp.MustCompile(`^(.*)/Cellar/local-eml/[^/]+/bin/local-eml$`)
	// <scoop root>/apps/local-eml/<version or current>/local-eml.exe
	scoopApp = regexp.MustCompile(`(?i)^(.*[\\/]apps[\\/]local-eml[\\/])[^\\/]+([\\/]local-eml\.exe)$`)
)

// ManagedBy reports which package manager installed the binary at path, or
// NotManaged for a plain download or a copy our own install scripts put there.
func ManagedBy(path string) Manager {
	slash := strings.ReplaceAll(path, `\`, "/")
	lower := strings.ToLower(slash)
	for _, d := range wingetDirs {
		if strings.Contains(lower, d) {
			return Winget
		}
	}
	if strings.Contains(lower, "/scoop/apps/local-eml/") {
		return Scoop
	}
	// Scoop can live anywhere when the user sets $SCOOP.
	if root := os.Getenv("SCOOP"); root != "" {
		r := strings.TrimSuffix(strings.ToLower(strings.ReplaceAll(root, `\`, "/")), "/")
		if strings.HasPrefix(lower, r+"/apps/local-eml/") {
			return Scoop
		}
	}
	if strings.Contains(slash, "/Cellar/local-eml/") || strings.HasSuffix(slash, "/opt/local-eml/bin/local-eml") {
		return Homebrew
	}
	if slash == "/usr/bin/local-eml" {
		return System
	}
	return NotManaged
}

// UpgradeHint is the command that updates a copy installed by m.
func UpgradeHint(m Manager) string {
	switch m {
	case Winget:
		return "This copy was installed with winget. Update it with `winget upgrade hwhang0917.LocalEml`."
	case Scoop:
		return "This copy was installed with Scoop. Update it with `scoop update local-eml`."
	case Homebrew:
		return "This copy was installed with Homebrew. Update it with `brew upgrade local-eml`."
	case System:
		return "This copy was installed by your system's package manager. Update it the same way you installed it (apt, dnf or your AUR helper)."
	}
	return ""
}

// StableExecutable maps a binary path that changes with every upgrade to one
// that doesn't, so a background service or an AI agent's config that points
// at it keeps working after `brew upgrade` or `scoop update`. Homebrew keeps
// each version in its own Cellar folder and points <prefix>/opt/local-eml at
// the current one; Scoop does the same with apps/local-eml/current. Any other
// path is returned unchanged.
func StableExecutable(path string) string {
	if m := brewCellar.FindStringSubmatch(path); m != nil {
		return m[1] + "/opt/local-eml/bin/local-eml"
	}
	if ManagedBy(path) == Scoop {
		if m := scoopApp.FindStringSubmatch(path); m != nil {
			sep := m[2][:1]
			return m[1] + "current" + sep + "local-eml.exe"
		}
	}
	return path
}

// StableSelf is StableExecutable for the running binary. A path that no
// package manager versions comes back as os.Executable gave it.
func StableSelf() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		if stable := StableExecutable(resolved); stable != resolved {
			return stable, nil
		}
	}
	return StableExecutable(exe), nil
}
