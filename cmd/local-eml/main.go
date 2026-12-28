package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/kardianos/service"

	"github.com/hwhang0917/local-eml/internal/experiment"
	"github.com/hwhang0917/local-eml/internal/exporter"
	"github.com/hwhang0917/local-eml/internal/importer"
	"github.com/hwhang0917/local-eml/internal/netguard"
	"github.com/hwhang0917/local-eml/internal/paths"
	"github.com/hwhang0917/local-eml/internal/prefs"
	"github.com/hwhang0917/local-eml/internal/secret"
	"github.com/hwhang0917/local-eml/internal/server"
	"github.com/hwhang0917/local-eml/internal/store"
	"github.com/hwhang0917/local-eml/internal/tempsession"
)

var version = "dev"

const defaultPort = 7878

// portAttempts is how many ports serve tries, from defaultPort up, when the
// port wasn't chosen explicitly and the default is held by another program.
const portAttempts = 20

// closeGrace is how long app mode keeps serving after its last window
// closed. A launch within it finds this server and reuses it, and a reload
// or a quick reopen doesn't lose the running jobs.
const closeGrace = 15 * time.Second

// idleGrace is how long app mode keeps serving with no /healthz pings while
// no window has ever opened a stream (a sign-in page, an old tab). The UI
// pings every 30s, but browsers throttle background-tab timers to ~1/min, so
// anything under a couple of minutes would false-positive.
const idleGrace = 3 * time.Minute

// idleCheckInterval is how often app mode checks for open windows. The
// graces count checks rather than wall time, so a computer waking from sleep
// gives the browser time to reconnect before anything is judged idle.
const idleCheckInterval = 5 * time.Second

// shutdownTimeout bounds how long in-flight requests get to finish on exit.
const shutdownTimeout = 5 * time.Second

const readHeaderTimeout = 10 * time.Second

// ephemeralEnv requests a temporary session without a flag, for launchers
// that can set the environment but not arguments.
const ephemeralEnv = "LOCAL_EML_EPHEMERAL"

// offlineEnv forces Offline mode on for this run, like --offline: no IMAP,
// S3 or update check, and the Settings switch can't turn it off.
const offlineEnv = "LOCAL_EML_OFFLINE"

// applyOfflineFlag forces Offline mode when --offline or LOCAL_EML_OFFLINE
// asks for it. It runs before anything can connect.
func applyOfflineFlag(flagOn bool) {
	v := os.Getenv(offlineEnv)
	if flagOn || v == "1" || strings.EqualFold(v, "true") {
		netguard.Force()
	}
}

// logExperiments notes the unreleased features this run turned on, so a
// log shows why a hidden feature is there.
func logExperiments() {
	if on := experiment.Active(); len(on) > 0 {
		slog.Info("experimental features on", "features", strings.Join(on, ","))
	}
}

func ephemeralFromEnv() bool {
	v := os.Getenv(ephemeralEnv)
	return v == "1" || strings.EqualFold(v, "true")
}

// demoEnv turns on demo mode for the in-browser demo (demo/unkernel): the
// app runs inside the visitor's browser with no network, so features that
// reach the network are refused and hidden. See server.Server.Demo.
// "1" is the sample mailbox; "own" starts empty for the visitor's own files;
// "app" is the browser app, which keeps the library in browser storage
// between visits (same refusals, its own banner, every commit synced).
const demoEnv = "LOCAL_EML_DEMO"

type demoMode struct {
	on, ownFiles, webApp bool
}

func demoFromEnv() demoMode {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(demoEnv))) {
	case "own":
		return demoMode{on: true, ownFiles: true}
	case "app":
		return demoMode{on: true, ownFiles: true, webApp: true}
	case "1", "true":
		return demoMode{on: true}
	}
	return demoMode{}
}

// keyringEnv set to "off" keeps the encryption key in keys/secret.key instead
// of the OS keychain, moving it back out if an earlier start moved it in.
const keyringEnv = "LOCAL_EML_KEYRING"

// mmapEnv set to "off" makes the database use plain reads instead of a
// memory map, and "on" forces the map; either overrides the Settings switch
// (prefs.DatabaseMmapOff). With a map, a disk that fails or vanishes
// mid-read (a network share, a USB stick) ends the process instead of
// returning an error.
const mmapEnv = "LOCAL_EML_MMAP"

