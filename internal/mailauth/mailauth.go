// Package mailauth signs in to a mail provider's account with OAuth 2.0 so
// IMAP import can read the mailbox without a password.
//
// Microsoft (Outlook.com, Hotmail, Microsoft 365) no longer accepts a
// password over IMAP, and Google prefers a sign-in to an app password. The
// app asks the provider for a token that lets it read mail over IMAP and
// logs in with SASL XOAUTH2. The password never reaches Local Eml.
//
// Local Eml is an installed app ("public client", RFC 8252). Two ways to
// sign in:
//
//   - Browser: authorization code with PKCE (RFC 7636) and a redirect to a
//     loopback address on this computer.
//   - Device code (RFC 8628), where the provider allows it for mail: a short
//     code to type on the provider's site from any device, for a copy
//     running without a browser on the same computer. Microsoft only;
//     Google's device flow doesn't allow the Gmail scope.
//
// Every request goes through netguard, so Offline mode refuses it.
package mailauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/hwhang0917/local-eml/internal/netguard"
)

// placeholderClientID marks a build that has no app registered yet.
const placeholderClientID = "00000000-0000-0000-0000-000000000000"

// Provider is one mail provider's OAuth set-up.
type Provider struct {
	// ID is the profile's sign-in method in the store ("microsoft",
	// "google") and the API path segment.
	ID string
	// Name is how errors name it: "microsoft sign-in: ...".
	Name string

	authURL, tokenURL, deviceURL string
	// revokeURL ends a grant from the app's side (RFC 7009). Empty when the
	// provider has none: Microsoft only lets the user remove an app's
	// access themselves (ManageAccessURLs).
	revokeURL string

	// Scopes asked for.
	Scopes string

	defaultClientID string
	clientIDEnv     string
	// A desktop app's "client secret" (Google) isn't secret: it ships in
	// every copy. Google asks for it anyway.
	// defaultClientSecret points at a variable a release build sets with
	// -ldflags -X, so it is read when used, not when the provider is made.
	defaultClientSecret *string
	clientSecretEnv     string

	// scopeOnToken sends scope on token requests too (Microsoft needs it).
	scopeOnToken bool
	// authParams are extra query parameters for the sign-in page.
	authParams url.Values
	// redirectHost is the loopback name the redirect goes to.
	redirectHost string

	// IMAPHost and IMAPPort are where the mailbox is read. A token is only
	// ever sent here.
	IMAPHost string
	IMAPPort int

	// enabled, when set, gates the provider (an experiment not released).
	enabled func() bool
}

// ClientID returns the client ID in use: the environment override, else the
// built-in one.
func (p *Provider) ClientID() string {
	if v := strings.TrimSpace(os.Getenv(p.clientIDEnv)); v != "" {
		return v
	}
	return p.defaultClientID
}

func (p *Provider) clientSecret() string {
	if p.clientSecretEnv != "" {
		if v := strings.TrimSpace(os.Getenv(p.clientSecretEnv)); v != "" {
			return v
		}
	}
	if p.defaultClientSecret != nil {
		return *p.defaultClientSecret
	}
	return ""
}

// Enabled reports whether the provider is offered at all. A provider behind
// an experiment is off until the experiment is turned on.
func (p *Provider) Enabled() bool { return p.enabled == nil || p.enabled() }

// Configured reports whether this build can sign in with the provider: it
// is enabled and has a client ID (and a client secret where it needs one).
func (p *Provider) Configured() bool {
	if !p.Enabled() {
		return false
	}
	id := p.ClientID()
	if id == "" || id == placeholderClientID {
		return false
	}
	return p.clientSecretEnv == "" || p.clientSecret() != ""
}

// SupportsDevice reports whether the provider has a device code sign-in.
func (p *Provider) SupportsDevice() bool { return p.deviceURL != "" }

func (p *Provider) label() string { return p.Name + " sign-in" }

func (p *Provider) notConfigured() error {
	return fmt.Errorf("%s: %w", p.label(), ErrNotConfigured)
}

// ErrNotConfigured is returned when the provider has no client ID set, or
// is an experiment that is off.
var ErrNotConfigured = errors.New("not set up in this build")

// ErrExpired means the refresh token no longer works: the user changed their
// password, revoked the app, or didn't sync for a long time. Only a new
// sign-in fixes it.
var ErrExpired = errors.New("sign-in has expired: sign in again")

// Token is what a sign-in or a refresh returns.
type Token struct {
	AccessToken  string
	RefreshToken string
	Expiry       time.Time
	// Email is the address the account signed in with, from the ID token.
	// It is empty on a refresh.
	Email string
}

