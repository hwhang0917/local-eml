package mailauth

import (
	"context"
	"encoding/base64"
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

	"github.com/hwhang0917/local-eml/internal/netguard"
)

func idToken(claims map[string]string) string {
	b, _ := json.Marshal(claims)
	return "e30." + base64.RawURLEncoding.EncodeToString(b) + ".sig"
}

// fakeMicrosoft answers /token and /devicecode like Microsoft's endpoint.
type fakeMicrosoft struct {
	mu       sync.Mutex
	forms    []url.Values
	pending  int // device polls answered authorization_pending
	rejectRT bool
	noRotate bool
}

func (f *fakeMicrosoft) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forms = append(f.forms, r.PostForm)
	w.Header().Set("Content-Type", "application/json")
	fail := func(code string) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "error_description": "AADSTS0: " + code + "\r\nTrace ID: x"})
	}
	ok := func(rt string) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "AT", "refresh_token": rt, "expires_in": 3600,
			"id_token": idToken(map[string]string{"email": "me@outlook.com"}),
		})
	}
	switch r.URL.Path {
	case "/devicecode":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"device_code": "DC", "user_code": "ABCD-EFGH",
			"verification_uri": "https://microsoft.com/devicelogin", "expires_in": 900, "interval": 0,
		})
	case "/token":
		switch r.PostForm.Get("grant_type") {
		case "authorization_code":
			if r.PostForm.Get("code") != "CODE" || len(r.PostForm.Get("code_verifier")) < 43 {
				fail("invalid_grant")
				return
			}
			ok("RT1")
		case "refresh_token":
			if f.rejectRT {
				fail("invalid_grant")
				return
			}
			if f.noRotate {
				ok("")
				return
			}
			ok("RT2")
		case "urn:ietf:params:oauth:grant-type:device_code":
			if f.pending > 0 {
				f.pending--
				fail("authorization_pending")
				return
			}
			ok("RT-dev")
		}
	default:
		http.NotFound(w, r)
	}
}

