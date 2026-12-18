package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hwhang0917/local-eml/internal/experiment"
	"github.com/hwhang0917/local-eml/internal/mailauth"
	"github.com/hwhang0917/local-eml/internal/netguard"
	"github.com/hwhang0917/local-eml/internal/store"
)

// fakeGoogleToken answers Google's token endpoint.
type fakeGoogleToken struct {
	mu      sync.Mutex
	refresh []string
}

func (f *fakeGoogleToken) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.PostForm.Get("grant_type") == "refresh_token" {
		f.refresh = append(f.refresh, r.PostForm.Get("refresh_token"))
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "GAT2", "expires_in": 3599})
		return
	}
	id := "e30." + b64(`{"email":"me@gmail.com"}`) + ".x"
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "GAT1",
		"refresh_token": "GRT", "expires_in": 3599, "id_token": id})
}

func setupFakeGoogle(t *testing.T, on bool) (*fakeGoogleToken, *Server) {
	t.Helper()
	if on {
		t.Setenv(experiment.Env, experiment.GmailOAuth)
	} else {
		t.Setenv(experiment.Env, "")
	}
	t.Setenv("LOCAL_EML_GOOGLE_CLIENT_ID", "123-abc.apps.googleusercontent.com")
	t.Setenv("LOCAL_EML_GOOGLE_CLIENT_SECRET", "shh")
	f := &fakeGoogleToken{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Cleanup(mailauth.Google.SetEndpointForTest(srv.URL))
	_, s, _ := setupFakeMS(t)
	return f, s
}

// With the experiment off, Google sign-in isn't offered or accepted.
func TestGoogleHiddenWithoutExperiment(t *testing.T) {
	if experiment.Released(experiment.GmailOAuth) {
		t.Skip("gmail-oauth is released")
	}
	_, s := setupFakeGoogle(t, false)
	rec := doJSON(t, s, http.MethodGet, "/api/imap/google", "")
	if !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Fatalf("info: %s", rec.Body)
	}
	if rec := doJSON(t, s, http.MethodPost, "/api/imap/google/login", `{}`); rec.Code != http.StatusNotFound {
		t.Fatalf("login with the experiment off: %d", rec.Code)
	}
	rec = doJSON(t, s, http.MethodPost, "/api/imap/profiles",
		`{"name":"Gmail","username":"me@gmail.com","auth":"google"}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "LOCAL_EML_EXPERIMENTAL") {
		t.Fatalf("save with the experiment off: %d %s", rec.Code, rec.Body)
	}
	// A profile saved while it was on isn't synced, and says why.
	port := 993
	p, err := s.Store.UpsertIMAPProfile(context.Background(), store.IMAPProfile{Name: "G", Host: "imap.gmail.com",
		Port: &port, Username: "me@gmail.com", Auth: store.AuthGoogle, SyncEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	p.HasPassword = true
	if _, err := s.syncConfig(context.Background(), &p); !errors.Is(err, ErrSyncSkipped) {
		t.Fatalf("sync with the experiment off: %v", err)
	}
}

// A browser sign-in with Google, saved on a syncing profile: pinned to
// Gmail's server, the token stored, and refreshed by background sync.
func TestGoogleSignInStoredOnProfile(t *testing.T) {
	f, s := setupFakeGoogle(t, true)
	ctx := context.Background()

	rec := doJSON(t, s, http.MethodGet, "/api/imap/google", "")
	if !strings.Contains(rec.Body.String(), `"configured":true`) || !strings.Contains(rec.Body.String(), `"device":false`) {
		t.Fatalf("info: %s", rec.Body)
	}
	if rec := doJSON(t, s, http.MethodPost, "/api/imap/google/login", `{"mode":"device"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("device mode for Google: %d", rec.Code)
	}
	rec = doJSON(t, s, http.MethodPost, "/api/imap/google/login", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("start: %d %s", rec.Code, rec.Body)
	}
	var start oauthLoginView
	_ = json.Unmarshal(rec.Body.Bytes(), &start)
	au, _ := url.Parse(start.AuthURL)
	if start.Provider != "google" || au.Query().Get("scope") != mailauth.GoogleScopes ||
		strings.Contains(start.AuthURL, "mail.google.com") {
		t.Fatalf("start view %+v", start)
	}
	// Google's redirect back to this computer.
	resp, err := netguard.LoopbackClient(5 * time.Second).Get(au.Query().Get("redirect_uri") +
		"/?code=C&state=" + url.QueryEscape(au.Query().Get("state")))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	done := waitProviderLogin(t, s, "google", start.ID)
	if done.Status != "done" || done.Email != "me@gmail.com" {
		t.Fatalf("login %+v", done)
	}

	// A Google sign-in can't stand in for a Microsoft one, or the reverse.
	rec = doJSON(t, s, http.MethodPost, "/api/imports/imap",
		`{"auth":"microsoft","oauth_login":"`+start.ID+`"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("google sign-in used for microsoft: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s, http.MethodGet, "/api/imap/microsoft/login/"+start.ID, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("google sign-in visible under microsoft: %d", rec.Code)
	}

	rec = doJSON(t, s, http.MethodPost, "/api/imap/profiles",
		`{"name":"Gmail","host":"imap.attacker.example","username":"","auth":"google","sync_enabled":true,"oauth_login":"`+start.ID+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	var saved store.IMAPProfile
	_ = json.Unmarshal(rec.Body.Bytes(), &saved)
	if saved.Host != "imap.gmail.com" || saved.Auth != store.AuthGoogle || saved.Username != "me@gmail.com" || !saved.HasPassword {
		t.Fatalf("saved %+v", saved)
	}

	cfg, err := s.syncConfig(ctx, &saved)
	if err != nil || cfg.Host != "imap.gmail.com" || cfg.Port != 993 || !cfg.Gmail {
		t.Fatalf("sync config %+v %v", cfg, err)
	}
	// Read over the Gmail API: no IMAP push connection is opened for it.
	if _, ok := s.idleTargets(ctx)[saved.ID]; ok {
		t.Error("push watcher planned for a Gmail API profile")
	}
	at, err := cfg.OAuthToken(ctx)
	if err != nil || at != "GAT2" {
		t.Fatalf("access token %q %v", at, err)
	}
	if len(f.refresh) != 1 || f.refresh[0] != "GRT" {
		t.Errorf("refreshes: %q", f.refresh)
	}
	// Google sends no new refresh token: the stored one stays.
	if p, _ := s.Store.GetIMAPProfile(ctx, saved.ID); !p.HasPassword {
		t.Error("refresh token dropped after a refresh")
	}

	rec = doJSON(t, s, http.MethodPost, "/api/imports/imap", `{"username":"me@gmail.com","auth":"google"}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "sign in with Google") {
		t.Fatalf("import without sign-in: %d %s", rec.Code, rec.Body)
	}
}

// On a server the browser can't reach the loopback redirect, so the user
// pastes the failed page's address; it must carry this sign-in's state.
func TestGoogleSignInByPastedAddress(t *testing.T) {
	_, s := setupFakeGoogle(t, true)
	rec := doJSON(t, s, http.MethodPost, "/api/imap/google/login", `{}`)
	var start oauthLoginView
	_ = json.Unmarshal(rec.Body.Bytes(), &start)
	au, _ := url.Parse(start.AuthURL)
	path := "/api/imap/google/login/" + start.ID + "/complete"

	for name, addr := range map[string]string{
		"other state": "http://127.0.0.1:1/?code=C&state=nope",
		"no code":     "http://127.0.0.1:1/?state=" + url.QueryEscape(au.Query().Get("state")),
		"junk":        "hello",
	} {
		b, _ := json.Marshal(map[string]string{"address": addr})
		if rec := doJSON(t, s, http.MethodPost, path, string(b)); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	var v oauthLoginView
	_ = json.Unmarshal(doJSON(t, s, http.MethodGet, "/api/imap/google/login/"+start.ID, "").Body.Bytes(), &v)
	if v.Status != "pending" {
		t.Fatalf("bad paste finished the sign-in: %+v", v)
	}

	b, _ := json.Marshal(map[string]string{"address": "  " + au.Query().Get("redirect_uri") +
		"/?state=" + url.QueryEscape(au.Query().Get("state")) + "&code=C&scope=x  "})
	rec = doJSON(t, s, http.MethodPost, path, string(b))
	var done oauthLoginView
	_ = json.Unmarshal(rec.Body.Bytes(), &done)
	if rec.Code != http.StatusOK || done.Status != "done" || done.Email != "me@gmail.com" {
		t.Fatalf("paste: %d %s", rec.Code, rec.Body)
	}
}
