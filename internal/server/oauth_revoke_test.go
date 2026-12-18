package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/hwhang0917/local-eml/internal/experiment"
	"github.com/hwhang0917/local-eml/internal/mailauth"
	"github.com/hwhang0917/local-eml/internal/netguard"
	"github.com/hwhang0917/local-eml/internal/store"
)

// fakeGoogleRevoke answers Google's revoke endpoint and records the tokens.
type fakeGoogleRevoke struct {
	mu     sync.Mutex
	tokens []string
	status int
}

func (f *fakeGoogleRevoke) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path != "/revoke" {
		http.NotFound(w, r)
		return
	}
	f.tokens = append(f.tokens, r.PostForm.Get("token"))
	if f.status != 0 && f.status != http.StatusOK {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(f.status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_token", "error_description": "Token expired or revoked"})
		return
	}
	_, _ = w.Write([]byte("{}"))
}

func setupRevoke(t *testing.T) (*fakeGoogleRevoke, *Server) {
	t.Helper()
	t.Setenv(experiment.Env, experiment.GmailOAuth)
	t.Setenv("LOCAL_EML_GOOGLE_CLIENT_ID", "123-abc.apps.googleusercontent.com")
	t.Setenv("LOCAL_EML_GOOGLE_CLIENT_SECRET", "shh")
	f := &fakeGoogleRevoke{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Cleanup(mailauth.Google.SetEndpointForTest(srv.URL))
	_, s, _ := setupFakeMS(t)
	return f, s
}

func saveOAuthProfile(t *testing.T, s *Server, name, auth, user, token string) int64 {
	t.Helper()
	ctx := context.Background()
	port := 993
	p, err := s.Store.UpsertIMAPProfile(ctx, store.IMAPProfile{Name: name, Host: "imap.gmail.com",
		Port: &port, Username: user, Auth: auth, SyncEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		blob, err := s.Secret.Encrypt([]byte(token))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Store.SetIMAPProfilePassword(ctx, p.ID, blob); err != nil {
			t.Fatal(err)
		}
	}
	return p.ID
}

func deleteWithRevoke(t *testing.T, s *Server, id int64) revokeResult {
	t.Helper()
	rec := doJSON(t, s, http.MethodDelete, "/api/imap/profiles/"+strconv.FormatInt(id, 10)+"?revoke=1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	var res revokeResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.GetIMAPProfile(context.Background(), id); err == nil {
		t.Fatal("profile still there after delete")
	}
	return res
}

// Deleting a Google account with revoke sends its refresh token to Google.
func TestDeleteGoogleProfileRevokes(t *testing.T) {
	f, s := setupRevoke(t)
	id := saveOAuthProfile(t, s, "Gmail", store.AuthGoogle, "me@gmail.com", "GRT")
	if res := deleteWithRevoke(t, s, id); res.Result != revokeDone {
		t.Fatalf("result %+v", res)
	}
	if len(f.tokens) != 1 || f.tokens[0] != "GRT" {
		t.Fatalf("revoked %v", f.tokens)
	}
}

// Without ?revoke=1 nothing is sent and the reply stays 204.
func TestDeleteGoogleProfileWithoutRevoke(t *testing.T) {
	f, s := setupRevoke(t)
	id := saveOAuthProfile(t, s, "Gmail", store.AuthGoogle, "me@gmail.com", "GRT")
	rec := doJSON(t, s, http.MethodDelete, "/api/imap/profiles/"+strconv.FormatInt(id, 10), "")
	if rec.Code != http.StatusNoContent || len(f.tokens) != 0 {
		t.Fatalf("delete: %d, revoked %v", rec.Code, f.tokens)
	}
}

// A second saved account with the same Google login keeps the grant.
func TestDeleteGoogleProfileSharedLogin(t *testing.T) {
	f, s := setupRevoke(t)
	id := saveOAuthProfile(t, s, "Gmail", store.AuthGoogle, "me@gmail.com", "GRT")
	saveOAuthProfile(t, s, "Gmail 2", store.AuthGoogle, "Me@Gmail.com", "GRT2")
	if res := deleteWithRevoke(t, s, id); res.Result != revokeShared {
		t.Fatalf("result %+v", res)
	}
	if len(f.tokens) != 0 {
		t.Fatalf("revoked %v", f.tokens)
	}
}

// When Google refuses, the account is still deleted and the error returned.
func TestDeleteGoogleProfileRevokeFails(t *testing.T) {
	f, s := setupRevoke(t)
	f.status = http.StatusBadRequest
	id := saveOAuthProfile(t, s, "Gmail", store.AuthGoogle, "me@gmail.com", "GRT")
	res := deleteWithRevoke(t, s, id)
	if res.Result != revokeFailed || res.Error == "" {
		t.Fatalf("result %+v", res)
	}
}

// No stored token, Microsoft, or a password account: nothing to send.
func TestDeleteProfileRevokeNothingToSend(t *testing.T) {
	f, s := setupRevoke(t)
	g := saveOAuthProfile(t, s, "Gmail", store.AuthGoogle, "me@gmail.com", "")
	if res := deleteWithRevoke(t, s, g); res.Result != revokeNoToken {
		t.Fatalf("no token: %+v", res)
	}
	ms := saveOAuthProfile(t, s, "Outlook", store.AuthMicrosoft, "me@outlook.com", "MRT")
	if res := deleteWithRevoke(t, s, ms); res.Result != revokeUnsupported {
		t.Fatalf("microsoft: %+v", res)
	}
	pw := saveOAuthProfile(t, s, "Mail", store.AuthPassword, "me@example.com", "")
	if res := deleteWithRevoke(t, s, pw); res.Result != revokeUnsupported {
		t.Fatalf("password: %+v", res)
	}
	if len(f.tokens) != 0 {
		t.Fatalf("revoked %v", f.tokens)
	}
}

// In Offline mode the revoke is refused, and the account is deleted anyway.
func TestDeleteGoogleProfileOffline(t *testing.T) {
	f, s := setupRevoke(t)
	id := saveOAuthProfile(t, s, "Gmail", store.AuthGoogle, "me@gmail.com", "GRT")
	netguard.SetOffline(true)
	t.Cleanup(func() { netguard.SetOffline(false) })
	if res := deleteWithRevoke(t, s, id); res.Result != revokeFailed {
		t.Fatalf("result %+v", res)
	}
	if len(f.tokens) != 0 {
		t.Fatalf("revoked offline: %v", f.tokens)
	}
}
