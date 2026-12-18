package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/hwhang0917/local-eml/internal/experiment"
	"github.com/hwhang0917/local-eml/internal/mailauth"
	"github.com/hwhang0917/local-eml/internal/store"
)

// OAuth sign-in for IMAP import: Microsoft (Outlook.com, Hotmail,
// Microsoft 365) and Google (Gmail, behind the gmail-oauth experiment).
//
// The page starts a sign-in (POST /api/imap/<provider>/login), opens the
// provider's page or shows the device code, and polls the sign-in until it
// is done. An import, folder scan or profile save then names the sign-in by
// id (oauth_login, or ms_login from older pages) instead of sending a
// password. The tokens stay in this process; only a profile with background
// sync keeps its refresh token, encrypted where a password would be.

const (
	// oauthLoginPending is how long a started sign-in waits for the user.
	oauthLoginPending = 10 * time.Minute
	// oauthLoginKeep is how long a finished sign-in can be used by the form
	// (scan folders, then import) before it has to be done again.
	oauthLoginKeep = time.Hour
)

type oauthLogin struct {
	id      string
	prov    *mailauth.Provider
	mode    string
	authURL string
	// Browser sign-in only: its redirect listener, which a pasted address
	// can also finish.
	browser *mailauth.BrowserLogin
	// Device code sign-in only.
	userCode  string
	verifyURI string

	cancel context.CancelFunc

	mu      sync.Mutex
	status  string // pending, done, error
	err     string
	token   *mailauth.Token
	expires time.Time
}

type oauthLoginView struct {
	ID              string `json:"id"`
	Provider        string `json:"provider"`
	Mode            string `json:"mode"`
	Status          string `json:"status"`
	Error           string `json:"error,omitempty"`
	Email           string `json:"email,omitempty"`
	AuthURL         string `json:"auth_url,omitempty"`
	UserCode        string `json:"user_code,omitempty"`
	VerificationURI string `json:"verification_uri,omitempty"`
}

func (l *oauthLogin) view() oauthLoginView {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := oauthLoginView{ID: l.id, Provider: l.prov.ID, Mode: l.mode, Status: l.status, Error: l.err,
		AuthURL: l.authURL, UserCode: l.userCode, VerificationURI: l.verifyURI}
	if l.token != nil {
		v.Email = l.token.Email
	}
	return v
}

func (l *oauthLogin) finish(t *mailauth.Token, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.status != "pending" {
		return
	}
	if err != nil {
		l.status, l.err = "error", err.Error()
		return
	}
	l.status, l.token = "done", t
	l.expires = time.Now().Add(oauthLoginKeep)
}

// accessToken returns a current access token for the signed-in account,
// refreshing it in memory when it runs out.
func (l *oauthLogin) accessToken(ctx context.Context) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.token == nil {
		return "", errors.New(l.prov.Name + " sign-in is not finished")
	}
	if l.token.Valid() {
		return l.token.AccessToken, nil
	}
	t, err := l.prov.Refresh(ctx, l.token.RefreshToken)
	if err != nil {
		return "", err
	}
	t.Email = l.token.Email
	l.token = t
	return t.AccessToken, nil
}

func (l *oauthLogin) refreshToken() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.token == nil {
		return ""
	}
	return l.token.RefreshToken
}

// oauthLoginSet holds the sign-ins of this process. Its zero value is ready.
type oauthLoginSet struct {
	mu sync.Mutex
	m  map[string]*oauthLogin
}

func (set *oauthLoginSet) add(l *oauthLogin) {
	set.mu.Lock()
	defer set.mu.Unlock()
	set.sweepLocked()
	if set.m == nil {
		set.m = map[string]*oauthLogin{}
	}
	set.m[l.id] = l
}

// get returns the sign-in with this id, if it belongs to prov.
func (set *oauthLoginSet) get(prov *mailauth.Provider, id string) *oauthLogin {
	set.mu.Lock()
	defer set.mu.Unlock()
	set.sweepLocked()
	if l := set.m[id]; l != nil && l.prov == prov {
		return l
	}
	return nil
}

func (set *oauthLoginSet) remove(prov *mailauth.Provider, id string) {
	set.mu.Lock()
	l := set.m[id]
	if l != nil && l.prov != prov {
		l = nil
	}
	if l != nil {
		delete(set.m, id)
	}
	set.mu.Unlock()
	if l != nil {
		l.cancel()
	}
}

