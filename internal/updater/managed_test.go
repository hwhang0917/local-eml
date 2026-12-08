package updater

import "testing"

func TestManagedBy(t *testing.T) {
	t.Setenv("SCOOP", `D:\tools\scoop-root`)
	for _, tc := range []struct {
		path string
		want Manager
	}{
		// winget portable packages, per-user and machine-wide scope.
		{`C:\Users\me\AppData\Local\Microsoft\WinGet\Packages\hwhang0917.LocalEml_Microsoft.Winget.Source_8wekyb3d8bbwe\local-eml.exe`, Winget},
		{`C:\Program Files\WinGet\Packages\hwhang0917.LocalEml_Microsoft.Winget.Source_8wekyb3d8bbwe\local-eml.exe`, Winget},
		// The command alias winget puts on PATH, when not resolved to its target.
		{`C:\Users\me\AppData\Local\Microsoft\WinGet\Links\local-eml.exe`, Winget},
		{`c:/users/me/appdata/local/microsoft/winget/packages/x/local-eml.exe`, Winget},
		// Scoop, default root and a custom $SCOOP.
		{`C:\Users\me\scoop\apps\local-eml\0.19.0\local-eml.exe`, Scoop},
		{`C:\Users\me\scoop\apps\local-eml\current\local-eml.exe`, Scoop},
		{`D:\tools\scoop-root\apps\local-eml\current\local-eml.exe`, Scoop},
		// Homebrew on Apple silicon, Intel and Linux.
		{`/opt/homebrew/Cellar/local-eml/0.19.0/bin/local-eml`, Homebrew},
		{`/usr/local/Cellar/local-eml/0.19.0/bin/local-eml`, Homebrew},
		{`/home/linuxbrew/.linuxbrew/Cellar/local-eml/0.19.0/bin/local-eml`, Homebrew},
		{`/opt/homebrew/opt/local-eml/bin/local-eml`, Homebrew},
		// .deb, .rpm and AUR packages.
		{`/usr/bin/local-eml`, System},
		// Our own installers and plain downloads.
		{`C:\Users\me\AppData\Local\local-eml\local-eml.exe`, NotManaged},
		{`C:\Users\me\Downloads\local-eml-windows-amd64.exe`, NotManaged},
		{`C:\apps\local-eml\local-eml.exe`, NotManaged},
		{`/home/me/.local/bin/local-eml`, NotManaged},
		{`/usr/local/bin/local-eml`, NotManaged},
		{`/Applications/Local Eml.app/Contents/MacOS/local-eml`, NotManaged},
	} {
		if got := ManagedBy(tc.path); got != tc.want {
			t.Errorf("ManagedBy(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestUpgradeHint(t *testing.T) {
	if UpgradeHint(NotManaged) != "" {
		t.Error("a copy no package manager installed must get no hint")
	}
	for _, m := range []Manager{Winget, Scoop, Homebrew, System} {
		if UpgradeHint(m) == "" {
			t.Errorf("no upgrade hint for %q", m)
		}
	}
}

func TestStableExecutable(t *testing.T) {
	t.Setenv("SCOOP", "")
	for _, tc := range []struct{ in, want string }{
		{`/opt/homebrew/Cellar/local-eml/0.19.0/bin/local-eml`, `/opt/homebrew/opt/local-eml/bin/local-eml`},
		{`/home/linuxbrew/.linuxbrew/Cellar/local-eml/0.19.0_1/bin/local-eml`, `/home/linuxbrew/.linuxbrew/opt/local-eml/bin/local-eml`},
		{`C:\Users\me\scoop\apps\local-eml\0.19.0\local-eml.exe`, `C:\Users\me\scoop\apps\local-eml\current\local-eml.exe`},
		{`C:\Users\me\scoop\apps\local-eml\current\local-eml.exe`, `C:\Users\me\scoop\apps\local-eml\current\local-eml.exe`},
		// Unchanged: not versioned by a package manager.
		{`/opt/homebrew/opt/local-eml/bin/local-eml`, `/opt/homebrew/opt/local-eml/bin/local-eml`},
		{`/usr/bin/local-eml`, `/usr/bin/local-eml`},
		{`/home/me/.local/bin/local-eml`, `/home/me/.local/bin/local-eml`},
		{`C:\apps\local-eml\0.19.0\local-eml.exe`, `C:\apps\local-eml\0.19.0\local-eml.exe`},
	} {
		if got := StableExecutable(tc.in); got != tc.want {
			t.Errorf("StableExecutable(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
