package mailauth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hwhang0917/local-eml/internal/experiment"
	"github.com/hwhang0917/local-eml/internal/netguard"
)

// fakeGoogle answers /token like Google's token endpoint.
type fakeGoogle struct {
	mu     sync.Mutex
	forms  []url.Values
	reject bool
}

func (f *fakeGoogle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forms = append(f.forms, r.PostForm)
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path != "/token" {
		http.NotFound(w, r)
		return
	}
	if r.PostForm.Get("client_secret") != "shh" {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_client"})
		return
	}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "GAT", "refresh_token": "GRT", "expires_in": 3599,
			"id_token": idToken(map[string]string{"email": "me@gmail.com"}),
		})
	case "refresh_token":
		if f.reject {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant", "error_description": "Token has been expired or revoked."})
			return
		}
		// Google doesn't send a new refresh token on refresh.
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "GAT2", "expires_in": 3599})
	}
}

func setupGoogle(t *testing.T) *fakeGoogle {
	t.Helper()
	t.Setenv(experiment.Env, experiment.GmailOAuth)
	t.Setenv(Google.clientIDEnv, "123-abc.apps.googleusercontent.com")
	t.Setenv(Google.clientSecretEnv, "shh")
	f := &fakeGoogle{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Cleanup(Google.SetEndpointForTest(srv.URL))
	return f
}

// Google stays off until the experiment is on and a client is set.
func TestGoogleGated(t *testing.T) {
	t.Setenv(Google.clientIDEnv, "123-abc.apps.googleusercontent.com")
	t.Setenv(Google.clientSecretEnv, "shh")
	t.Setenv(experiment.Env, "")
	if !experiment.Released(experiment.GmailOAuth) {
		if Google.Enabled() || Google.Configured() {
			t.Fatal("Google on without the experiment")
		}
		if _, err := Google.StartBrowser(""); !errors.Is(err, ErrNotConfigured) {
			t.Fatalf("StartBrowser err = %v, want ErrNotConfigured", err)
		}
	}
	t.Setenv(experiment.Env, experiment.GmailOAuth)
	if !Google.Configured() {
		t.Fatal("Google off with the experiment and a client")
	}
	t.Setenv(Google.clientSecretEnv, "")
	if GoogleClientSecret == "" && Google.Configured() {
		t.Fatal("Google on without a client secret")
	}
	if Google.SupportsDevice() {
		t.Fatal("Google's device flow doesn't allow the Gmail scope")
	}
	if _, err := Google.StartDevice(context.Background()); err == nil {
		t.Fatal("StartDevice worked for Google")
	}
}

func TestGoogleAuthCodeURL(t *testing.T) {
	setupGoogle(t)
	p := NewPKCE()
	u, _ := url.Parse(Google.AuthCodeURL("http://127.0.0.1:1234", "st", p, ""))
	q := u.Query()
	want := map[string]string{
		"client_id": "123-abc.apps.googleusercontent.com", "scope": "https://www.googleapis.com/auth/gmail.readonly openid email",
		"access_type": "offline", "prompt": "consent select_account", "code_challenge_method": "S256",
		"redirect_uri": "http://127.0.0.1:1234",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if q.Has("client_secret") || q.Has("response_mode") {
		t.Errorf("unexpected parameters in %s", u)
	}
}

func TestGoogleBrowserSignIn(t *testing.T) {
	f := setupGoogle(t)
	b, err := Google.StartBrowser("me@gmail.com")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	au, _ := url.Parse(b.URL)
	redirect := au.Query().Get("redirect_uri")
	if !strings.HasPrefix(redirect, "http://127.0.0.1:") || au.Query().Get("login_hint") != "me@gmail.com" {
		t.Fatalf("auth url %s", b.URL)
	}
	resp, err := netguard.LoopbackClient(5 * time.Second).Get(redirect + "/?code=C&scope=x&state=" + url.QueryEscape(au.Query().Get("state")))
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("callback %d: %s", resp.StatusCode, page)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tok, err := b.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "GAT" || tok.RefreshToken != "GRT" || tok.Email != "me@gmail.com" {
		t.Fatalf("token %+v", tok)
	}
	last := f.forms[len(f.forms)-1]
	if last.Get("code_verifier") == "" || last.Get("redirect_uri") != redirect || last.Has("scope") {
		t.Fatalf("token request %v", last)
	}
}

func TestGoogleRefresh(t *testing.T) {
	f := setupGoogle(t)
	tok, err := Google.Refresh(context.Background(), "GRT")
	if err != nil || tok.AccessToken != "GAT2" || tok.RefreshToken != "GRT" {
		t.Fatalf("refresh keeps the refresh token: %+v %v", tok, err)
	}
	f.reject = true
	_, err = Google.Refresh(context.Background(), "GRT")
	if !errors.Is(err, ErrExpired) || !strings.HasPrefix(err.Error(), "google sign-in") {
		t.Fatalf("err = %v, want google ErrExpired", err)
	}
}

func TestByID(t *testing.T) {
	if ByID("google") != Google || ByID("microsoft") != Microsoft || ByID("password") != nil || ByID("") != nil {
		t.Fatal("ByID")
	}
}

// The built-in client is used when no override is set.
func TestGoogleBuiltInClient(t *testing.T) {
	t.Setenv(experiment.Env, experiment.GmailOAuth)
	t.Setenv(Google.clientIDEnv, "")
	t.Setenv(Google.clientSecretEnv, "")
	old := GoogleClientSecret
	GoogleClientSecret = "built-in" // what -ldflags -X sets in a release build
	t.Cleanup(func() { GoogleClientSecret = old })
	if Google.ClientID() != GoogleClientID || Google.clientSecret() != "built-in" || !Google.Configured() {
		t.Fatal("built-in Google client not used")
	}
}
