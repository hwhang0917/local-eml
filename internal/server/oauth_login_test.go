package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hwhang0917/local-eml/internal/importer"
	"github.com/hwhang0917/local-eml/internal/mailauth"
	"github.com/hwhang0917/local-eml/internal/secret"
	"github.com/hwhang0917/local-eml/internal/store"
)

// fakeMS answers Microsoft's device code and token endpoints.
type fakeMS struct {
	mu      sync.Mutex
	reject  bool
	refresh []string // refresh tokens presented
	n       int
}

func (f *fakeMS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/devicecode":
		_ = json.NewEncoder(w).Encode(map[string]any{"device_code": "DC", "user_code": "ABCD",
			"verification_uri": "https://microsoft.com/devicelogin", "expires_in": 60, "interval": 1})
	case "/token":
		if r.PostForm.Get("grant_type") == "refresh_token" {
			f.refresh = append(f.refresh, r.PostForm.Get("refresh_token"))
			if f.reject {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
				return
			}
		}
		f.n++
		claims := `{"email":"me@outlook.com"}`
		id := "e30." + strings.TrimRight(b64(claims), "=") + ".x"
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "AT" + itoa(f.n),
			"refresh_token": "RT" + itoa(f.n), "expires_in": 3600, "id_token": id})
	}
}

