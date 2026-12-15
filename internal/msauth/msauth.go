// Package msauth signs in to a Microsoft account (Outlook.com, Hotmail,
// Microsoft 365) so IMAP import can read the mailbox with OAuth 2.0.
//
// Microsoft no longer accepts a password over IMAP for these accounts. The
// app instead asks Microsoft for a token that only lets it read mail over
// IMAP, and logs in with SASL XOAUTH2. The password never reaches Local Eml.
//
// Local Eml is a "public client": it has an application (client) ID, which
// is not a secret, and no client secret. Two ways to sign in:
//
//   - Browser: authorization code with PKCE (RFC 7636) and a redirect to
//     http://localhost:<port> on this computer (RFC 8252).
//   - Device code (RFC 8628): Microsoft shows a short code to type on
//     microsoft.com/devicelogin from any device, for a copy running without
//     a browser on the same computer.
//
// Every request goes through netguard, so Offline mode refuses it.
package msauth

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

// placeholderClientID marks a build that has no Microsoft app registered
// yet. Sign-in is offered only when a real ID is in place.
const placeholderClientID = "00000000-0000-0000-0000-000000000000"

// DefaultClientID is the Application (client) ID of Local Eml's app
// registration in Microsoft Entra. It identifies the app to Microsoft and
// is not a secret: anyone can read it from the sign-in URL.
//
// The registration (Entra portal → App registrations → Local Eml) is a
// public client for any organization and personal accounts, with the
// redirect http://localhost and public client flows on. The IMAP permission
// isn't preconfigured there, so it is asked for at sign-in (Scopes).
const DefaultClientID = "da50fc80-b736-4c1d-a117-82c1f63d814d"

// clientIDEnv lets someone use their own app registration instead, for
// example a company whose tenant only allows its own apps.
const clientIDEnv = "LOCAL_EML_MS_CLIENT_ID"

// Authority is the sign-in endpoint for every kind of Microsoft account:
// personal (Outlook.com, Hotmail, Live) and work or school (Microsoft 365).
const Authority = "https://login.microsoftonline.com/common/oauth2/v2.0"

// Scopes asked for: read mail over IMAP, a refresh token so background sync
// keeps working, and the address the account signed in with.
const Scopes = "https://outlook.office.com/IMAP.AccessAsUser.All offline_access openid email"

// IMAPHost and IMAPPort are where a Microsoft mailbox is read. A token is
// only ever sent here.
const (
	IMAPHost = "outlook.office365.com"
	IMAPPort = 993
)

// endpoint is Authority, swapped for a test server in tests.
var endpoint = Authority

// ClientID returns the client ID in use: the environment override, else the
// built-in one.
func ClientID() string {
	if v := strings.TrimSpace(os.Getenv(clientIDEnv)); v != "" {
		return v
	}
	return DefaultClientID
}

// Configured reports whether this build can sign in to Microsoft at all.
func Configured() bool {
	id := ClientID()
	return id != "" && id != placeholderClientID
}

// ErrNotConfigured is returned when no client ID has been set.
var ErrNotConfigured = errors.New("microsoft sign-in is not set up in this build")

// ErrExpired means the refresh token no longer works: the user changed their
// password, revoked the app, or didn't sync for about 90 days. Only a new
// sign-in fixes it.
var ErrExpired = errors.New("microsoft sign-in has expired: sign in again")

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
func AuthCodeURL(redirectURI, state string, p PKCE, loginHint string) string {
	q := url.Values{
		"client_id":             {ClientID()},
		"response_type":         {"code"},
		"redirect_uri":          {redirectURI},
		"response_mode":         {"query"},
		"scope":                 {Scopes},
		"state":                 {state},
		"code_challenge":        {p.Challenge},
		"code_challenge_method": {"S256"},
		// Always show the account picker, so someone with several accounts
		// signed in to the browser picks the mailbox on purpose.
		"prompt": {"select_account"},
	}
	if loginHint != "" {
		q.Set("login_hint", loginHint)
	}
	return endpoint + "/authorize?" + q.Encode()
}

// ExchangeCode trades the code the redirect carried for tokens.
func ExchangeCode(ctx context.Context, code, redirectURI string, p PKCE) (*Token, error) {
	return tokenRequest(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {p.Verifier},
	})
}

// Refresh gets a new access token. Microsoft usually sends a new refresh
// token too, which replaces the old one; when it doesn't, the old one stays.
func Refresh(ctx context.Context, refreshToken string) (*Token, error) {
	t, err := tokenRequest(ctx, url.Values{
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

// StartDevice asks Microsoft for a code the user types at VerificationURI.
func StartDevice(ctx context.Context) (*DeviceCode, error) {
	if !Configured() {
		return nil, ErrNotConfigured
	}
	var body struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
	}
	if err := post(ctx, endpoint+"/devicecode", url.Values{
		"client_id": {ClientID()},
		"scope":     {Scopes},
	}, &body); err != nil {
		return nil, err
	}
	if body.DeviceCode == "" || body.UserCode == "" {
		return nil, errors.New("microsoft sign-in: no device code in the reply")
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
func PollDevice(ctx context.Context, dc *DeviceCode) (*Token, error) {
	interval := dc.Interval
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(interval):
		}
		if !dc.Expiry.IsZero() && time.Now().After(dc.Expiry) {
			return nil, errors.New("microsoft sign-in: the code expired before it was used")
		}
		t, err := tokenRequest(ctx, url.Values{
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

// Error is an OAuth error reply from Microsoft.
type Error struct {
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
	if d == "" {
		return "microsoft sign-in: " + e.Code
	}
	return "microsoft sign-in: " + e.Code + ": " + d
}

func tokenRequest(ctx context.Context, form url.Values) (*Token, error) {
	if !Configured() {
		return nil, ErrNotConfigured
	}
	form.Set("client_id", ClientID())
	form.Set("scope", Scopes)
	var body struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
		IDToken      string `json:"id_token"`
	}
	if err := post(ctx, endpoint+"/token", form, &body); err != nil {
		var oe *Error
		if form.Get("grant_type") == "refresh_token" && errors.As(err, &oe) && oe.Code == "invalid_grant" {
			return nil, fmt.Errorf("%w (%s)", ErrExpired, oe.Error())
		}
		return nil, err
	}
	if body.AccessToken == "" {
		return nil, errors.New("microsoft sign-in: no access token in the reply")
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

func post(ctx context.Context, u string, form url.Values, out any) error {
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
		var oe Error
		if dec.Decode(&oe) == nil && oe.Code != "" {
			return &oe
		}
		return fmt.Errorf("microsoft sign-in: %s", resp.Status)
	}
	return dec.Decode(out)
}

// emailFromIDToken reads the signed-in address from the ID token's claims.
// The token came straight from Microsoft over TLS in reply to this app's own
// request, so its signature isn't checked (OpenID Connect Core 3.1.3.7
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

// SetEndpointForTest points every request at a fake Microsoft and returns a
// function that undoes it. Tests only.
func SetEndpointForTest(u string) (restore func()) {
	old := endpoint
	endpoint = u
	return func() { endpoint = old }
}