// Valid reports whether the access token can still be used for a minute.
func (t *Token) Valid() bool {
	return t != nil && t.AccessToken != "" && time.Until(t.Expiry) > time.Minute
}

// PKCE is a code verifier and its S256 challenge.
type PKCE struct {
	Verifier  string
	Challenge string
}

// NewPKCE makes a fresh verifier (43 characters, the RFC minimum) and its
// challenge.
func NewPKCE() PKCE {
	v := RandomString(32)
	sum := sha256.Sum256([]byte(v))
	return PKCE{Verifier: v, Challenge: base64.RawURLEncoding.EncodeToString(sum[:])}
}

// RandomString returns n random bytes, base64url encoded.
func RandomString(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported systems
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// AuthCodeURL is the page the browser opens to sign in. loginHint, when set,
// fills in the account's address.
func (p *Provider) AuthCodeURL(redirectURI, state string, pk PKCE, loginHint string) string {
	q := url.Values{
		"client_id":             {p.ClientID()},
		"response_type":         {"code"},
		"redirect_uri":          {redirectURI},
		"scope":                 {p.Scopes},
		"state":                 {state},
		"code_challenge":        {pk.Challenge},
		"code_challenge_method": {"S256"},
	}
	for k, v := range p.authParams {
		q[k] = v
	}
	if loginHint != "" {
		q.Set("login_hint", loginHint)
	}
	return p.authURL + "?" + q.Encode()
}

// ExchangeCode trades the code the redirect carried for tokens.
func (p *Provider) ExchangeCode(ctx context.Context, code, redirectURI string, pk PKCE) (*Token, error) {
	return p.tokenRequest(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {pk.Verifier},
	})
}

// Refresh gets a new access token. Microsoft usually sends a new refresh
// token too, which replaces the old one; when none comes back (Google, as a
// rule), the old one stays.
func (p *Provider) Refresh(ctx context.Context, refreshToken string) (*Token, error) {
	t, err := p.tokenRequest(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	})
	if err != nil {
		return nil, err
	}
	if t.RefreshToken == "" {
		t.RefreshToken = refreshToken
	}
	return t, nil
}

// DeviceCode is what the user needs to sign in on another device.
type DeviceCode struct {
	DeviceCode      string
	UserCode        string
	VerificationURI string
	Interval        time.Duration
	Expiry          time.Time
}

// ErrNoDevice is returned by StartDevice for a provider without one.
var ErrNoDevice = errors.New("this provider has no sign-in with a code")

// StartDevice asks the provider for a code the user types at
// VerificationURI.
func (p *Provider) StartDevice(ctx context.Context) (*DeviceCode, error) {
	if !p.Configured() {
		return nil, p.notConfigured()
	}
	if !p.SupportsDevice() {
		return nil, fmt.Errorf("%s: %w", p.label(), ErrNoDevice)
	}
	var body struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
	}
	if err := p.post(ctx, p.deviceURL, url.Values{
		"client_id": {p.ClientID()},
		"scope":     {p.Scopes},
	}, &body); err != nil {
		return nil, err
	}
	if body.DeviceCode == "" || body.UserCode == "" {
		return nil, errors.New(p.label() + ": no device code in the reply")
	}
	interval := time.Duration(body.Interval) * time.Second
	if interval <= 0 {
		interval = 5 * time.Second
	}
	return &DeviceCode{
		DeviceCode:      body.DeviceCode,
		UserCode:        body.UserCode,
		VerificationURI: body.VerificationURI,
		Interval:        interval,
		Expiry:          time.Now().Add(time.Duration(body.ExpiresIn) * time.Second),
	}, nil
}

// PollDevice waits until the user finishes signing in on the other device,
// the code expires, or ctx ends.
func (p *Provider) PollDevice(ctx context.Context, dc *DeviceCode) (*Token, error) {
	interval := dc.Interval
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(interval):
		}
		if !dc.Expiry.IsZero() && time.Now().After(dc.Expiry) {
			return nil, errors.New(p.label() + ": the code expired before it was used")
		}
		t, err := p.tokenRequest(ctx, url.Values{
			"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
			"device_code": {dc.DeviceCode},
		})
		var oe *Error
		switch {
		case err == nil:
			return t, nil
		case errors.As(err, &oe) && oe.Code == "authorization_pending":
			continue
		case errors.As(err, &oe) && oe.Code == "slow_down":
			interval += 5 * time.Second
			continue
		default:
			return nil, err
		}
	}
}