func setupFakeMS(t *testing.T) (*fakeMS, *Server, *secret.Encryptor) {
	t.Helper()
	t.Setenv("LOCAL_EML_MS_CLIENT_ID", "11111111-2222-3333-4444-555555555555")
	f := &fakeMS{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Cleanup(mailauth.Microsoft.SetEndpointForTest(srv.URL))
	s, p := newDriftServer(t)
	enc, err := secret.Open(p.KeyFile())
	if err != nil {
		t.Fatal(err)
	}
	s.Secret = enc
	return f, s, enc
}

func waitLogin(t *testing.T, s *Server, id string) oauthLoginView {
	t.Helper()
	return waitProviderLogin(t, s, "microsoft", id)
}

func waitProviderLogin(t *testing.T, s *Server, provider, id string) oauthLoginView {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		rec := doJSON(t, s, http.MethodGet, "/api/imap/"+provider+"/login/"+id, "")
		var v oauthLoginView
		_ = json.Unmarshal(rec.Body.Bytes(), &v)
		if v.Status != "pending" {
			return v
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("sign-in never finished")
	return oauthLoginView{}
}

// A device-code sign-in, saved on a syncing profile, is stored encrypted and
// only ever used against Microsoft's own IMAP server.
func TestMicrosoftSignInStoredOnProfile(t *testing.T) {
	f, s, enc := setupFakeMS(t)
	ctx := context.Background()

	rec := doJSON(t, s, http.MethodPost, "/api/imap/microsoft/login", `{"mode":"device"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("start: %d %s", rec.Code, rec.Body)
	}
	var start oauthLoginView
	_ = json.Unmarshal(rec.Body.Bytes(), &start)
	if start.UserCode != "ABCD" || start.VerificationURI == "" {
		t.Fatalf("start view %+v", start)
	}
	done := waitLogin(t, s, start.ID)
	if done.Status != "done" || done.Email != "me@outlook.com" {
		t.Fatalf("login %+v", done)
	}
	if strings.Contains(rec.Body.String(), `"RT`) || strings.Contains(rec.Body.String(), "refresh_token") {
		t.Fatalf("tokens leaked to the page: %s", rec.Body)
	}

	// The page sends any host; a Microsoft profile is saved on Microsoft's.
	rec = doJSON(t, s, http.MethodPost, "/api/imap/profiles",
		`{"name":"Outlook","host":"imap.attacker.example","username":"","auth":"microsoft","sync_enabled":true,"ms_login":"`+start.ID+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	var saved store.IMAPProfile
	_ = json.Unmarshal(rec.Body.Bytes(), &saved)
	if saved.Host != mailauth.Microsoft.IMAPHost || saved.Auth != store.AuthMicrosoft || saved.Username != "me@outlook.com" || !saved.HasPassword {
		t.Fatalf("saved %+v", saved)
	}
	blob, _ := s.Store.GetIMAPProfilePassword(ctx, saved.ID)
	plain, err := enc.Decrypt(blob)
	if err != nil || string(plain) != "RT1" {
		t.Fatalf("stored token %q %v", plain, err)
	}

	// The stored sign-in never goes to another server, user or method.
	for name, tc := range map[string]struct {
		cfg  importer.IMAPConfig
		auth imapAuthBody
	}{
		"host":     {importer.IMAPConfig{Host: "imap.attacker.example"}, imapAuthBody{}},
		"user":     {importer.IMAPConfig{Username: "someone@else.com"}, imapAuthBody{}},
		"password": {importer.IMAPConfig{Host: "imap.attacker.example"}, imapAuthBody{Auth: store.AuthPassword}},
	} {
		cfg, _, err := s.resolveIMAPConfig(ctx, saved.ID, tc.cfg, tc.auth)
		if name == "host" {
			// Host is pinned to Microsoft's server, so the token is fine here.
			if err != nil || cfg.Host != mailauth.Microsoft.IMAPHost || cfg.OAuthToken == nil {
				t.Errorf("host override: cfg=%+v err=%v", cfg, err)
			}
			continue
		}
		if cfg.OAuthToken != nil || cfg.Password != "" {
			t.Errorf("%s: stored sign-in handed out: cfg=%+v err=%v", name, cfg, err)
		}
	}

	// Background sync refreshes with the stored token and keeps the new one.
	cfg, err := s.syncConfig(ctx, &saved)
	if err != nil || cfg.Host != mailauth.Microsoft.IMAPHost || cfg.Port != mailauth.Microsoft.IMAPPort {
		t.Fatalf("sync config %+v %v", cfg, err)
	}
	at, err := cfg.OAuthToken(ctx)
	if err != nil || at != "AT2" {
		t.Fatalf("access token %q %v", at, err)
	}
	if at2, _ := cfg.OAuthToken(ctx); at2 != at {
		t.Errorf("token not cached: %q then %q", at, at2)
	}
	blob, _ = s.Store.GetIMAPProfilePassword(ctx, saved.ID)
	if plain, _ := enc.Decrypt(blob); string(plain) != "RT2" {
		t.Errorf("rotated token not stored: %q", plain)
	}
	if len(f.refresh) != 1 || f.refresh[0] != "RT1" {
		t.Errorf("refreshes: %q", f.refresh)
	}

	// The card's sync switch sends no auth; the sign-in method stays.
	rec = doJSON(t, s, http.MethodPost, "/api/imap/profiles",
		`{"name":"Outlook","host":"outlook.office365.com","port":993,"username":"me@outlook.com","sync_enabled":true}`)
	_ = json.Unmarshal(rec.Body.Bytes(), &saved)
	if saved.Auth != store.AuthMicrosoft || !saved.HasPassword {
		t.Fatalf("toggle changed the profile: %+v", saved)
	}

	// Microsoft turns the token down: it's dropped and the card asks again.
	s.oauthTokens.forget(saved.ID)
	f.reject = true
	if _, err := cfg.OAuthToken(ctx); !errors.Is(err, mailauth.ErrExpired) {
		t.Fatalf("err = %v, want ErrExpired", err)
	}
	p, _ := s.Store.GetIMAPProfile(ctx, saved.ID)
	if p.HasPassword {
		t.Fatal("expired token kept")
	}
	if _, err := s.syncConfig(ctx, p); !errors.Is(err, ErrSyncSkipped) {
		t.Fatalf("sync after expiry: %v", err)
	}
}

func TestMicrosoftImportNeedsSignIn(t *testing.T) {
	_, s, _ := setupFakeMS(t)
	rec := doJSON(t, s, http.MethodPost, "/api/imports/imap",
		`{"username":"me@outlook.com","auth":"microsoft"}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "sign in with Microsoft") {
		t.Fatalf("import without sign-in: %d %s", rec.Code, rec.Body)
	}
	rec = doJSON(t, s, http.MethodPost, "/api/imports/imap",
		`{"username":"me@outlook.com","auth":"microsoft","ms_login":"nope"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown sign-in: %d %s", rec.Code, rec.Body)
	}
}

// Switching a profile between password and Microsoft drops what was stored
// for the old method: a refresh token is no password.
func TestSwitchingAuthDropsStoredSecret(t *testing.T) {
	_, s, enc := setupFakeMS(t)
	ctx := context.Background()
	port := 993
	p, err := s.Store.UpsertIMAPProfile(ctx, store.IMAPProfile{Name: "A", Host: "outlook.office365.com",
		Port: &port, Username: "me@outlook.com", SyncEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	blob, _ := enc.Encrypt([]byte("hunter2"))
	_ = s.Store.SetIMAPProfilePassword(ctx, p.ID, blob)
	rec := doJSON(t, s, http.MethodPost, "/api/imap/profiles",
		`{"name":"A","username":"me@outlook.com","auth":"microsoft","sync_enabled":true}`)
	var saved store.IMAPProfile
	_ = json.Unmarshal(rec.Body.Bytes(), &saved)
	if saved.Auth != store.AuthMicrosoft || saved.HasPassword {
		t.Fatalf("after switch: %+v", saved)
	}
}

func b64(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

func itoa(n int) string { return strconv.Itoa(n) }

// A saved sign-in account keeps its refresh token with sync off, so it can
// import again without signing in; turning sync off keeps it too. A
// password account still drops its password.
func TestSignInKeptWithoutSync(t *testing.T) {
	_, s, _ := setupFakeMS(t)
	ctx := context.Background()

	rec := doJSON(t, s, http.MethodPost, "/api/imap/microsoft/login", `{"mode":"device"}`)
	var start oauthLoginView
	_ = json.Unmarshal(rec.Body.Bytes(), &start)
	if done := waitLogin(t, s, start.ID); done.Status != "done" {
		t.Fatalf("login %+v", done)
	}
	rec = doJSON(t, s, http.MethodPost, "/api/imap/profiles",
		`{"name":"Outlook","host":"","username":"","auth":"microsoft","oauth_login":"`+start.ID+`"}`)
	var saved store.IMAPProfile
	_ = json.Unmarshal(rec.Body.Bytes(), &saved)
	if saved.SyncEnabled || !saved.HasPassword {
		t.Fatalf("sync-off save: %+v", saved)
	}
	cfg, _, err := s.resolveIMAPConfig(ctx, saved.ID, importer.IMAPConfig{}, imapAuthBody{})
	if err != nil || cfg.OAuthToken == nil {
		t.Fatalf("import with stored sign-in: cfg=%+v err=%v", cfg, err)
	}

	// Sync on, then off from the card: the sign-in stays.
	for _, on := range []string{"true", "false"} {
		rec = doJSON(t, s, http.MethodPost, "/api/imap/profiles",
			`{"name":"Outlook","host":"outlook.office365.com","port":993,"username":"me@outlook.com","sync_enabled":`+on+`}`)
		_ = json.Unmarshal(rec.Body.Bytes(), &saved)
		if !saved.HasPassword {
			t.Fatalf("sync %s dropped the sign-in: %+v", on, saved)
		}
	}

	// A password account turned off still forgets its password.
	port := 993
	p, _ := s.Store.UpsertIMAPProfile(ctx, store.IMAPProfile{Name: "Pw", Host: "imap.example.com",
		Port: &port, Username: "me", SyncEnabled: true})
	_ = s.Store.SetIMAPProfilePassword(ctx, p.ID, []byte("x"))
	p.SyncEnabled = false
	if _, err := s.Store.UpsertIMAPProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Store.GetIMAPProfile(ctx, p.ID); got.HasPassword {
		t.Fatal("password kept with sync off")
	}
}
