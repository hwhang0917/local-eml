package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/hwhang0917/local-eml/internal/paths"
	"github.com/hwhang0917/local-eml/internal/prefs"
	"github.com/hwhang0917/local-eml/internal/tempsession"
)

// Session modes, as reported to the Settings page. Service and temporary are
// mutually exclusive: a service never runs in a throwaway folder.
const (
	ModeService   = "service"   // started by the service manager; never "closes"
	ModeTemporary = "temporary" // throwaway folder, deleted on exit
	ModeNormal    = "normal"    // double-click or terminal run on the real library
)

func (s *Server) mode() string {
	switch {
	case !s.RunningInteractive:
		return ModeService
	case s.TemporarySession:
		return ModeTemporary
	default:
		return ModeNormal
	}
}

// GET /api/session
func (s *Server) handleSession(w http.ResponseWriter, _ *http.Request) {
	var p prefs.Prefs
	if s.PrefsFile != "" {
		var err error
		if p, err = prefs.Load(s.PrefsFile); err != nil {
			slog.Warn("read prefs", "err", err)
		}
	}
	keyStorage := ""
	if s.Secret != nil {
		keyStorage = s.Secret.Storage()
	}
	build := map[string]any{"commit": s.Commit}
	if !s.BuiltAt.IsZero() {
		build["date"] = s.BuiltAt.UTC().Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"build":              build,
		"mode":               s.mode(),
		"temporary_launches": p.TemporaryLaunches,
		"session_kept":       s.sessionKept(),
		"key_storage":        keyStorage,
		"demo":               s.Demo,
		"demo_own_files":     s.DemoOwnFiles,
		"web_app":            s.WebApp,
		"offline":            offlineStatus(),
		"database_mmap": map[string]any{
			// What this process runs with, what the switch says (applied on
			// the next start), and whether LOCAL_EML_MMAP overrides the switch.
			"active":   s.MmapActive,
			"saved":    !p.DatabaseMmapOff,
			"from_env": s.MmapFromEnv,
		},
	})
}

// PUT /api/session/database-mmap  {"enabled": bool}
//
// Saves the switch for the next start; the database is opened once, so the
// running process keeps what it started with. Refused in the browser app,
// which never maps, and when LOCAL_EML_MMAP decides instead.
func (s *Server) handlePutDatabaseMmap(w http.ResponseWriter, r *http.Request) {
	if s.WebApp || s.Demo {
		http.Error(w, "not available in the web version", http.StatusConflict)
		return
	}
	if s.MmapFromEnv {
		http.Error(w, "set by the LOCAL_EML_MMAP environment variable", http.StatusConflict)
		return
	}
	if s.PrefsFile == "" {
		http.Error(w, "preferences are not configured", http.StatusInternalServerError)
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Enabled == nil {
		http.Error(w, `body must be {"enabled": true|false}`, http.StatusBadRequest)
		return
	}
	p, err := prefs.Load(s.PrefsFile)
	if err != nil {
		slog.Warn("read prefs; overwriting", "err", err)
	}
	p.DatabaseMmapOff = !*body.Enabled
	if err := prefs.Save(s.PrefsFile, p); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// sessionKept reports whether this temporary session's mail goes into the
// library when it closes, rather than being deleted.
func (s *Server) sessionKept() bool {
	return s.mode() == ModeTemporary && s.TempSessionDir != "" && tempsession.IsKept(s.TempSessionDir)
}

// PUT /api/session/temporary-launches  {"enabled": bool}
//
// Turned off from inside a temporary session, it also keeps this session:
// someone switching temporary mode off wants to stop losing mail, starting
// with the mail in front of them. Turned on, the session is thrown away as
// usual. PUT /api/session/keep changes that on its own.
func (s *Server) handlePutTemporaryLaunches(w http.ResponseWriter, r *http.Request) {
	// The page a double-click opens may be served by the running service; the
	// switch would then land in the service's folder and govern nothing.
	if s.mode() == ModeService {
		http.Error(w, "temporary sessions are not available while running as a service", http.StatusConflict)
		return
	}
	if s.PrefsFile == "" {
		http.Error(w, "preferences are not configured", http.StatusInternalServerError)
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Enabled == nil {
		http.Error(w, `body must be {"enabled": true|false}`, http.StatusBadRequest)
		return
	}
	p, err := prefs.Load(s.PrefsFile)
	if err != nil {
		slog.Warn("read prefs; overwriting", "err", err)
	}
	p.TemporaryLaunches = *body.Enabled
	if err := prefs.Save(s.PrefsFile, p); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if s.mode() == ModeTemporary && s.TempSessionDir != "" {
		if err := s.setKeep(!*body.Enabled); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// PUT /api/session/keep  {"keep": bool}
// Only a temporary session has anything to keep.
func (s *Server) handlePutKeepSession(w http.ResponseWriter, r *http.Request) {
	if s.mode() != ModeTemporary || s.TempSessionDir == "" {
		http.Error(w, "this is not a temporary session", http.StatusConflict)
		return
	}
	var body struct {
		Keep *bool `json:"keep"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Keep == nil {
		http.Error(w, `body must be {"keep": true|false}`, http.StatusBadRequest)
		return
	}
	if err := s.setKeep(*body.Keep); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setKeep(keep bool) error {
	if err := tempsession.SetKeep(s.TempSessionDir, keep); err != nil {
		return fmt.Errorf("save keep choice: %w", err)
	}
	slog.Info("temporary session", "keep_on_exit", keep)
	return nil
}

// POST /api/data/wipe deletes all mail, the search index, import history and
// logs, and turns background sync off. Profiles, categories, settings and the
// encryption key are kept.
func (s *Server) handleWipeData(w http.ResponseWriter, r *http.Request) {
	// A running import would write mail straight back in. Refusing is simpler
	// and more honest than racing it.
	if s.Canceller != nil && s.Canceller.Active() > 0 {
		http.Error(w, "an import or export is running; cancel it first", http.StatusConflict)
		return
	}
	n, err := s.Store.WipeLibrary(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// The wipe turned sync off everywhere; close the push connections too.
	s.kickIdle()
	p := s.Importer.Paths
	if err := emptyDir(p.EML, os.RemoveAll); err != nil {
		http.Error(w, "delete mail files: "+err.Error(), http.StatusInternalServerError)
		return
	}
	// The logger holds the active log open in append mode, so truncate it
	// rather than delete: its next write lands at offset zero of the same
	// file. Rotated days are closed and can simply go.
	if err := emptyDir(p.Logs, func(path string) error {
		if filepath.Base(path) == paths.LogName {
			return os.Truncate(path, 0)
		}
		err := os.RemoveAll(path)
		if err != nil {
			// Another Local Eml process (the app window, a launcher) may
			// hold one of its own logs open, which on Windows blocks the
			// delete. Emptying the file removes what it said all the same.
			if os.Truncate(path, 0) == nil {
				return nil
			}
		}
		return err
	}); err != nil {
		http.Error(w, "clear logs: "+err.Error(), http.StatusInternalServerError)
		return
	}
	slog.Info("library wiped", "emails", n)
	writeJSON(w, http.StatusOK, map[string]int64{"emails": n})
}

// emptyDir applies fn to every entry of dir, collecting failures so one
// locked file doesn't stop the rest from being removed.
func emptyDir(dir string, fn func(string) error) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		if err := fn(filepath.Join(dir, e.Name())); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
