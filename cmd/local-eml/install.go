package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/kardianos/service"

	"github.com/hwhang0917/local-eml/internal/server"
	"github.com/hwhang0917/local-eml/internal/updater"
)

type stubProgram struct{}

func (stubProgram) Start(service.Service) error { return nil }
func (stubProgram) Stop(service.Service) error  { return nil }

// systemdUnit overrides kardianos's default systemd template. The default
// hardcodes RestartSec=120, which leaves the service down for two full
// minutes after any clean exit — including the binary swap performed by the
// in-app update flow. RestartSec=2 here makes the auto-restart-on-exit path
// fast, so even if our explicit `systemctl --user restart` nudge doesn't
// land (PATH issue, dbus hiccup), systemd brings us back within seconds.
//
// The template otherwise mirrors the kardianos default for systemd-user
// services. It's a `text/template`, executed against kardianos's internal
// context, so the variables ({{.Description}}, {{.Path}}, etc.) match the
// upstream template surface.
const systemdUnit = `[Unit]
Description={{.Description}}
ConditionFileIsExecutable={{.Path|cmdEscape}}

[Service]
ExecStart={{.Path|cmdEscape}}{{range .Arguments}} {{.|cmd}}{{end}}
Restart=always
RestartSec=2

[Install]
WantedBy=default.target
`

// serveArgs is what the service manager runs. The port is baked into the
// registration; `install --port N` replaces it with a new one.
func serveArgs(port int) []string {
	if port == defaultPort {
		return []string{"serve"}
	}
	return []string{"serve", "--port", strconv.Itoa(port)}
}

// backgroundArgs is what Windows runs at sign-in: serve, with its console
// window hidden. See install_windows.go.
func backgroundArgs(port int) []string {
	return append(serveArgs(port), backgroundFlag)
}

func newService(port int) (service.Service, error) {
	cfg := &service.Config{
		// Homebrew keeps each version in its own Cellar folder and deletes
		// old ones, so the service must start the stable opt/ path instead.
		Executable:  serviceExecutable(),
		Name:        server.ServiceName,
		DisplayName: "Local Eml",
		Description: "Local EML viewer (loopback-only HTTP server)",
		Arguments:   serveArgs(port),
		Option: service.KeyValue{
			"UserService":   true,
			"RunAtLoad":     true,
			"KeepAlive":     true,
			"SystemdScript": systemdUnit,
		},
	}
	return service.New(stubProgram{}, cfg)
}

// serviceExecutable is the binary the service starts: this one, through the
// path that survives package-manager upgrades. Empty lets kardianos use
// os.Executable, as before.
func serviceExecutable() string {
	exe, err := updater.StableSelf()
	if err != nil {
		return ""
	}
	return exe
}

func describePlatform() string {
	switch runtime.GOOS {
	case "linux":
		return "Linux — systemd user unit (no root required)"
	case "darwin":
		return "macOS — launchd LaunchAgent (no root required)"
	case "windows":
		return "Windows — starts when you sign in (no administrator rights required)"
	default:
		return runtime.GOOS
	}
}

func describePath() string {
	if runtime.GOOS == "windows" {
		return `HKCU\Software\Microsoft\Windows\CurrentVersion\Run: "Local Eml"`
	}
	return serviceFile()
}

// serviceFile is the systemd unit or launchd agent `install` writes, or ""
// where there is no such file (Windows uses the Run key instead).
func serviceFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	switch runtime.GOOS {
	case "linux":
		return filepath.Join(home, ".config", "systemd", "user", server.ServiceName+".service")
	case "darwin":
		return filepath.Join(home, "Library", "LaunchAgents", server.ServiceName+".plist")
	default:
		return ""
	}
}

// existingRegistration returns what an earlier `install` registered: the
// service file's text, or the Windows Run key command. ok is false when
// nothing is registered.
func existingRegistration() (text string, ok bool) {
	if runtime.GOOS == "windows" {
		return registeredCommand()
	}
	f := serviceFile()
	if f == "" {
		return "", false
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// portFromRegistration finds the port an earlier `install` baked into the
// service: the number after --port in a systemd ExecStart line, a launchd
// ProgramArguments list or a Windows Run key command. A registration without
// --port uses the default port.
func portFromRegistration(text string) int {
	// launchd lists each argument in its own <string> element.
	tags := regexp.MustCompile(`<[^>]*>`)
	fields := strings.Fields(tags.ReplaceAllString(text, " "))
	for i, f := range fields {
		f = strings.Trim(f, `"'`)
		var v string
		switch {
		case f == "--port" && i+1 < len(fields):
			v = strings.Trim(fields[i+1], `"'`)
		case strings.HasPrefix(f, "--port="):
			v = strings.TrimPrefix(f, "--port=")
		default:
			continue
		}
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 65535 {
			return n
		}
	}
	return defaultPort
}

// parseInstallFlags reads install's and uninstall's flags. portSet tells a
// --port given on the command line from the default.
func parseInstallFlags(args []string) (yes bool, port int, portSet bool) {
	fs := flag.NewFlagSet("install-flags", flag.ExitOnError)
	yFlag := fs.Bool("y", false, "skip the confirmation prompt")
	yesFlag := fs.Bool("yes", false, "skip the confirmation prompt")
	portFlag := fs.Int("port", defaultPort, "TCP port the service listens on (loopback only)")
	_ = fs.Parse(args)
	if *portFlag < 1 || *portFlag > 65535 {
		fmt.Fprintf(os.Stderr, "invalid --port %d: must be 1-65535\n", *portFlag)
		os.Exit(2)
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			portSet = true
		}
	})
	return *yFlag || *yesFlag, *portFlag, portSet
}

