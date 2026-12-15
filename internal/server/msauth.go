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

	"github.com/hwhang0917/local-eml/internal/msauth"
	"github.com/hwhang0917/local-eml/internal/store"
)

// Microsoft sign-in for IMAP import (Outlook.com, Hotmail, Microsoft 365).
//
// The page starts a sign-in (POST /api/imap/microsoft/login), opens the
// Microsoft page or shows the device code, and polls the sign-in until it is
// done. An import, folder scan or profile save then names the sign-in by id
// (ms_login) instead of sending a password. The tokens stay in this process;
// only a profile with background sync keeps its refresh token, encrypted
// where a password would be.

const (
	// msLoginPending is how long a started sign-in waits for the user.
	msLoginPending = 10 * time.Minute
	// msLoginKeep is how long a finished sign-in can be used by the form
	// (scan folders, then import) before it has to be done again.
	msLoginKeep = time.Hour
)

type msLogin struct {
	id      string
	mode    string
	authURL string
	// Device code sign-in only.
	userCode  string
	verifyURI string

	cancel context.CancelFunc

	mu      sync.Mutex
	status  string // pending, done, error
	err     string
	token   *msauth.Token
	expires time.Time
}

type msLoginView struct {
	ID              string `json:"id"`
	Mode            string `json:"mode"`
	Status          string `json:"status"`
	Error           string `json:"error,omitempty"`
	Email           string `json:"email,omitempty"`
	AuthURL         string `json:"auth_url,omitempty"`
	UserCode        string `json:"user_code,omitempty"`
	VerificationURI string `json:"verification_uri,omitempty"`
}

func (l *msLogin) view() msLoginView {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := msLoginView{ID: l.id, Mode: l.mode, Status: l.status, Error: l.err,
		AuthURL: l.authURL, UserCode: l.userCode, VerificationURI: l.verifyURI}
	if l.token != nil {
		v.Email = l.token.Email
	}
	return v
}

func (l *msLogin) finish(t *msauth.Token, err error) {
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
	l.expires = time.Now().Add(msLoginKeep)
}

// accessToken returns a current access token for the signed-in account,
// refreshing it in memory when it runs out.
func (l *msLogin) accessToken(ctx context.Context) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.token == nil {
		return "", errors.New("microsoft sign-in is not finished")
	}
	if l.token.Valid() {
		return l.token.AccessToken, nil
	}
	t, err := msauth.Refresh(ctx, l.token.RefreshToken)
	if err != nil {
		return "", err
	}
	t.Email = l.token.Email
	l.token = t
	return t.AccessToken, nil
}

func (l *msLogin) refreshToken() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.token == nil {
		return ""
	}
	return l.token.RefreshToken
}

// msLoginSet holds the sign-ins of this process. Its zero value is ready.
type msLoginSet struct {
	mu sync.Mutex
	m  map[string]*msLogin
}

func (set *msLoginSet) add(l *msLogin) {
	set.mu.Lock()
	defer set.mu.Unlock()
	set.sweepLocked()
	if set.m == nil {
		set.m = map[string]*msLogin{}
	}
	set.m[l.id] = l
}

func (set *msLoginSet) get(id string) *msLogin {
	set.mu.Lock()
	defer set.mu.Unlock()
	set.sweepLocked()
	return set.m[id]
}

func (set *msLoginSet) remove(id string) {
	set.mu.Lock()
	l := set.m[id]
	delete(set.m, id)
	set.mu.Unlock()
	if l != nil {
		l.cancel()
	}
}

// sweepLocked drops sign-ins past their time, so tokens don't sit in memory
// longer than the form can use them.
func (set *msLoginSet) sweepLocked() {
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

// handleMicrosoftInfo tells the page whether this build can sign in to
// Microsoft, and where a Microsoft mailbox is read.
func (s *Server) handleMicrosoftInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"configured": msauth.Configured(),
		"host":       msauth.IMAPHost,
		"port":       msauth.IMAPPort,
	})
}