// mmapChoice decides whether the database is memory-mapped, and whether the
// environment made that choice (the Settings switch then can't change it).
func mmapChoice(env string, pref prefs.Prefs) (on, fromEnv bool) {
	switch {
	case envOff(env):
		return false, true
	case envOn(env):
		return true, true
	default:
		return !pref.DatabaseMmapOff, false
	}
}

// envOff and envOn read an on/off environment value; anything else, like an
// unset variable, is neither.
func envOff(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "off" || v == "0" || v == "false" || v == "no"
}

func envOn(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "on" || v == "1" || v == "true" || v == "yes"
}

func keyringOff() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(keyringEnv)))
	return v == "off" || v == "0" || v == "false" || v == "file"
}

// secretOptions decides where the encryption key lives. A temporary session's
// folder is deleted on exit, so a keychain entry for it would be litter.
func secretOptions(p paths.Paths, temporary bool) secret.Options {
	o := secret.Options{KeyFile: p.KeyFile(), PreferFile: keyringOff()}
	if !temporary {
		o.Keyring = secret.OSKeyring{}
	}
	return o
}

// defaultSyncInterval is small enough to feel like "incoming mail," large
// enough to be polite to remote IMAP servers.
const defaultSyncInterval = 10 * time.Minute

// syncInterval lets ops tune the IMAP background poll without rebuilding.
// LOCAL_EML_SYNC_INTERVAL: a Go duration (e.g. "5m", "30s") or "off" to disable.
func syncInterval() time.Duration {
	switch v := os.Getenv("LOCAL_EML_SYNC_INTERVAL"); v {
	case "":
		return defaultSyncInterval
	case "off", "0", "disabled":
		return 0
	default:
		d, err := time.ParseDuration(v)
		if err != nil || d < 0 {
			slog.Warn("bad LOCAL_EML_SYNC_INTERVAL, using default",
				slog.String("value", v))
			return defaultSyncInterval
		}
		return d
	}
}

// resolveSyncInterval prefers the interval saved from the UI over the env var:
// a knob the user can see and change must not be silently trumped by one they
// can't.
func resolveSyncInterval(ctx context.Context, st *store.Store) time.Duration {
	v, err := st.GetSetting(ctx, server.SyncIntervalSettingKey)
	if err != nil || v == "" {
		return syncInterval()
	}
	secs, err := strconv.Atoi(v)
	if err != nil || secs < 0 {
		slog.Warn("bad stored sync interval, using default", slog.String("value", v))
		return syncInterval()
	}
	return time.Duration(secs) * time.Second
}

// psnPrefix marks the process serial number macOS LaunchServices may pass to
// an app it launches (-psn_0_12345). It carries nothing we use.
const psnPrefix = "-psn_"

// isAppLaunch reports whether args start the browser-window app, the mode a
// double-click runs; the terminal commands keep their console.
func isAppLaunch(args []string) bool {
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "app", "--ephemeral", "-ephemeral":
		return true
	}
	return strings.HasPrefix(args[0], psnPrefix)
}

// backgroundFlag marks the server Windows starts at sign-in (see
// install_windows.go): it has no console window, and it records its pid so
// `local-eml uninstall` can stop it.
const backgroundFlag = "--background"

func isBackgroundServe(args []string) bool {
	return len(args) > 1 && args[0] == "serve" && slices.Contains(args[1:], backgroundFlag)
}

