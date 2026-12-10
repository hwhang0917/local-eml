package server

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/hwhang0917/local-eml/internal/netguard"
	"github.com/hwhang0917/local-eml/internal/updater"
)

// updateCache memoizes the GitHub release lookup so a busy About page doesn't
// hammer api.github.com (60 req/h unauth). Cache entries are invalidated by
// time; a manual force=1 in the check request bypasses them.
type updateCache struct {
	mu        sync.Mutex
	fetchedAt time.Time
	release   *updater.Release
	err       error
}

const updateCacheTTL = 10 * time.Minute

var updateChecker = &updateCache{}

func (c *updateCache) get(ctx context.Context, force bool) (*updater.Release, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !force && c.release != nil && time.Since(c.fetchedAt) < updateCacheTTL {
		return c.release, c.err
	}
	rel, err := updater.LatestRelease(ctx)
	c.fetchedAt = time.Now()
	c.release = rel
	c.err = err
	return rel, err
}

type updateStatus struct {
	Current     string `json:"current"`
	Latest      string `json:"latest,omitempty"`
	HasUpdate   bool   `json:"has_update"`
	ReleaseURL  string `json:"release_url,omitempty"`
	Notes       string `json:"notes,omitempty"`
	AssetName   string `json:"asset_name,omitempty"`
	CanInstall  bool   `json:"can_install"`
	InstallNote string `json:"install_note,omitempty"`
	// ManagedBy names the package manager that installed this copy (winget,
	// scoop, homebrew, aur, deb, rpm or system), and UpdateCommand is what
	// updates it. Both are empty for a copy the app updates itself.
	ManagedBy     string `json:"managed_by,omitempty"`
	UpdateCommand string `json:"update_command,omitempty"`
	Error         string `json:"error,omitempty"`
	// Offline says Offline mode is on, so nothing was checked.
	Offline bool `json:"offline,omitempty"`
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	status := updateStatus{
		Current:     s.Version,
		AssetName:   updater.AssetName(),
		CanInstall:  s.canSelfInstall(),
		InstallNote: s.installNote(),
	}
	if netguard.Offline() {
		status.Offline = true
		writeJSON(w, http.StatusOK, status)
		return
	}
	force := r.URL.Query().Get("force") == "1"
	rel, err := updateChecker.get(r.Context(), force)
	if m := managedBy(); m != updater.NotManaged {
		status.ManagedBy = string(m)
		status.UpdateCommand = updater.UpdateCommand(m)
	}
	if err != nil {
		status.Error = err.Error()
		writeJSON(w, http.StatusOK, status)
		return
	}
	status.Latest = rel.Tag
	status.ReleaseURL = rel.URL
	status.Notes = rel.Body
	status.HasUpdate = updater.IsNewer(s.Version, rel.Tag)
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleUpdateInstall(w http.ResponseWriter, r *http.Request) {
	if !s.canSelfInstall() {
		http.Error(w, s.installNote(), http.StatusBadRequest)
		return
	}

	rel, err := updateChecker.get(r.Context(), true)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if !updater.IsNewer(s.Version, rel.Tag) {
		http.Error(w, "already on the latest version", http.StatusConflict)
		return
	}
	binAsset, sumsAsset, err := rel.FindAsset()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	sums, err := updater.FetchChecksums(r.Context(), sumsAsset.DownloadURL)
	if err != nil {
		http.Error(w, "fetch checksums: "+err.Error(), http.StatusBadGateway)
		return
	}
	expectedSHA, ok := sums[binAsset.Name]
	if !ok {
		http.Error(w, "no checksum for "+binAsset.Name, http.StatusBadGateway)
		return
	}

	currentPath, err := updater.CurrentBinary()
	if err != nil {
		http.Error(w, "resolve current binary: "+err.Error(), http.StatusInternalServerError)
		return
	}
	tmp, err := updater.Download(r.Context(), binAsset.DownloadURL, expectedSHA, binAsset.Size, filepath.Dir(currentPath))
	if err != nil {
		http.Error(w, "download: "+err.Error(), http.StatusBadGateway)
		return
	}
	if err := updater.Swap(currentPath, tmp); err != nil {
		os.Remove(tmp)
		http.Error(w, "swap binary: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := updater.Reseal(currentPath); err != nil {
		// The new binary carries its own signature, so it still runs.
		slog.Warn("reseal app bundle", slog.Any("err", err))
	}

	slog.Info("update installed",
		slog.String("from", s.Version),
		slog.String("to", rel.Tag),
		slog.String("binary", currentPath),
	)

	// Reply before triggering restart so the client sees the success and
	// starts polling /healthz instead of treating EOF as a generic failure.
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":     "installed",
		"from":       s.Version,
		"to":         rel.Tag,
		"restarting": true,
	})

	go restartAfterUpdate()
}

const (
	// restartReplyGrace lets the 202 above reach the client before we exit.
	restartReplyGrace = 250 * time.Millisecond
	// restartSignalWait is how long to wait for the service manager's SIGTERM
	// before exiting on our own.
	restartSignalWait = 5 * time.Second
)

// restartAfterUpdate brings the new binary up. On Linux/systemd, the
// auto-restart-after-exit path waits RestartSec (kardianos's default unit
// hardcodes RestartSec=120) — so a plain os.Exit would leave the server down
// for 2 minutes. Issue an explicit out-of-band restart instead; it bypasses
// RestartSec and tells systemd to bring us back up the moment our process
// exits. On macOS/launchd, KeepAlive already restarts within ~1s of exit so
// the nudge is a no-op.
func restartAfterUpdate() {
	time.Sleep(restartReplyGrace)
	if err := requestImmediateRestart(); err != nil {
		slog.Warn("immediate restart request failed; falling back to service-manager auto-restart-on-exit",
			slog.String("err", err.Error()))
	} else {
		slog.Info("queued explicit service-manager restart")
	}
	// Hold open briefly so the service manager's SIGTERM (sent as part of the
	// queued restart) can drive the graceful Shutdown path. If no signal
	// arrives, exit anyway — the auto-restart policy of the platform takes over.
	time.Sleep(restartSignalWait)
	slog.Info("no restart signal received within deadline; exiting")
	os.Exit(0)
}

// installBlocker explains why this copy can't update itself, or returns "" if
// it can. A binary a package manager installed (winget, Scoop, Homebrew, a
// .deb/.rpm/AUR package) belongs to that manager, which tracks its version.
// Without a service manager to bring us back up after we exit (e.g. when run as
// `./local-eml serve` from a terminal), installing an update would leave the
// server down until the user restarts it manually.
func (s *Server) installBlocker() string {
	if m := managedBy(); m != updater.NotManaged {
		return updater.UpgradeHint(m)
	}
	// On Windows the background server is started at sign-in, not by a
	// service manager, so nothing would bring it back up after the swap.
	if runtime.GOOS == "windows" {
		return "In-app updates are not available on Windows yet. Run the install script again to update."
	}
	if s.RunningInteractive {
		return "Updates can only be installed when running as a managed service. Run `local-eml install` first."
	}
	return ""
}

// managedBy is the package manager that installed the running binary.
func managedBy() updater.Manager {
	path, err := updater.CurrentBinary()
	if err != nil {
		return updater.NotManaged
	}
	return updater.Refine(updater.ManagedBy(path))
}

func (s *Server) canSelfInstall() bool { return s.installBlocker() == "" }

func (s *Server) installNote() string { return s.installBlocker() }