func setup(t *testing.T) *fakeMicrosoft {
	t.Helper()
	t.Setenv(Microsoft.clientIDEnv, "11111111-2222-3333-4444-555555555555")
	f := &fakeMicrosoft{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Cleanup(Microsoft.SetEndpointForTest(srv.URL))
	return f
}

func TestMicrosoftConfiguredByDefault(t *testing.T) {
	t.Setenv(Microsoft.clientIDEnv, "")
	if !Microsoft.Configured() || Microsoft.ClientID() != MicrosoftClientID {
		t.Fatal("the built-in Microsoft client ID isn't used")
	}
}

func TestAuthCodeURL(t *testing.T) {
	t.Setenv(Microsoft.clientIDEnv, "cid")
	p := NewPKCE()
	u, err := url.Parse(Microsoft.AuthCodeURL("http://localhost:1234", "st", p, "me@outlook.com"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	want := map[string]string{
		"client_id": "cid", "redirect_uri": "http://localhost:1234", "state": "st",
		"code_challenge": p.Challenge, "code_challenge_method": "S256",
		"scope": Microsoft.Scopes, "prompt": "select_account", "login_hint": "me@outlook.com", "response_type": "code",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	// The IMAP permission must be asked for in the request itself: a new
	// directory has no Exchange Online, so it can't be preconfigured.
	if !strings.Contains(q.Get("scope"), "https://outlook.office.com/IMAP.AccessAsUser.All") ||
		!strings.Contains(q.Get("scope"), "offline_access") {
		t.Errorf("scope %q lacks IMAP or offline_access", q.Get("scope"))
	}
	if len(p.Verifier) < 43 {
		t.Errorf("verifier too short: %d", len(p.Verifier))
	}
}

func TestBrowserSignIn(t *testing.T) {
	f := setup(t)
	b, err := Microsoft.StartBrowser("")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	au, _ := url.Parse(b.URL)
	state := au.Query().Get("state")
	redirect := au.Query().Get("redirect_uri")
	if !strings.HasPrefix(redirect, "http://localhost:") {
		t.Fatalf("redirect %q", redirect)
	}
	local := strings.Replace(redirect, "localhost", "127.0.0.1", 1)
	cl := netguard.LoopbackClient(5 * time.Second)

	// A wrong state is refused and doesn't end the sign-in.
	resp, err := cl.Get(local + "/?code=CODE&state=nope")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("wrong state: %d", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, local+"/?code=CODE&state="+url.QueryEscape(state), nil)
	req.Header.Set("Accept-Language", "ko-KR,ko;q=0.9")
	resp, err = cl.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(page), "로그인했습니다") {
		t.Fatalf("callback %d: %s", resp.StatusCode, page)
	}
	// The tab names the app and shows its icon, and the CSP lets that inline
	// icon load.
	if !strings.Contains(string(page), "<title>로그인했습니다 · Local Eml</title>") ||
		!strings.Contains(string(page), `<link rel="icon" type="image/png" sizes="32x32" href="data:image/png;base64,iVBOR`) {
		t.Fatalf("title or icon missing: %s", page)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "img-src data:") {
		t.Fatalf("CSP %q blocks the icon", csp)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tok, err := b.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "AT" || tok.RefreshToken != "RT1" || tok.Email != "me@outlook.com" || !tok.Valid() {
		t.Fatalf("token %+v", tok)
	}
	last := f.forms[len(f.forms)-1]
	if last.Get("redirect_uri") != redirect || last.Get("code_verifier") == "" {
		t.Fatalf("token request %v", last)
	}
}

func TestBrowserSignInDenied(t *testing.T) {
	setup(t)
	b, err := Microsoft.StartBrowser("")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	au, _ := url.Parse(b.URL)
	local := strings.Replace(au.Query().Get("redirect_uri"), "localhost", "127.0.0.1", 1)
	resp, err := netguard.LoopbackClient(5 * time.Second).Get(local + "/?error=access_denied&error_description=no&state=" +
		url.QueryEscape(au.Query().Get("state")))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if _, err := b.Wait(context.Background()); err == nil || !strings.Contains(err.Error(), "access_denied") {
		t.Fatalf("err = %v", err)
	}
}

func TestRefresh(t *testing.T) {
	f := setup(t)
	tok, err := Microsoft.Refresh(context.Background(), "RT1")
	if err != nil || tok.RefreshToken != "RT2" {
		t.Fatalf("rotate: %+v %v", tok, err)
	}
	f.noRotate = true
	tok, err = Microsoft.Refresh(context.Background(), "RT1")
	if err != nil || tok.RefreshToken != "RT1" {
		t.Fatalf("no rotation keeps the old token: %+v %v", tok, err)
	}
	f.rejectRT = true
	_, err = Microsoft.Refresh(context.Background(), "RT1")
	if !errors.Is(err, ErrExpired) {
		t.Fatalf("err = %v, want ErrExpired", err)
	}
	if strings.Contains(err.Error(), "Trace ID") {
		t.Errorf("error keeps Microsoft's trace lines: %v", err)
	}
}

func TestDeviceCode(t *testing.T) {
	f := setup(t)
	f.pending = 2
	dc, err := Microsoft.StartDevice(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if dc.UserCode != "ABCD-EFGH" {
		t.Fatalf("code %+v", dc)
	}
	dc.Interval = time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tok, err := Microsoft.PollDevice(ctx, dc)
	if err != nil || tok.RefreshToken != "RT-dev" {
		t.Fatalf("poll: %+v %v", tok, err)
	}
}

func TestOfflineRefused(t *testing.T) {
	setup(t)
	netguard.SetOffline(true)
	defer netguard.SetOffline(false)
	if _, err := Microsoft.Refresh(context.Background(), "RT1"); !errors.Is(err, netguard.ErrOffline) {
		t.Fatalf("err = %v, want ErrOffline", err)
	}
}

func TestEmailFromIDToken(t *testing.T) {
	cases := map[string]string{
		idToken(map[string]string{"email": "a@outlook.com"}):                       "a@outlook.com",
		idToken(map[string]string{"preferred_username": "b@contoso.com"}):          "b@contoso.com",
		idToken(map[string]string{"preferred_username": "nope", "upn": "c@x.com"}): "c@x.com",
		"garbage": "",
	}
	for in, want := range cases {
		if got := emailFromIDToken(in); got != want {
			t.Errorf("emailFromIDToken = %q, want %q", got, want)
		}
	}
}