func main() {
	if (isAppLaunch(os.Args[1:]) || isBackgroundServe(os.Args[1:])) && relaunchWithoutConsole() {
		return
	}
	if len(os.Args) < 2 || strings.HasPrefix(os.Args[1], psnPrefix) {
		// Double-clicked (or bare `local-eml`): behave like an app.
		os.Exit(runApp(nil))
	}
	switch os.Args[1] {
	case "serve":
		os.Exit(runServe(os.Args[2:]))
	case "app":
		os.Exit(runApp(os.Args[2:]))
	case "--ephemeral", "-ephemeral":
		os.Exit(runApp(os.Args[1:]))
	case "install":
		os.Exit(runInstall(os.Args[2:]))
	case "uninstall":
		os.Exit(runUninstall(os.Args[2:]))
	case "token":
		os.Exit(runToken())
	case "mcp":
		os.Exit(runMCP(os.Args[2:]))
	case "license":
		os.Exit(runLicense(os.Args[2:]))
	case "version", "-V", "--version":
		fmt.Println(versionLine())
	case "-h", "--help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, "local-eml v%s\n", version)
	fmt.Fprintln(os.Stderr, "usage: local-eml [command] [flags]")
	fmt.Fprintln(os.Stderr, "  app [--ephemeral] [--offline]")
	fmt.Fprintln(os.Stderr, "                             open in its own window; the server stops when the window closes (default)")
	fmt.Fprintln(os.Stderr, "  serve [--port 7878] [--ephemeral] [--offline]")
	fmt.Fprintln(os.Stderr, "                             run the local web server (loopback only)")
	fmt.Fprintln(os.Stderr, "  --ephemeral                temporary session: data lives in a temp folder deleted on exit")
	fmt.Fprintf(os.Stderr, "                             (or set %s=1)\n", ephemeralEnv)
	fmt.Fprintln(os.Stderr, "  --offline                  make no network connections at all (IMAP, S3, update check)")
	fmt.Fprintf(os.Stderr, "                             until restarted without it (or set %s=1)\n", offlineEnv)
	fmt.Fprintf(os.Stderr, "  %s=off        keep the password encryption key in a file, not the OS keychain\n", keyringEnv)
	fmt.Fprintf(os.Stderr, "  %s=<names>  turn on unreleased features, comma-separated (%s)\n", experiment.Env, experiment.GmailOAuth)
	fmt.Fprintln(os.Stderr, "  install [-y|--yes] [--port 7878]")
	fmt.Fprintln(os.Stderr, "                             start in the background at sign-in (systemd/launchd/Windows startup)")
	fmt.Fprintln(os.Stderr, "  uninstall [-y|--yes]       stop and unregister the background service")
	fmt.Fprintln(os.Stderr, "  token                      print the session token the API and a browser need")
	fmt.Fprintln(os.Stderr, "  mcp [--port N]             connect an AI agent over stdio (turn it on in Settings > AI agents)")
	fmt.Fprintln(os.Stderr, "  license [--third-party]    print the GPL-3.0 license, or the notices of the open-source parts")
	fmt.Fprintln(os.Stderr, "  version | -V | --version")
	fmt.Fprintln(os.Stderr, "\nFree software under the GNU GPL v3, with NO WARRANTY; see `local-eml license`.")
}

// backgroundPIDFile names the pid file of the server started at sign-in.
func backgroundPIDFile(p paths.Paths) string {
	return filepath.Join(p.Base, "background.pid")
}

// writeBackgroundPID records this process as the background server, and the
// port it ended up on, as "<pid> <port>". It returns the cleanup that forgets
// it again.
func writeBackgroundPID(p paths.Paths, port int) func() {
	file := backgroundPIDFile(p)
	if err := os.WriteFile(file, []byte(strconv.Itoa(os.Getpid())+" "+strconv.Itoa(port)), 0o600); err != nil {
		return func() {}
	}
	return func() { _ = os.Remove(file) }
}

// readBackgroundPID returns the recorded background server's pid and port.
func readBackgroundPID() (pid, port int, ok bool) {
	p, err := paths.Resolve()
	if err != nil {
		return 0, 0, false
	}
	b, err := os.ReadFile(backgroundPIDFile(p))
	if err != nil {
		return 0, 0, false
	}
	fields := strings.Fields(string(b))
	if len(fields) != 2 {
		return 0, 0, false
	}
	pid, err1 := strconv.Atoi(fields[0])
	port, err2 := strconv.Atoi(fields[1])
	return pid, port, err1 == nil && err2 == nil && pid > 0
}

func runServe(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	port := fs.Int("port", defaultPort, "TCP port to listen on (loopback only)")
	ephemeral := fs.Bool("ephemeral", false, "temporary session: data is deleted on exit")
	background := fs.Bool("background", false, "started at sign-in by `local-eml install` (Windows)")
	offline := fs.Bool("offline", false, "make no network connections (IMAP, S3, update check) until restarted without it")
	_ = fs.Parse(args)
	applyOfflineFlag(*offline)
	// An explicit --port is a promise about the URL, so only the default
	// moves on to the next free port.
	explicitPort := false
	fs.Visit(func(f *flag.Flag) { explicitPort = explicitPort || f.Name == "port" })
	temporary := *ephemeral || ephemeralFromEnv()
	// The service has no "close" to clean up after, so a temporary service
	// would be one that silently deletes its library on every reboot.
	if temporary && (*background || !service.Interactive()) {
		fmt.Fprintln(os.Stderr, "ignoring --ephemeral: not available when running as a service")
		temporary = false
	}
	return serve(serveOptions{port: *port, portFallback: !explicitPort, temporary: temporary, background: *background})
}

// runApp gives the double-click experience: reuse a running server if there is
// one, else serve on an ephemeral port; either way open a browser window.
func runApp(args []string) int {
	fs := flag.NewFlagSet("app", flag.ExitOnError)
	ephemeral := fs.Bool("ephemeral", false, "temporary session: data is deleted on exit")
	offline := fs.Bool("offline", false, "make no network connections (IMAP, S3, update check) until restarted without it")
	_ = fs.Parse(args)
	applyOfflineFlag(*offline)

	temporary := launchTemporary(*ephemeral || ephemeralFromEnv(), temporaryLaunchesPref, libraryServer)
	// A temporary session must never attach to a running server: that would
	// be the service, working on the real library. It takes a random port so
	// that no later launch mistakes it for the library's server.
	// With a window of its own (-tags wails), a second launch ends here:
	// the first one brings its window forward.
	win := newAppWindow(temporary)
	if temporary {
		return serve(serveOptions{appMode: true, temporary: true, window: win})
	}
	if port := findExisting(); port != 0 {
		if win != nil {
			return win.run(existingServerURL(port))
		}
		showExisting(port)
		return 0
	}
	// The same port every time keeps the browser's per-site storage (theme,
	// layout, sign-in) and lets the next launch find this server.
	return serve(serveOptions{appMode: true, port: defaultPort, portFallback: true, window: win})
}

// launchTemporary decides whether an app launch runs in a temporary session.
// Asked for in so many words (--ephemeral, LOCAL_EML_EPHEMERAL), it always
// does. Asked for by the Settings switch, it does only while the library has
// no server of its own: with the service (or any other server on the
// library) running, the library is open already, and a throwaway session on
// a random port beside it is not what a double-click means. The service's
// Settings page can't turn the switch off either, so without this the user
// would have no way back to the library from the app.
func launchTemporary(asked bool, pref func() bool, libraryServer func() int) bool {
	if asked {
		return true
	}
	if !pref() {
		return false
	}
	if port := libraryServer(); port != 0 {
		launchLog("temporary launches are on, but the library's server is running on port %d; opening it", port)
		return false
	}
	return true
}

// existingServerURL signs the browser in to the server already running on
// port. Only this library's own server (the one that wrote its port down)
// can check a code made from this library's token; any other, such as a
// service inside WSL with a library of its own, gets the plain address and
// asks for its token. Only a one-time code derived from the token goes into
// the URL, so whatever answers on that port never sees the token itself.
func existingServerURL(port int) string {
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	p, err := paths.Resolve()
	if err != nil || recordedPort(p) != port {
		return base
	}
	token, err := os.ReadFile(p.TokenFile())
	if err != nil {
		return base
	}
	u, err := server.AuthURL(base, strings.TrimSpace(string(token)), port)
	if err != nil {
		return base
	}
	return u
}

// runToken prints the library's session token for scripts and for signing a
// browser in by hand.
func runToken() int {
	p, err := paths.Resolve()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	token, err := os.ReadFile(p.TokenFile())
	if err != nil {
		fmt.Fprintln(os.Stderr, "no session token yet: start local-eml once first")
		return 1
	}
	fmt.Println(strings.TrimSpace(string(token)))
	return 0
}

// temporaryLaunchesPref reads the "double-click sessions are temporary"
// switch. Unreadable prefs fall back to a normal launch, the same as before
// the switch existed, rather than refusing to start.
func temporaryLaunchesPref() bool {
	p, err := paths.Resolve()
	if err != nil {
		return false
	}
	pr, err := prefs.Load(p.PrefsFile())
	if err != nil {
		fmt.Fprintf(os.Stderr, "ignoring unreadable %s: %v\n", p.PrefsFile(), err)
		return false
	}
	return pr.TemporaryLaunches
}

type serveOptions struct {
	port int
	// portFallback lets serve try the next ports when port is taken by
	// something other than local-eml.
	portFallback bool
	appMode      bool
	temporary    bool
	// background is the server Windows starts at sign-in; it records its pid
	// and port for `local-eml install` and `uninstall`.
	background bool
	// tempDir is the temporary session's folder; empty otherwise.
	tempDir string
	// window is the app's own window, or nil to use a browser window.
	window *appWindow
}

// serve runs the server on either the persistent library or, for a temporary
// session, a fresh throwaway folder that is removed once the server has
// stopped and closed every file in it.
func serve(opts serveOptions) int {
	// Bootstrap stderr-only logger for very early errors before paths exist.
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))

	persistent, err := paths.Resolve()
	if err != nil {
		slog.Error("resolve paths", "err", err)
		return 1
	}
	// Every launch clears what crashed temporary sessions left behind.
	for _, dir := range tempsession.Sweep(os.TempDir()) {
		slog.Info("removed leftover temporary session", "dir", dir)
	}
	if !opts.temporary {
		return run(persistent, persistent.PrefsFile(), opts)
	}

	dir, err := tempsession.Create(os.TempDir())
	if err != nil {
		slog.Error("create temporary session", "err", err)
		return 1
	}
	opts.tempDir = dir
	code := run(paths.At(dir), persistent.PrefsFile(), opts)
	// The log file was inside dir and is closed now; report to stderr only.
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if tempsession.IsKept(dir) {
		// The user turned temporary sessions off from inside this one, which
		// means "keep what I have". Merge now rather than at the next launch:
		// the OS may clean its temp folder before then.
		if err := mergeKeptSession(persistent, dir); err != nil {
			slog.Error("keep temporary session; its mail will be added on next launch", "dir", dir, "err", err)
			return 1
		}
		return code
	}
	if err := tempsession.Remove(dir); err != nil {
		slog.Error("delete temporary session; it will be retried on next launch", "dir", dir, "err", err)
		return 1
	}
	slog.Info("temporary session deleted", "dir", dir)
	return code
}

