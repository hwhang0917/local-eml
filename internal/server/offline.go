package server

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/hwhang0917/local-eml/internal/netguard"
)

// settingOffline is the Offline mode switch in Settings → Privacy, "1" when
// on. It is not restored from a backup: a snapshot should not turn the
// network back on, nor take it away, behind the user's back.
const settingOffline = "offline_mode"

// offlineMessage is the refusal every network action gets while Offline mode
// is on. The UI disables those buttons first; this is for the API and for a
// tab that hasn't caught up.
const offlineMessage = "Offline mode is on. Turn it off in Settings → Privacy to connect."

// LoadOffline applies the saved Offline mode switch at startup. A start with
// --offline or LOCAL_EML_OFFLINE has already forced it on, and stays on.
func LoadOffline(ctx context.Context, st interface {
	GetSetting(context.Context, string) (string, error)
}) {
	if netguard.Forced() {
		slog.Info("offline mode on (forced at start)")
		return
	}
	v, err := st.GetSetting(ctx, settingOffline)
	if err != nil {
		slog.Warn("read offline setting", "err", err)
		return
	}
	if v == "1" {
		netguard.SetOffline(true)
		slog.Info("offline mode on")
	}
}

// offlineGuard refuses a request that would connect to the internet while
// Offline mode is on, before a job is queued for it.
func offlineGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if netguard.Offline() {
			http.Error(w, offlineMessage, http.StatusConflict)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isNetworkJob says whether a job of this kind talks to a server.
func isNetworkJob(kind string) bool {
	switch kind {
	case kindS3, kindIMAP, kindIMAPSync, kindS3Export:
		return true
	}
	return false
}

// trackNetJob remembers a running network job so turning Offline mode on can
// stop it: a connection opened before the switch would otherwise keep
// downloading. The returned func forgets it.
func (s *Server) trackNetJob(id, kind string) func() {
	if !isNetworkJob(kind) {
		return func() {}
	}
	s.netJobs.Store(id, struct{}{})
	return func() { s.netJobs.Delete(id) }
}

// goOffline stops everything that holds a connection: running IMAP and S3
// jobs and the IMAP push watchers. New connections are already refused by
// netguard.
func (s *Server) goOffline() {
	s.netJobs.Range(func(k, _ any) bool {
		if s.Canceller != nil && s.Canceller.Cancel(k.(string)) {
			slog.Info("job stopped for offline mode", "job_id", k)
		}
		s.netJobs.Delete(k)
		return true
	})
	s.stopIdle()
	s.kickIdle()
	s.stopJapaneseDownload()
}

// PUT /api/session/offline  {"enabled": bool}
func (s *Server) handlePutOffline(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !body.Enabled && netguard.Forced() {
		http.Error(w, "Offline mode was turned on with --offline or LOCAL_EML_OFFLINE; restart without it to connect.", http.StatusConflict)
		return
	}
	v := "0"
	if body.Enabled {
		v = "1"
	}
	if err := s.Store.SetSetting(r.Context(), settingOffline, v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	netguard.SetOffline(body.Enabled)
	slog.Info("offline mode changed", "on", body.Enabled)
	if body.Enabled {
		s.goOffline()
	} else {
		// Bring the push watchers back; the next poll runs on its timer.
		s.kickIdle()
	}
	w.WriteHeader(http.StatusNoContent)
}

// offlineStatus is the Offline mode part of GET /api/session.
func offlineStatus() map[string]bool {
	return map[string]bool{"on": netguard.Offline(), "forced": netguard.Forced()}
}