func confirm(prompt string) bool {
	fmt.Printf("%s [Y/n] ", prompt)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, os.ErrClosed) {
			fmt.Println()
			return true
		}
		return false
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	if answer == "" {
		return true
	}
	return answer == "y" || answer == "yes"
}

func runInstall(args []string) int {
	yes, port, portSet := parseInstallFlags(args)
	// Installing again replaces the earlier registration, for example after
	// a package-manager update or a second run of the install script. It
	// keeps the earlier port unless --port says otherwise.
	previous, replacing := existingRegistration()
	if replacing && !portSet {
		port = portFromRegistration(previous)
	}
	s, err := newService(port)
	if err != nil {
		fmt.Fprintln(os.Stderr, "service config:", err)
		return 1
	}
	exe, _ := updater.StableSelf()

	fmt.Println("Install Local Eml as a background service:")
	fmt.Println("  Platform:    ", describePlatform())
	fmt.Println("  Service name:", server.ServiceName)
	fmt.Println("  Binary path: ", exe)
	fmt.Println("  Service file:", describePath())
	fmt.Println("  Command:      local-eml", strings.Join(serveArgs(port), " "))
	if replacing {
		fmt.Println("  Replaces:     the background service installed earlier")
	}
	if runtime.GOOS == "windows" {
		fmt.Println("  Auto-start:   yes, when you sign in")
	} else {
		fmt.Println("  Auto-start:   yes (RunAtLoad + KeepAlive)")
	}
	fmt.Println()

	if !yes && !confirm("Proceed?") {
		fmt.Println("Aborted.")
		return 1
	}

	if runtime.GOOS == "windows" {
		got, err := platformInstall(port)
		if err != nil {
			fmt.Fprintln(os.Stderr, "install failed:", err)
			return 1
		}
		fmt.Println()
		if got != port {
			fmt.Printf("Port %d is in use by another program, so Local Eml is on %d instead.\n", port, got)
		}
		fmt.Printf("Installed and started. Open http://localhost:%d\n", got)
		return 0
	}

	if replacing {
		if err := s.Stop(); err != nil {
			// best-effort; it may not be running
			fmt.Fprintln(os.Stderr, "stop (continuing):", err)
		}
		if err := s.Uninstall(); err != nil {
			fmt.Fprintln(os.Stderr, "remove the earlier service:", err)
			return 1
		}
	}
	if err := s.Install(); err != nil {
		fmt.Fprintln(os.Stderr, "install failed:", err)
		return 1
	}
	if err := s.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "service registered but failed to start:", err)
		return 1
	}
	fmt.Println()
	fmt.Printf("Installed and started. Open http://localhost:%d\n", port)
	return 0
}

func runUninstall(args []string) int {
	yes, _, _ := parseInstallFlags(args)
	// Only the service name matters for uninstall; the port is irrelevant.
	s, err := newService(defaultPort)
	if err != nil {
		fmt.Fprintln(os.Stderr, "service config:", err)
		return 1
	}

	fmt.Println("Uninstall Local Eml background service:")
	fmt.Println("  Platform:    ", describePlatform())
	fmt.Println("  Service file:", describePath())
	fmt.Println()
	fmt.Println("Your data in ~/.local-eml/ (EMLs + database) will NOT be touched.")
	fmt.Println()

	if !yes && !confirm("Proceed?") {
		fmt.Println("Aborted.")
		return 1
	}

	if runtime.GOOS == "windows" {
		if err := platformUninstall(); err != nil {
			fmt.Fprintln(os.Stderr, "uninstall failed:", err)
			return 1
		}
		fmt.Println()
		fmt.Println("Uninstalled.")
		return 0
	}

	if err := s.Stop(); err != nil {
		// best-effort; service may already be stopped
		fmt.Fprintln(os.Stderr, "stop (continuing):", err)
	}
	if err := s.Uninstall(); err != nil {
		fmt.Fprintln(os.Stderr, "uninstall failed:", err)
		return 1
	}
	fmt.Println()
	fmt.Println("Uninstalled.")
	return 0
}