// sweepLocked drops sign-ins past their time, so tokens don't sit in memory
// longer than the form can use them.
func (set *oauthLoginSet) sweepLocked() {
	now := time.Now()
	for id, l := range set.m {
		l.mu.Lock()
		gone := now.After(l.expires)
		l.mu.Unlock()
		if gone {
			l.cancel()
			delete(set.m, id)
		}
	}
}

// handleOAuthInfo tells the page whether this build offers the provider
// (enabled: an experiment may hide it), can sign in with it (configured),
// and where its mailboxes are read.
func (s *Server) handleOAuthInfo(p *mailauth.Provider) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":    p.Enabled(),
			"configured": p.Configured(),
			"device":     p.SupportsDevice(),
			"host":       p.IMAPHost,
			"port":       p.IMAPPort,
		})
	}
}

// handleOAuthLogin starts a sign-in: mode "browser" (the default) opens the
// provider's page and waits for its redirect to this computer; mode
// "device" gets a code to type on another device, where the provider has
// one.
func (s *Server) handleOAuthLogin(p *mailauth.Provider) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Mode      string `json:"mode"`
			LoginHint string `json:"login_hint"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if !p.Enabled() {
			http.NotFound(w, r)
			return
		}
		if !p.Configured() {
			http.Error(w, p.Name+" sign-in: "+mailauth.ErrNotConfigured.Error(), http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), oauthLoginPending)
		l := &oauthLogin{
			id:      mailauth.RandomString(18),
			prov:    p,
			status:  "pending",
			cancel:  cancel,
			expires: time.Now().Add(oauthLoginPending),
		}
		switch {
		case body.Mode == "device" && p.SupportsDevice():
			l.mode = "device"
			dc, err := p.StartDevice(r.Context())
			if err != nil {
				cancel()
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			l.userCode, l.verifyURI = dc.UserCode, dc.VerificationURI
			go func() {
				defer cancel()
				l.finish(p.PollDevice(ctx, dc))
			}()
		case body.Mode == "" || body.Mode == "browser":
			l.mode = "browser"
			b, err := p.StartBrowser(strings.TrimSpace(body.LoginHint))
			if err != nil {
				cancel()
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			l.authURL, l.browser = b.URL, b
			go func() {
				defer cancel()
				defer b.Close()
				l.finish(b.Wait(ctx))
			}()
		default:
			cancel()
			if p.SupportsDevice() {
				http.Error(w, "mode must be browser or device", http.StatusBadRequest)
			} else {
				http.Error(w, "mode must be browser", http.StatusBadRequest)
			}
			return
		}
		s.oauthLogins.add(l)
		slog.Info("oauth sign-in started", slog.String("provider", p.ID), slog.String("mode", l.mode))
		writeJSON(w, http.StatusOK, l.view())
	}
}

func (s *Server) handleOAuthLoginStatus(p *mailauth.Provider) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := s.oauthLogins.get(p, chi.URLParam(r, "id"))
		if l == nil {
			http.Error(w, "sign-in not found or expired", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, l.view())
	}
}

// handleOAuthLoginComplete finishes a browser sign-in from the address of
// the page the provider sent the browser to, pasted by hand. That page is on
// this computer's loopback port, which a browser on another computer (Local
// Eml on a server) can't reach, so it fails to load; its address still
// carries the one-time code.
func (s *Server) handleOAuthLoginComplete(p *mailauth.Provider) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := s.oauthLogins.get(p, chi.URLParam(r, "id"))
		if l == nil {
			http.Error(w, "sign-in not found or expired", http.StatusNotFound)
			return
		}
		if l.browser == nil {
			http.Error(w, "only a browser sign-in takes an address", http.StatusBadRequest)
			return
		}
		var body struct {
			Address string `json:"address"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if err := l.browser.Complete(r.Context(), body.Address); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// The waiting goroutine records the result; give it a moment so the
		// answer already says done.
		deadline := time.Now().Add(2 * time.Second)
		for l.view().Status == "pending" && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		writeJSON(w, http.StatusOK, l.view())
	}
}

func (s *Server) handleOAuthLoginCancel(p *mailauth.Provider) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.oauthLogins.remove(p, chi.URLParam(r, "id"))
		w.WriteHeader(http.StatusNoContent)
	}
}

// errNeedsSignIn is what an import or scan of an OAuth account reports when
// it has neither a finished sign-in nor a stored token.
type errNeedsSignIn struct{ prov *mailauth.Provider }

func (e errNeedsSignIn) Error() string {
	switch e.prov {
	case mailauth.Google:
		return "sign in with Google first"
	default:
		return "sign in with Microsoft first"
	}
}

