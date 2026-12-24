package server

import (
	"context"
	"encoding/json"
	"errors"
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

// wingetCache remembers which release winget offers. winget only gets a new
// version once Microsoft merges its PR in microsoft/winget-pkgs, hours or days
// after the GitHub release, and until then `winget upgrade` finds nothing. So
// a winget copy is offered the newest version winget has, not the newest
// GitHub release.
type wingetCache struct {
	mu        sync.Mutex
	fetchedAt time.Time
	latest    string // the GitHub tag the cached answer was worked out for
	release   *updater.Release
}

var wingetChecker = &wingetCache{}

// Swapped out in tests.
var (
	wingetLatest = updater.WingetLatest
	releaseByTag = updater.ReleaseByTag
)

// offered returns the release a winget copy can upgrade to: latest itself
// once winget has it, or the older release winget still offers. If winget's
// list can't be read, latest is returned, as before this check existed.
func (c *wingetCache) offered(ctx context.Context, latest *updater.Release, force bool) *updater.Release {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !force && c.release != nil && c.latest == latest.Tag && time.Since(c.fetchedAt) < updateCacheTTL {
		return c.release
	}
	out := latest
	tag, err := wingetLatest(ctx)
	switch {
	case err != nil:
		slog.Debug("winget version check failed", slog.String("err", err.Error()))
	case updater.IsNewer(tag, latest.Tag):
		rel, err := releaseByTag(ctx, tag)
		if err != nil {
			rel = &updater.Release{Tag: tag, URL: "https://github.com/hwhang0917/local-eml/releases/tag/" + tag}
		}
		out = rel
	}
	c.fetchedAt, c.latest, c.release = time.Now(), latest.Tag, out
	return out
}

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
	m := managedBy()
	if m != updater.NotManaged {
		status.ManagedBy = string(m)
		status.UpdateCommand = updater.UpdateCommand(m)
	}
	if err != nil {
		status.Error = err.Error()
		writeJSON(w, http.StatusOK, status)
		return
	}
	if m == updater.Winget {
		rel = wingetChecker.offered(r.Context(), rel, force)
	}
	status.Latest = rel.Tag
	status.ReleaseURL = rel.URL
	status.Notes = rel.Body
	status.HasUpdate = updater.IsNewer(s.Version, rel.Tag)
	writeJSON(w, http.StatusOK, status)
}

// Install phases, in order. A run ends in phaseRestarting (the server is
// about to exit) or phaseFailed.
const (
	phaseIdle        = "idle"
	phasePreparing   = "preparing"
	phaseDownloading = "downloading"
	phaseVerifying   = "verifying"
	phaseInstalling  = "installing"
	phaseRestarting  = "restarting"
	phaseFailed      = "failed"
)