// mergeKeptSession adds a kept temporary session's mail to the persistent
// library and deletes the session folder once nothing is left only there.
// The library may be open in another process too (the service); SQLite's
// locking makes that safe.
func mergeKeptSession(persistent paths.Paths, dir string) error {
	if err := persistent.EnsureDirs(); err != nil {
		return err
	}
	ctx := context.Background()
	st, err := store.Open(ctx, persistent.DBFile())
	if err != nil {
		return fmt.Errorf("open library: %w", err)
	}
	defer st.Close()
	return mergeAndRemove(ctx, &importer.Importer{Store: st, Paths: persistent}, dir)
}

// adoptKeptSessions merges the kept sessions a previous launch left behind
// into the library imp writes to.
func adoptKeptSessions(ctx context.Context, imp *importer.Importer) {
	for _, dir := range tempsession.Kept(os.TempDir()) {
		if err := mergeAndRemove(ctx, imp, dir); err != nil {
			slog.Error("add kept temporary session to library; will retry on next launch", "dir", dir, "err", err)
		}
	}
}

func mergeAndRemove(ctx context.Context, imp *importer.Importer, dir string) error {
	sum, err := tempsession.Merge(ctx, imp, dir)
	slog.Info("kept temporary session added to library", "dir", dir,
		"added", sum.Added, "already_there", sum.Duplicates, "skipped", sum.Skipped, "failed", sum.Failed)
	if err != nil {
		return err
	}
	return tempsession.Remove(dir)
}