// finishedLogin returns the sign-in the request named, once it is done.
func (s *Server) finishedLogin(p *mailauth.Provider, id string) (*oauthLogin, error) {
	l := s.oauthLogins.get(p, id)
	if l == nil {
		return nil, fmt.Errorf("%w: the sign-in expired", errNeedsSignIn{p})
	}
	if v := l.view(); v.Status != "done" {
		return nil, errNeedsSignIn{p}
	}
	return l, nil
}

// rememberOAuthToken keeps a sign-in's refresh token on a saved account, so
// later imports and background sync sign in without asking again.
func (s *Server) rememberOAuthToken(ctx context.Context, profileID int64, l *oauthLogin) {
	rt := l.refreshToken()
	if s.Secret == nil || rt == "" {
		return
	}
	blob, err := s.Secret.Encrypt([]byte(rt))
	if err == nil {
		err = s.Store.SetIMAPProfilePassword(ctx, profileID, blob)
	}
	if err != nil {
		slog.Warn("store oauth token failed", slog.String("provider", l.prov.ID),
			slog.Int64("profile_id", profileID), slog.String("err", err.Error()))
		return
	}
	s.oauthTokens.forget(profileID)
	s.kickIdle()
}

// oauthTokenCache keeps each profile's current access token, so background
// sync and the push connection don't ask the provider for a new one on
// every connection. Its zero value is ready.
type oauthTokenCache struct {
	mu sync.Mutex
	m  map[int64]*mailauth.Token
}

func (c *oauthTokenCache) forget(id int64) {
	c.mu.Lock()
	delete(c.m, id)
	c.mu.Unlock()
}

// profileAccessToken returns an access token for a profile's stored sign-in.
// It refreshes with the stored refresh token when needed and stores the new
// one the provider sends back. A refresh token the provider rejects is
// dropped, so the profile card asks for a new sign-in instead of retrying
// forever.
func (s *Server) profileAccessToken(ctx context.Context, p *mailauth.Provider, profileID int64) (string, error) {
	c := &s.oauthTokens
	c.mu.Lock()
	defer c.mu.Unlock()
	if t := c.m[profileID]; t.Valid() {
		return t.AccessToken, nil
	}
	if s.Secret == nil {
		return "", errors.New("encryptor not configured")
	}
	blob, err := s.Store.GetIMAPProfilePassword(ctx, profileID)
	if err != nil {
		return "", err
	}
	if len(blob) == 0 {
		return "", errNeedsSignIn{p}
	}
	plain, err := s.Secret.Decrypt(blob)
	if err != nil {
		return "", fmt.Errorf("decrypt %s token: %w", p.Name, err)
	}
	old := string(plain)
	t, err := p.Refresh(ctx, old)
	if errors.Is(err, mailauth.ErrExpired) {
		slog.Warn("oauth sign-in expired; profile needs a new sign-in", slog.String("provider", p.ID),
			slog.Int64("profile_id", profileID), slog.String("err", err.Error()))
		if cerr := s.Store.ClearIMAPProfilePassword(context.WithoutCancel(ctx), profileID); cerr != nil {
			slog.Warn("drop expired oauth token failed", slog.String("err", cerr.Error()))
		}
		go s.kickIdle()
		return "", err
	}
	if err != nil {
		return "", err
	}
	if t.RefreshToken != old {
		if nb, err := s.Secret.Encrypt([]byte(t.RefreshToken)); err == nil {
			if err := s.Store.SetIMAPProfilePassword(context.WithoutCancel(ctx), profileID, nb); err != nil {
				slog.Warn("store refreshed oauth token failed", slog.String("provider", p.ID),
					slog.Int64("profile_id", profileID), slog.String("err", err.Error()))
			}
		}
	}
	if c.m == nil {
		c.m = map[int64]*mailauth.Token{}
	}
	c.m[profileID] = t
	return t.AccessToken, nil
}

// oauthProvider returns the provider a profile signs in with, or nil for a
// password profile.
func oauthProvider(p *store.IMAPProfile) *mailauth.Provider {
	if p == nil {
		return nil
	}
	return mailauth.ByID(p.Auth)
}

// errProviderOff is reported for a profile whose provider this build
// doesn't offer: a Google profile with the gmail-oauth experiment off.
func errProviderOff(p *mailauth.Provider) error {
	if p == mailauth.Google {
		return fmt.Errorf("google sign-in is experimental and off: set %s=%s to turn it on",
			experiment.Env, experiment.GmailOAuth)
	}
	return fmt.Errorf("%s sign-in is off in this build", p.Name)
}