// updateProgress is what GET /api/update/progress reports while an update
// installs, so the About page can draw a progress bar instead of a button that
// says "Installing…" for minutes.
type updateProgress struct {
	Phase    string `json:"phase"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	Received int64  `json:"received"`
	Size     int64  `json:"size"`
	Error    string `json:"error,omitempty"`
	// Code names a failure the About page explains in its own words.
	Code string `json:"code,omitempty"`
}

// codeUnreadable: this version can't check the update's signature. It isn't
// known to be bad, so the About page says how to update without the updater.
const codeUnreadable = "unreadable_signature"

// provenanceFailure words a failed provenance check for updateProgress. Only
// an update that can't be read gets a code: one that failed the check must
// never come with a hint to install it another way.
func provenanceFailure(err error) (code, msg string) {
	switch {
	case errors.Is(err, updater.ErrUnreadable):
		return codeUnreadable, err.Error()
	case errors.Is(err, updater.ErrNoProvenance):
		return "", "this update could not be verified as an official build, so it was not installed: " + err.Error()
	default:
		return "", "could not check this update's signature, so it was not installed: " + err.Error()
	}
}

type updateRun struct {
	mu sync.Mutex
	p  updateProgress
}

func (u *updateRun) get() updateProgress {
	u.mu.Lock()
	defer u.mu.Unlock()
	p := u.p
	if p.Phase == "" {
		p.Phase = phaseIdle
	}
	return p
}

func (u *updateRun) set(f func(p *updateProgress)) {
	u.mu.Lock()
	f(&u.p)
	u.mu.Unlock()
}

// running says an install is under way (or done and about to restart).
func (p updateProgress) running() bool {
	switch p.Phase {
	case phasePreparing, phaseDownloading, phaseVerifying, phaseInstalling, phaseRestarting:
		return true
	}
	return false
}

// installer is the one update run per process.
var installer = &updateRun{}

func (s *Server) handleUpdateProgress(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, installer.get())
}

// POST /api/update/install starts downloading and installing the latest
// release. It answers at once; the page polls GET /api/update/progress. A
// second call while one runs just reports the running one.
func (s *Server) handleUpdateInstall(w http.ResponseWriter, r *http.Request) {
	if !s.canSelfInstall() {
		http.Error(w, s.installNote(), http.StatusBadRequest)
		return
	}
	installer.mu.Lock()
	if installer.p.running() {
		p := installer.p
		installer.mu.Unlock()
		writeJSON(w, http.StatusAccepted, p)
		return
	}
	installer.p = updateProgress{Phase: phasePreparing, From: s.Version}
	installer.mu.Unlock()

	go s.installUpdate(context.Background())
	writeJSON(w, http.StatusAccepted, installer.get())
}

// installUpdate downloads, verifies and swaps in the latest release, then
// restarts the server. Progress and errors go to installer.
func (s *Server) installUpdate(ctx context.Context) {
	fail := func(msg string) {
		slog.Warn("update install failed", slog.String("err", msg))
		installer.set(func(p *updateProgress) { p.Phase, p.Error = phaseFailed, msg })
	}

	rel, err := updateChecker.get(ctx, true)
	if err != nil {
		fail(err.Error())
		return
	}
	if !updater.IsNewer(s.Version, rel.Tag) {
		fail("already on the latest version")
		return
	}
	binAsset, sumsAsset, err := rel.FindAsset()
	if err != nil {
		fail(err.Error())
		return
	}
	installer.set(func(p *updateProgress) { p.To, p.Size = rel.Tag, binAsset.Size })
	sums, err := updater.FetchChecksums(ctx, sumsAsset.DownloadURL)
	if err != nil {
		fail("fetch checksums: " + err.Error())
		return
	}
	expectedSHA, ok := sums[binAsset.Name]
	if !ok {
		fail("no checksum for " + binAsset.Name)
		return
	}
	// SHA256SUMS comes from the same release, so on its own it can't tell a
	// genuine build from a swapped one. Check the Sigstore-signed provenance
	// that release.yml made for this digest before downloading anything;
	// Download then makes sure the file matches the digest.
	if err := updater.VerifyProvenance(ctx, rel.Tag, binAsset.Name, expectedSHA); err != nil {
		slog.Warn("update refused: build provenance check failed",
			slog.String("tag", rel.Tag), slog.Any("err", err))
		code, msg := provenanceFailure(err)
		installer.set(func(p *updateProgress) { p.Code = code })
		fail(msg)
		return
	}

	currentPath, err := updater.CurrentBinary()
	if err != nil {
		fail("resolve current binary: " + err.Error())
		return
	}
	installer.set(func(p *updateProgress) { p.Phase = phaseDownloading })
	tmp, err := updater.Download(ctx, binAsset.DownloadURL, expectedSHA, binAsset.Size, filepath.Dir(currentPath),
		func(got int64) {
			installer.set(func(p *updateProgress) {
				p.Received = got
				// The hash check runs once the last byte is in.
				if got >= p.Size {
					p.Phase = phaseVerifying
				}
			})
		})
	if err != nil {
		fail("download: " + err.Error())
		return
	}
	installer.set(func(p *updateProgress) { p.Phase = phaseInstalling })
	if err := updater.Swap(currentPath, tmp); err != nil {
		os.Remove(tmp)
		fail("swap binary: " + err.Error())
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
	installer.set(func(p *updateProgress) { p.Phase = phaseRestarting })
	restartAfterUpdate()
}

const (
	// restartReplyGrace gives the page's progress poll (every 500ms) time to
	// see the "restarting" phase before we exit.
	restartReplyGrace = 1500 * time.Millisecond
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

// UpdateNoticeSettingKey holds how the new-version banner behaves: whether
// the app checks for a new release on its own, which release the user chose
// to skip, and until when "Later" hides it. Kept on the server, so the app
// window and a browser tab agree.
const UpdateNoticeSettingKey = "update_notice"

type updateNotice struct {
	// AutoCheck lets the app ask GitHub for the latest release when it opens.
	// On unless the user turns it off.
	AutoCheck bool `json:"auto_check"`
	// Skipped is a release tag the banner stays quiet about.
	Skipped string `json:"skipped,omitempty"`
	// SnoozedUntil hides the banner until then (RFC 3339).
	SnoozedUntil string `json:"snoozed_until,omitempty"`
}

func (s *Server) loadUpdateNotice(ctx context.Context) (updateNotice, error) {
	n := updateNotice{AutoCheck: true}
	raw, err := s.Store.GetSetting(ctx, UpdateNoticeSettingKey)
	if err != nil || raw == "" {
		return n, err
	}
	if err := json.Unmarshal([]byte(raw), &n); err != nil {
		return updateNotice{AutoCheck: true}, nil
	}
	return n, nil
}

func (s *Server) handleGetUpdateNotice(w http.ResponseWriter, r *http.Request) {
	n, err := s.loadUpdateNotice(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) handlePutUpdateNotice(w http.ResponseWriter, r *http.Request) {
	var n updateNotice
	if !decodeJSON(w, r, &n) {
		return
	}
	if len(n.Skipped) > 64 {
		http.Error(w, "skipped: too long", http.StatusBadRequest)
		return
	}
	if n.SnoozedUntil != "" {
		if _, err := time.Parse(time.RFC3339, n.SnoozedUntil); err != nil {
			http.Error(w, "snoozed_until: want RFC 3339", http.StatusBadRequest)
			return
		}
	}
	b, _ := json.Marshal(n)
	if err := s.Store.SetSetting(r.Context(), UpdateNoticeSettingKey, string(b)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, n)
}