// storeOptions picks how the database is opened. The in-browser web app
// needs every write on disk and cannot memory-map; elsewhere the memory map
// follows the env var, then the saved preference.
func storeOptions(demo demoMode, pref prefs.Prefs) (opts []store.Option, mmapOn, mmapFromEnv bool) {
	mmapOn, mmapFromEnv = mmapChoice(os.Getenv(mmapEnv), pref)
	if demo.webApp {
		return []store.Option{store.FullSync(), store.NoMmap()}, false, mmapFromEnv
	}
	if !mmapOn {
		slog.Info("database memory map off", "set_by_env", mmapFromEnv)
		return []store.Option{store.NoMmap()}, false, mmapFromEnv
	}
	return nil, true, mmapFromEnv
}

// run serves on p until shutdown. Its defers close the database and the log,
// which serve relies on before deleting a temporary folder.
func run(p paths.Paths, prefsFile string, opts serveOptions) int {
	if err := p.EnsureDirs(); err != nil {
		slog.Error("ensure dirs", "err", err)
		return 1
	}

	logger, closeLog := setupLogger(p)
	defer closeLog()
	slog.SetDefault(logger)
	slog.Info("paths ready", "base", p.Base, "log", p.LogFile())

	if !opts.temporary {
		release, running, err := claimOrFind(p, instanceWait, findExisting)
		if errors.Is(err, errInstanceLocked) {
			return alreadyRunning(opts, running)
		}
		if err != nil {
			slog.Error("lock library", "err", err)
			return 1
		}
		defer release()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	demo := demoFromEnv()
	pref, err := prefs.Load(prefsFile)
	if err != nil {
		slog.Warn("ignoring unreadable prefs", "file", prefsFile, "err", err)
	}
	storeOpts, mmapOn, mmapFromEnv := storeOptions(demo, pref)
	st, err := store.Open(ctx, p.DBFile(), storeOpts...)
	if err != nil {
		slog.Error("open store", "err", err)
		return 1
	}
	defer st.Close()

	sec, err := secret.OpenKeyring(secretOptions(p, opts.temporary))
	if err != nil {
		slog.Error("open secret store", "err", err)
		return 1
	}
	slog.Info("encryption key", "storage", sec.Storage())
	token, err := server.LoadOrCreateToken(p.TokenFile())
	if err != nil {
		slog.Error("session token", "err", err)
		return 1
	}
	imp := &importer.Importer{Store: st, Paths: p}
	hub := importer.NewHub()
	exp := &exporter.Exporter{Store: st, Paths: p, Hub: hub}
	canc := importer.NewCanceller()
	srv := &server.Server{
		Store: st, Importer: imp, Exporter: exp,
		Hub: hub, Canceller: canc, Secret: sec,
		Version:            version,
		Token:              token,
		RunningInteractive: service.Interactive(),
		TemporarySession:   opts.temporary,
		TempSessionDir:     opts.tempDir,
		PrefsFile:          prefsFile,
		MCPFile:            p.MCPFile(),
	}
	srv.Commit, srv.BuiltAt = buildInfo()
	srv.Demo, srv.DemoOwnFiles, srv.WebApp = demo.on, demo.ownFiles, demo.webApp
	srv.MmapActive, srv.MmapFromEnv = mmapOn, mmapFromEnv
	// Before the syncer starts, so a library saved as offline never connects.
	server.LoadOffline(ctx, st)
	srv.StartIMAPSyncer(ctx, resolveSyncInterval(ctx, st))
	srv.StartBackupScheduler(ctx)
	srv.StartJapanese(ctx)
	go runBackfills(ctx, imp)
	if !opts.temporary {
		// Kept sessions whose merge at exit failed or never ran (a crash, a
		// power cut) still hold mail that exists nowhere else.
		go adoptKeptSessions(ctx, imp)
	}

	attempts := 1
	if opts.portFallback {
		attempts = portAttempts
	}
	ln, err := listenFrom(opts.port, attempts, probeExisting)
	if err != nil {
		slog.Error("listen", "err", err)
		return 1
	}
	if got := ln.Addr().(*net.TCPAddr).Port; opts.port != 0 && got != opts.port {
		slog.Warn("port in use by another program, using the next free one",
			"wanted", opts.port, "port", got)
	}
	url := "http://" + ln.Addr().String()
	srv.Port = ln.Addr().(*net.TCPAddr).Port
	if !opts.temporary {
		writeInstance(p, srv.Port)
	}
	if opts.background {
		defer writeBackgroundPID(p, srv.Port)()
	}

	handler := http.Handler(srv.Router())
	httpSrv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
	}
	httpSrv.RegisterOnShutdown(srv.CloseStreams)

	var shutdownOnce sync.Once
	shutdownDone := make(chan struct{})
	shutdown := func(reason string) {
		shutdownOnce.Do(func() {
			defer close(shutdownDone)
			slog.Info("shutting down", "reason", reason)
			shutCtx, c := context.WithTimeout(context.Background(), shutdownTimeout)
			defer c()
			_ = httpSrv.Shutdown(shutCtx)
			// Jobs run on their own contexts. A temporary folder can only be
			// deleted once they stop writing into it.
			if opts.temporary {
				canc.CancelAll()
			}
			cancel()
		})
	}

	if opts.appMode && opts.window != nil {
		opts.window.setKept(func() bool { return tempsession.IsKept(opts.tempDir) })
		signIn, err := server.AuthURL(url, token, srv.Port)
		if err != nil {
			slog.Error("sign-in link", "err", err)
			return 1
		}
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		go func() {
			<-sigCh
			opts.window.quit()
		}()
		go func() {
			if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("serve", "err", err)
				opts.window.quit()
			}
		}()
		slog.Info("listening", "addr", url, "window", "own")
		logExperiments()
		// The window is the app: when it closes, so does the server.
		code := opts.window.run(signIn)
		shutdown("window closed")
		<-shutdownDone
		return code
	}
	if opts.appMode {
		lastSeen := &atomic.Int64{}
		lastSeen.Store(time.Now().UnixNano())
		httpSrv.Handler = touchHealth(handler, lastSeen)
		go watchIdle(ctx, idleCheckInterval, lastSeen, srv.OpenStreams, shutdown)
		openNew := func() {
			signIn, err := server.AuthURL(url, token, srv.Port)
			if err != nil {
				slog.Error("sign-in link", "err", err)
				return
			}
			openWindow(signIn)
		}
		// A temporary session always gets a window of its own: any other
		// Local Eml window shows a different library.
		openApp := openNew
		if !opts.temporary {
			openApp = func() { focusOrOpen(openNew) }
		}
		if _, err := server.AuthURL(url, token, srv.Port); err != nil {
			slog.Error("sign-in link", "err", err)
			return 1
		}
		go openApp()
		stopTray := startTray(trayOptions{
			temporary: opts.temporary,
			kept:      func() bool { return tempsession.IsKept(opts.tempDir) },
			open:      openApp,
			exit: func() {
				closeAppWindows(srv)
				shutdown("exit from tray")
			},
		})
		defer stopTray()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		shutdown("signal")
	}()

	slog.Info("listening", "addr", url)
	logExperiments()
	if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("serve", "err", err)
		return 1
	}
	// Serve returns as soon as Shutdown begins. Wait for it to finish so the
	// deferred closes, and a temporary folder's deletion, come after it.
	<-shutdownDone
	return 0
}