// Error is an OAuth error reply from the provider.
type Error struct {
	Provider    string `json:"-"`
	Code        string `json:"error"`
	Description string `json:"error_description"`
}

func (e *Error) Error() string {
	d := e.Description
	// Microsoft appends trace and correlation IDs on new lines; the first
	// line says what went wrong.
	if i := strings.IndexAny(d, "\r\n"); i > 0 {
		d = d[:i]
	}
	prefix := e.Provider + " sign-in: "
	if d == "" {
		return prefix + e.Code
	}
	return prefix + e.Code + ": " + d
}

func (p *Provider) tokenRequest(ctx context.Context, form url.Values) (*Token, error) {
	if !p.Configured() {
		return nil, p.notConfigured()
	}
	form.Set("client_id", p.ClientID())
	if s := p.clientSecret(); s != "" {
		form.Set("client_secret", s)
	}
	if p.scopeOnToken {
		form.Set("scope", p.Scopes)
	}
	var body struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
		IDToken      string `json:"id_token"`
	}
	if err := p.post(ctx, p.tokenURL, form, &body); err != nil {
		var oe *Error
		if form.Get("grant_type") == "refresh_token" && errors.As(err, &oe) && oe.Code == "invalid_grant" {
			return nil, fmt.Errorf("%s: %w (%s)", p.label(), ErrExpired, oe.Error())
		}
		return nil, err
	}
	if body.AccessToken == "" {
		return nil, errors.New(p.label() + ": no access token in the reply")
	}
	return &Token{
		AccessToken:  body.AccessToken,
		RefreshToken: body.RefreshToken,
		Expiry:       time.Now().Add(time.Duration(body.ExpiresIn) * time.Second),
		Email:        emailFromIDToken(body.IDToken),
	}, nil
}

// client is shared by every request; its connections go through netguard.
var client = netguard.Client(30 * time.Second)

func (p *Provider) post(ctx context.Context, u string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	dec := json.NewDecoder(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		oe := Error{Provider: p.Name}
		if dec.Decode(&oe) == nil && oe.Code != "" {
			return &oe
		}
		return fmt.Errorf("%s: %s", p.label(), resp.Status)
	}
	return dec.Decode(out)
}

// emailFromIDToken reads the signed-in address from the ID token's claims.
// The token came straight from the provider over TLS in reply to this app's
// own request, so its signature isn't checked (OpenID Connect Core 3.1.3.7
// allows that for the token endpoint). The address only fills in the
// username; the IMAP server checks it against the access token anyway.
func emailFromIDToken(idToken string) string {
	parts := strings.Split(idToken, ".")
	if len(parts) < 2 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Email             string `json:"email"`
		PreferredUsername string `json:"preferred_username"`
		UPN               string `json:"upn"`
	}
	if json.Unmarshal(raw, &claims) != nil {
		return ""
	}
	for _, v := range []string{claims.Email, claims.PreferredUsername, claims.UPN} {
		if strings.Contains(v, "@") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// SetEndpointForTest points every request of p at a fake server (paths
// /authorize, /token, /devicecode and /revoke) and returns a function that undoes
// it. Tests only.
func (p *Provider) SetEndpointForTest(u string) (restore func()) {
	a, t, d, rv := p.authURL, p.tokenURL, p.deviceURL, p.revokeURL
	p.authURL, p.tokenURL = u+"/authorize", u+"/token"
	if d != "" {
		p.deviceURL = u + "/devicecode"
	}
	if rv != "" {
		p.revokeURL = u + "/revoke"
	}
	return func() { p.authURL, p.tokenURL, p.deviceURL, p.revokeURL = a, t, d, rv }
}

// ErrNoRevoke is returned by Revoke for a provider that has no revoke
// endpoint.
var ErrNoRevoke = errors.New("this provider can't remove an app's access from the app")

// CanRevoke reports whether Revoke can end this provider's grants.
func (p *Provider) CanRevoke() bool { return p.revokeURL != "" }

// Revoke asks the provider to end the grant behind token, a refresh token
// (RFC 7009). For Google that removes Local Eml's access to the whole
// Google account: every refresh token it issued to this app for that
// account stops working, on every computer.
func (p *Provider) Revoke(ctx context.Context, token string) error {
	if !p.CanRevoke() {
		return ErrNoRevoke
	}
	form := url.Values{"token": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.revokeURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return nil
	}
	oe := Error{Provider: p.Name}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&oe) == nil && oe.Code != "" {
		return &oe
	}
	return fmt.Errorf("%s: revoke: %s", p.label(), resp.Status)
}
