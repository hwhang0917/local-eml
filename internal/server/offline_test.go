package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/importer"
	"github.com/hwhang0917/local-eml/internal/netguard"
)

// offlineOn turns Offline mode on through the API and back off when the test
// ends; the switch is process-wide.
func offlineOn(t *testing.T, s *Server) {
	t.Helper()
	t.Cleanup(func() { netguard.SetOffline(false) })
	if rec := doJSON(t, s, http.MethodPut, "/api/session/offline", `{"enabled":true}`); rec.Code != http.StatusNoContent {
		t.Fatalf("turn on: %d %s", rec.Code, rec.Body)
	}
}

func TestOfflineSwitchSavedAndReported(t *testing.T) {
	s, _ := newDriftServer(t)
	offlineOn(t, s)

	off, _ := sessionMode(t, s)["offline"].(map[string]any)
	if off["on"] != true || off["forced"] != false {
		t.Fatalf("session offline = %v", off)
	}
	if v, _ := s.Store.GetSetting(context.Background(), settingOffline); v != "1" {
		t.Fatalf("saved = %q, want 1", v)
	}

	// A restart reads it back before anything connects.
	netguard.SetOffline(false)
	LoadOffline(context.Background(), s.Store)
	if !netguard.Offline() {
		t.Fatal("LoadOffline did not turn offline mode back on")
	}

	if rec := doJSON(t, s, http.MethodPut, "/api/session/offline", `{"enabled":false}`); rec.Code != http.StatusNoContent {
		t.Fatalf("turn off: %d %s", rec.Code, rec.Body)
	}
	if netguard.Offline() {
		t.Fatal("still offline")
	}
}

func TestOfflineRefusesNetworkActions(t *testing.T) {
	s := newTestServer(t)
	offlineOn(t, s)
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/imports/imap", `{"host":"imap.example.com","username":"u","password":"p"}`},
		{http.MethodPost, "/api/imports/s3", `{"bucket":"b","region":"us-east-1"}`},
		{http.MethodPost, "/api/exports/s3", `{"bucket":"b","region":"us-east-1"}`},
		{http.MethodPost, "/api/imap/folders", `{"host":"imap.example.com","username":"u","password":"p"}`},
		{http.MethodPost, "/api/imap/profiles/1/sync", ``},
		{http.MethodPost, "/api/update/install", ``},
	} {
		rec := doJSON(t, s, c.method, c.path, c.body)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Offline mode") {
			t.Errorf("%s %s: %d %s, want 409 offline", c.method, c.path, rec.Code, rec.Body)
		}
	}

	// Saving a profile connects to nothing, so it still works.
	rec := doJSON(t, s, http.MethodPost, "/api/imap/profiles",
		`{"name":"Work","host":"imap.example.com","port":993,"username":"u","folder":"INBOX"}`)
	if rec.Code != http.StatusOK {
		t.Errorf("save profile while offline: %d %s", rec.Code, rec.Body)
	}
}

func TestOfflineUpdateCheckDoesNotConnect(t *testing.T) {
	s := newTestServer(t)
	offlineOn(t, s)
	rec := doJSON(t, s, http.MethodGet, "/api/update/check?force=1", "")
	var st updateStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if !st.Offline || st.Error != "" || st.Latest != "" {
		t.Fatalf("status = %+v, want offline and nothing fetched", st)
	}
}

func TestOfflineBlocksRemoteImages(t *testing.T) {
	s, sha := newCIDTestServer(t)
	t.Cleanup(func() { netguard.SetOffline(false) })
	netguard.SetOffline(true)

	rec := httptest.NewRecorder()
	s.Router().ServeHTTP(rec, newLoopbackRequest(http.MethodGet, "/api/emails/"+sha+"/html?remote=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("html: %d %s", rec.Code, rec.Body)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); strings.Contains(csp, "https:") {
		t.Errorf("email CSP allows remote images while offline: %s", csp)
	}

	rec = httptest.NewRecorder()
	s.Router().ServeHTTP(rec, newLoopbackRequest(http.MethodGet, "/", nil))
	if csp := rec.Header().Get("Content-Security-Policy"); csp != appCSPOffline || strings.Contains(csp, "https:") {
		t.Errorf("app CSP while offline = %s", csp)
	}
}

func TestGoOfflineStopsNetworkJobs(t *testing.T) {
	s := newTestServer(t)
	s.Canceller = importer.NewCanceller()
	t.Cleanup(func() { netguard.SetOffline(false) })

	netCtx, releaseNet := s.Canceller.Register(context.Background(), "net")
	defer releaseNet()
	forget := s.trackNetJob("net", kindIMAP)
	defer forget()
	localCtx, releaseLocal := s.Canceller.Register(context.Background(), "local")
	defer releaseLocal()
	defer s.trackNetJob("local", kindResync)()

	offlineOn(t, s)
	if netCtx.Err() == nil {
		t.Error("IMAP job still running after offline mode turned on")
	}
	if localCtx.Err() != nil {
		t.Error("a local job was stopped too")
	}
	if len(s.idleTargets(context.Background())) != 0 {
		t.Error("push watchers wanted while offline")
	}
}