// alreadyRunning handles a launch that found the library locked by another
// server, answering on port (0 when it never answered). App mode opens a
// window onto it; serve reports where it is.
func alreadyRunning(opts serveOptions, port int) int {
	if opts.appMode {
		if port == 0 {
			slog.Error("local-eml is already running on this library but does not answer")
			return 1
		}
		showExisting(port)
		return 0
	}
	if port != 0 {
		slog.Error("local-eml is already running on this library", "url", fmt.Sprintf("http://127.0.0.1:%d", port))
	} else {
		slog.Error("local-eml is already running on this library")
	}
	return 1
}

// errAlreadyRunning means local-eml itself holds the port, so starting
// another copy on the next port would put two servers on one library.
var errAlreadyRunning = errors.New("local-eml is already running")

// listenFrom listens on the first free loopback port of attempts ports from
// port up. It stops at a port held by local-eml, because that one is already
// serving.
func listenFrom(port, attempts int, isLocalEml func(int) bool) (net.Listener, error) {
	var lastErr error
	for i := 0; i < attempts; i++ {
		p := port + i
		if p > 65535 {
			break
		}
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			return ln, nil
		}
		lastErr = err
		if isLocalEml(p) {
			return nil, fmt.Errorf("%w at http://127.0.0.1:%d", errAlreadyRunning, p)
		}
	}
	return nil, lastErr
}

