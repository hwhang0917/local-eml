package server

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/hwhang0917/local-eml/internal/importer"
	"github.com/hwhang0917/local-eml/internal/mailauth"
	"github.com/hwhang0917/local-eml/internal/store"
)

type imapProfileBody struct {
	Name     string   `json:"name"`
	Host     string   `json:"host"`
	Port     *int     `json:"port,omitempty"`
	Username string   `json:"username"`
	Folders  []string `json:"folders,omitempty"`
	// Folder is the single-folder field of older clients.
	Folder      *string `json:"folder,omitempty"`
	SyncEnabled bool    `json:"sync_enabled,omitempty"`
	// Auth is "password", "microsoft" or "google"; empty keeps the saved
	// profile's. OAuthLogin, with sync on, stores that sign-in for
	// background sync.
	imapAuthBody
}

// cleanFolders trims the folder names a request sent, drops blanks and
// repeats, and takes the single legacy field when the list is empty.
func cleanFolders(folders []string, legacy string) []string {
	if len(folders) == 0 && strings.TrimSpace(legacy) != "" {
		folders = []string{legacy}
	}
	out := []string{}
	seen := map[string]bool{}
	for _, f := range folders {
		f = strings.TrimSpace(f)
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

// imapProfileView is a saved profile as the profile cards show it: the stored
// fields plus whether new mail is pushed (IMAP IDLE) or polled.
type imapProfileView struct {
	store.IMAPProfile
	// Push is the IDLE watcher's state: live, connecting, retrying or
	// unsupported; empty when no watcher runs for the profile.
	Push importer.IdleState `json:"push,omitempty"`
}

const (
	minIMAPPort = 1
	maxIMAPPort = 65535
)

func (s *Server) handleListIMAPProfiles(w http.ResponseWriter, r *http.Request) {
	profiles, err := s.Store.ListIMAPProfiles(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	out := make([]imapProfileView, len(profiles))
	for i, p := range profiles {
		out[i] = imapProfileView{IMAPProfile: p, Push: s.pushState(p.ID)}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSaveIMAPProfile(w http.ResponseWriter, r *http.Request) {
	var body imapProfileBody
	if !decodeJSON(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	host := strings.TrimSpace(body.Host)
	username := strings.TrimSpace(body.Username)
	var login *oauthLogin
	prov := mailauth.ByID(body.Auth)
	switch {
	case body.Auth == "" || body.Auth == store.AuthPassword:
	case prov != nil:
		if !prov.Enabled() {
			http.Error(w, errProviderOff(prov).Error(), http.StatusBadRequest)
			return
		}
		// An OAuth mailbox is only ever read from its provider's server.
		port := prov.IMAPPort
		host, body.Port = prov.IMAPHost, &port
		if id := body.login(); id != "" {
			l, err := s.finishedLogin(prov, id)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			login = l
			if username == "" {
				username = l.view().Email
			}
		}
	default:
		http.Error(w, "invalid auth", http.StatusBadRequest)
		return
	}
	if !validName(name) {
		http.Error(w, "invalid name", http.StatusBadRequest)
		return
	}
	if host == "" {
		http.Error(w, "invalid host", http.StatusBadRequest)
		return
	}
	if username == "" {
		http.Error(w, "invalid username", http.StatusBadRequest)
		return
	}
	if body.Port != nil && (*body.Port < minIMAPPort || *body.Port > maxIMAPPort) {
		http.Error(w, "invalid port", http.StatusBadRequest)
		return
	}
	saved, err := s.Store.UpsertIMAPProfile(r.Context(), store.IMAPProfile{
		Name: name, Host: host, Port: body.Port, Username: username, Auth: body.Auth,
		Folders:     cleanFolders(body.Folders, deref(body.Folder)),
		SyncEnabled: body.SyncEnabled,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if login != nil && saved.Auth == login.prov.ID {
		s.rememberOAuthToken(r.Context(), saved.ID, login)
	} else {
		s.oauthTokens.forget(saved.ID)
	}
	if fresh, err := s.Store.GetIMAPProfile(r.Context(), saved.ID); err == nil {
		saved = *fresh
	}
	s.kickIdle()
	writeJSON(w, http.StatusOK, saved)
}

// handleDeleteIMAPProfile removes a saved account. With ?revoke=1 it first
// asks the provider to end Local Eml's access (Google only; see
// revokeProfileAccess) and replies with how that went. The account is
// removed here whatever the provider says.
func (s *Server) handleDeleteIMAPProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var res *revokeResult
	if r.URL.Query().Get("revoke") == "1" {
		profile, err := s.Store.GetIMAPProfile(r.Context(), id)
		if err != nil {
			writeStoreErr(w, err, store.ErrIMAPProfileNotFound)
			return
		}
		res = s.revokeProfileAccess(r.Context(), profile)
	}
	if err := s.Store.DeleteIMAPProfile(r.Context(), id); err != nil {
		writeStoreErr(w, err, store.ErrIMAPProfileNotFound)
		return
	}
	s.oauthTokens.forget(id)
	s.kickIdle()
	if res == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// Outcomes of revoking a deleted account's access.
const (
	revokeDone        = "revoked"
	revokeFailed      = "failed"      // the provider couldn't be reached or refused
	revokeShared      = "shared"      // another saved account signs in as the same login
	revokeNoToken     = "no_token"    // nothing stored to revoke with
	revokeUnsupported = "unsupported" // a password account, or Microsoft
)

type revokeResult struct {
	Result string `json:"revoke"`
	Error  string `json:"error,omitempty"`
}

// revokeTimeout bounds the call to the provider, so a slow network doesn't
// hold up the delete.
const revokeTimeout = 10 * time.Second

// revokeProfileAccess ends the provider-side grant behind a profile's stored
// sign-in. Google's revoke removes the app's access to the whole Google
// account, so it is skipped while another saved account here signs in as
// the same login: that account would stop working too.
func (s *Server) revokeProfileAccess(ctx context.Context, profile *store.IMAPProfile) *revokeResult {
	prov := oauthProvider(profile)
	if prov == nil || !prov.CanRevoke() {
		return &revokeResult{Result: revokeUnsupported}
	}
	all, err := s.Store.ListIMAPProfiles(ctx)
	if err != nil {
		return &revokeResult{Result: revokeFailed, Error: err.Error()}
	}
	for _, o := range all {
		if o.ID != profile.ID && o.Auth == profile.Auth && strings.EqualFold(o.Username, profile.Username) {
			return &revokeResult{Result: revokeShared}
		}
	}
	if !profile.HasPassword || s.Secret == nil {
		return &revokeResult{Result: revokeNoToken}
	}
	blob, err := s.Store.GetIMAPProfilePassword(ctx, profile.ID)
	if err != nil || len(blob) == 0 {
		return &revokeResult{Result: revokeNoToken}
	}
	plain, err := s.Secret.Decrypt(blob)
	if err != nil {
		return &revokeResult{Result: revokeFailed, Error: "decrypt token: " + err.Error()}
	}
	rctx, cancel := context.WithTimeout(ctx, revokeTimeout)
	defer cancel()
	if err := prov.Revoke(rctx, string(plain)); err != nil {
		slog.Warn("revoke oauth access failed", slog.String("provider", prov.ID),
			slog.Int64("profile_id", profile.ID), slog.String("err", err.Error()))
		return &revokeResult{Result: revokeFailed, Error: err.Error()}
	}
	return &revokeResult{Result: revokeDone}
}

// handleSyncIMAPProfile triggers an incremental sync for a saved profile.
// Returns 202 immediately and runs the import in a goroutine so callers get
// the same import-job lifecycle they're used to.
func (s *Server) handleSyncIMAPProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	profile, err := s.Store.GetIMAPProfile(r.Context(), id)
	if err != nil {
		writeStoreErr(w, err, store.ErrIMAPProfileNotFound)
		return
	}
	if !profile.SyncEnabled {
		http.Error(w, "sync is disabled for this profile", http.StatusBadRequest)
		return
	}
	if prov := oauthProvider(profile); prov != nil && !profile.HasPassword {
		http.Error(w, "not signed in: "+errNeedsSignIn{prov}.Error()+" and run an import once", http.StatusBadRequest)
		return
	}
	if !profile.HasPassword {
		http.Error(w, "no stored password — run a manual import once to seed it", http.StatusBadRequest)
		return
	}
	// RunIMAPSync logs its own failures; nothing is left to do with the error.
	go s.RunIMAPSync(context.Background(), id)
	w.WriteHeader(http.StatusAccepted)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// handleListIMAPFolders logs in and lists the server's folders for the
// form's Scan button. A saved profile can lend its stored password, under
// the same rule as an import: only to its own server. The list is kept on
// the profile so the checkboxes come back without logging in again.
func (s *Server) handleListIMAPFolders(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProfileID int64  `json:"profile_id,omitempty"`
		Host      string `json:"host"`
		Port      int    `json:"port"`
		Username  string `json:"username"`
		Password  string `json:"password"`
		imapAuthBody
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	cfg, profile, err := s.resolveIMAPConfig(r.Context(), body.ProfileID, importer.IMAPConfig{
		Host:     strings.TrimSpace(body.Host),
		Port:     body.Port,
		Username: strings.TrimSpace(body.Username),
		Password: body.Password,
	}, body.imapAuthBody)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	list := s.listFolders
	if list == nil {
		list = importer.ListIMAPFolders
	}
	folders, err := list(cfg)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if profile != nil && sameIMAPServer(cfg, profile) {
		if err := s.Store.SetIMAPKnownFolders(r.Context(), profile.ID, folders, time.Now().Unix()); err != nil {
			slog.Warn("save imap folder list failed",
				slog.Int64("profile_id", profile.ID), slog.String("err", err.Error()))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"folders": folders})
}