// handleMicrosoftLogin starts a sign-in: mode "browser" (the default) opens
// Microsoft's page and waits for its redirect to this computer; mode
// "device" gets a code to type on another device.
func (s *Server) handleMicrosoftLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode      string `json:"mode"`
		LoginHint string `json:"login_hint"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !msauth.Configured() {
		http.Error(w, msauth.ErrNotConfigured.Error(), http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), msLoginPending)
	l := &msLogin{
		id:      msauth.RandomString(18),
		status:  "pending",
		cancel:  cancel,
		expires: time.Now().Add(msLoginPending),
	}
	switch body.Mode {
	case "device":
		l.mode = "device"
		dc, err := msauth.StartDevice(r.Context())
		if err != nil {
			cancel()
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		l.userCode, l.verifyURI = dc.UserCode, dc.VerificationURI
		go func() {
			defer cancel()
			l.finish(msauth.PollDevice(ctx, dc))
		}()
	case "", "browser":
		l.mode = "browser"
		b, err := msauth.StartBrowser(strings.TrimSpace(body.LoginHint))
		if err != nil {
			cancel()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		l.authURL = b.URL
		go func() {
			defer cancel()
			defer b.Close()
			l.finish(b.Wait(ctx))
		}()
	default:
		cancel()
		http.Error(w, "mode must be browser or device", http.StatusBadRequest)
		return
	}
	s.msLogins.add(l)
	slog.Info("microsoft sign-in started", slog.String("mode", l.mode))
	writeJSON(w, http.StatusOK, l.view())
}

func (s *Server) handleMicrosoftLoginStatus(w http.ResponseWriter, r *http.Request) {
	l := s.msLogins.get(chi.URLParam(r, "id"))
	if l == nil {
		http.Error(w, "sign-in not found or expired", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, l.view())
}

func (s *Server) handleMicrosoftLoginCancel(w http.ResponseWriter, r *http.Request) {
	s.msLogins.remove(chi.URLParam(r, "id"))
	w.WriteHeader(http.StatusNoContent)
}

// errNeedsMicrosoftSignIn is what an import or scan of a Microsoft account
// reports when it has neither a finished sign-in nor a stored token.
var errNeedsMicrosoftSignIn = errors.New("sign in with Microsoft first")

// finishedMSLogin returns the sign-in the request named, once it is done.
func (s *Server) finishedMSLogin(id string) (*msLogin, error) {
	l := s.msLogins.get(id)
	if l == nil {
		return nil, fmt.Errorf("%w: the sign-in expired", errNeedsMicrosoftSignIn)
	}
	if v := l.view(); v.Status != "done" {
		return nil, errNeedsMicrosoftSignIn
	}
	return l, nil
}

// rememberMSToken keeps a sign-in's refresh token on a sync-enabled profile
// so background sync can sign in later, the way a password is kept.
func (s *Server) rememberMSToken(ctx context.Context, profileID int64, l *msLogin) {
	rt := l.refreshToken()
	if s.Secret == nil || rt == "" {
		return
	}
	blob, err := s.Secret.Encrypt([]byte(rt))
	if err == nil {
		err = s.Store.SetIMAPProfilePassword(ctx, profileID, blob)
	}
	if err != nil {
		slog.Warn("store microsoft token failed",
			slog.Int64("profile_id", profileID), slog.String("err", err.Error()))
		return
	}
	s.msTokens.forget(profileID)
	s.kickIdle()
}

// msTokenCache keeps each profile's current access token, so background
// sync and the push connection don't ask Microsoft for a new one on every
// connection. Its zero value is ready.
type msTokenCache struct {
	mu sync.Mutex
	m  map[int64]*msauth.Token
}

func (c *msTokenCache) forget(id int64) {
	c.mu.Lock()
	delete(c.m, id)
	c.mu.Unlock()
}

// profileAccessToken returns an access token for a profile's stored sign-in.
// It refreshes with the stored refresh token when needed and stores the new
// one Microsoft sends back. A refresh token Microsoft rejects is dropped,
// so the profile card asks for a new sign-in instead of retrying forever.
func (s *Server) profileAccessToken(ctx context.Context, profileID int64) (string, error) {
	c := &s.msTokens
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
		return "", errNeedsMicrosoftSignIn
	}
	plain, err := s.Secret.Decrypt(blob)
	if err != nil {
		return "", fmt.Errorf("decrypt microsoft token: %w", err)
	}
	old := string(plain)
	t, err := msauth.Refresh(ctx, old)
	if errors.Is(err, msauth.ErrExpired) {
		slog.Warn("microsoft sign-in expired; profile needs a new sign-in",
			slog.Int64("profile_id", profileID), slog.String("err", err.Error()))
		if cerr := s.Store.ClearIMAPProfilePassword(context.WithoutCancel(ctx), profileID); cerr != nil {
			slog.Warn("drop expired microsoft token failed", slog.String("err", cerr.Error()))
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
				slog.Warn("store refreshed microsoft token failed",
					slog.Int64("profile_id", profileID), slog.String("err", err.Error()))
			}
		}
	}
	if c.m == nil {
		c.m = map[int64]*msauth.Token{}
	}
	c.m[profileID] = t
	return t.AccessToken, nil
}

// isMicrosoft reports whether a profile signs in with a Microsoft account.
func isMicrosoft(p *store.IMAPProfile) bool {
	return p != nil && p.Auth == store.AuthMicrosoft
}