// runBackfills applies the data repairs older rows need after an update. It
// runs in the background so a large library doesn't delay startup.
func runBackfills(ctx context.Context, imp *importer.Importer) {
	// The repair pass recovers parser panics itself; this guards the rest.
	defer func() {
		if rec := recover(); rec != nil {
			slog.Error("backfill panic", "panic", rec)
		}
	}()
	// Pinyin readings come from the stored subject and sender, so they need
	// no blob re-read and go first: by:sound works for old mail within seconds.
	rstart := time.Now()
	if n, err := imp.Store.BackfillReadings(ctx); err != nil && !errors.Is(err, context.Canceled) {
		slog.Warn("reading backfill", "err", err)
	} else if n > 0 {
		slog.Info("reading backfill done", "rows", n, "took", time.Since(rstart).Round(time.Millisecond))
	}
	// Attachment and zip entry names get 초성 and pinyin the same way.
	fstart := time.Now()
	if n, err := imp.Store.BackfillFileReadings(ctx); err != nil && !errors.Is(err, context.Canceled) {
		slog.Warn("file name reading backfill", "err", err)
	} else if n > 0 {
		slog.Info("file name reading backfill done", "rows", n, "took", time.Since(fstart).Round(time.Millisecond))
	}
	// And their accent-folded form, for cafe finding Café.pdf.
	nstart := time.Now()
	if n, err := imp.Store.BackfillFileFolds(ctx); err != nil && !errors.Is(err, context.Canceled) {
		slog.Warn("file name fold backfill", "err", err)
	} else if n > 0 {
		slog.Info("file name fold backfill done", "rows", n, "took", time.Since(nstart).Round(time.Millisecond))
	}
	start := time.Now()
	c, err := imp.Repair(ctx)
	switch {
	case err != nil && !errors.Is(err, context.Canceled):
		slog.Warn("startup repairs", "err", err)
	case c.Total() > 0:
		slog.Info("startup repairs done",
			"attachment_counts", c.AttachmentCounts,
			"thread_ids", c.ThreadIDs,
			"risk_assessed", c.Risk,
			"attachment_lists", c.AttachmentLists,
			"zips", c.Zips,
			"secret_scans", c.SecretScans,
			"cjk_indexed", c.CJK,
			"fold_indexed", c.Fold,
			"signatures", c.Signatures,
			"took", time.Since(start).Round(time.Millisecond))
	}
}

// touchHealth stamps lastSeen on every /healthz hit. The UI polls it every 30s
// while a tab is open, so it doubles as an "is anyone still looking" heartbeat.
func touchHealth(next http.Handler, lastSeen *atomic.Int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			lastSeen.Store(time.Now().UnixNano())
		}
		next.ServeHTTP(w, r)
	})
}

// closingWait is how long Exit gives the windows to close before the server
// stops anyway.
const closingWait = 2 * time.Second

// closeAppWindows closes this server's windows for Exit in the tray menu.
// The pages are told to close; those that the browser won't let close
// themselves take a one-off title instead, and the windows with exactly
// that title are closed from here. Nothing else matches it: not another
// server's window, nor a browser window that merely has the app in a tab.
func closeAppWindows(srv *server.Server) {
	if srv.OpenStreams() == 0 {
		return
	}
	nonce := make([]byte, 4)
	_, _ = rand.Read(nonce)
	title := appTitle + " | " + hex.EncodeToString(nonce)
	srv.AnnounceClosing(title)
	for deadline := time.Now().Add(closingWait); time.Now().Before(deadline); {
		time.Sleep(150 * time.Millisecond)
		closeWindowsTitled(title)
		if srv.OpenStreams() == 0 {
			return
		}
	}
}

// watchIdle shuts app mode down once nobody is using it: closeGrace after
// the last window closed, or idleGrace without pings when no window ever
// opened a stream. Any ping or window resets the count, so a launch that
// finds this server (its probe pings) cancels a pending shutdown.
func watchIdle(ctx context.Context, every time.Duration, lastSeen *atomic.Int64, streams func() int, shutdown func(string)) {
	watchIdleEvery(ctx, every, every, lastSeen, streams, shutdown)
}

// watchIdleEvery ticks every tick but counts the graces as if a check took
// every, so tests can run the same countdown in milliseconds.
func watchIdleEvery(ctx context.Context, tick, every time.Duration, lastSeen *atomic.Int64, streams func() int, shutdown func(string)) {
	t := time.NewTicker(tick)
	defer t.Stop()
	closeChecks := int(closeGrace / every)
	idleChecks := int(idleGrace / every)
	seenWindow := false
	quiet := 0
	lastPing := lastSeen.Load()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		ping := lastSeen.Load()
		if n := streams(); n > 0 || ping != lastPing {
			seenWindow = seenWindow || n > 0
			lastPing = ping
			quiet = 0
			continue
		}
		quiet++
		switch {
		case seenWindow && quiet >= closeChecks:
			shutdown("last window closed")
			return
		case quiet >= idleChecks:
			shutdown("no client pings")
			return
		}
	}
}
