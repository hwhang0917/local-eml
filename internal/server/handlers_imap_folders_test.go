package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hwhang0917/local-eml/internal/importer"
	"github.com/hwhang0917/local-eml/internal/store"
)

func postJSON(t *testing.T, s *Server, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	req := newLoopbackRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.Router().ServeHTTP(rec, req)
	return rec
}

// Scan logs in with the saved password, returns the folders and keeps them
// on the profile; a request aimed at another server gets neither.
func TestListIMAPFoldersUsesProfileAndStoresList(t *testing.T) {
	s, _ := newPushServer(t)
	prof := saveSyncProfile(t, s, "Work", "hunter2", true)
	var dialled []importer.IMAPConfig
	s.listFolders = func(cfg importer.IMAPConfig) ([]store.IMAPFolder, error) {
		dialled = append(dialled, cfg)
		return []store.IMAPFolder{{Name: "INBOX"}, {Name: "Sent", Special: "sent"}}, nil
	}

	rec := postJSON(t, s, "/api/imap/folders", map[string]any{"profile_id": prof.ID})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out struct{ Folders []store.IMAPFolder }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Folders) != 2 {
		t.Fatalf("body %s (%v)", rec.Body.String(), err)
	}
	if len(dialled) != 1 || dialled[0].Password != "hunter2" {
		t.Fatalf("dialled %+v, want the stored password", dialled)
	}
	got, _ := s.Store.GetIMAPProfile(context.Background(), prof.ID)
	if len(got.KnownFolders) != 2 || got.FoldersScannedAt == nil {
		t.Errorf("folder list not kept: %+v", got)
	}

	rec = postJSON(t, s, "/api/imap/folders", map[string]any{"profile_id": prof.ID, "host": "evil.example"})
	if rec.Code != http.StatusBadRequest || len(dialled) != 1 {
		t.Errorf("other host: status %d, dialled %d times", rec.Code, len(dialled))
	}
}

func TestSaveIMAPProfileFolders(t *testing.T) {
	s := newTestServer(t)
	rec := postJSON(t, s, "/api/imap/profiles", map[string]any{
		"name": "W", "host": "h", "username": "u", "folders": []string{" INBOX ", "Sent", "", "Sent"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	got, _ := s.Store.ListIMAPProfiles(context.Background())
	if len(got) != 1 || len(got[0].Folders) != 2 || got[0].Folders[0] != "INBOX" || got[0].Folders[1] != "Sent" {
		t.Fatalf("folders = %+v", got[0].Folders)
	}
	// An older client still sends one folder.
	postJSON(t, s, "/api/imap/profiles", map[string]any{"name": "W", "host": "h", "username": "u", "folder": "Archive"})
	got, _ = s.Store.ListIMAPProfiles(context.Background())
	if len(got[0].Folders) != 1 || got[0].Folders[0] != "Archive" {
		t.Fatalf("legacy folder = %+v", got[0].Folders)
	}
}

// Push only watches INBOX, so a profile that imports other folders only is
// polled and gets no watcher.
func TestIdleSkipsProfilesWithoutInbox(t *testing.T) {
	s, _ := newPushServer(t)
	ctx := context.Background()
	prof := saveSyncProfile(t, s, "Work", "pw", true)
	if len(s.idleTargets(ctx)) != 1 {
		t.Fatal("INBOX-only profile should be watched")
	}
	prof.Folders = []string{"Sent", "Archive"}
	if _, err := s.Store.UpsertIMAPProfile(ctx, prof); err != nil {
		t.Fatal(err)
	}
	if n := len(s.idleTargets(ctx)); n != 0 {
		t.Errorf("profile without INBOX has %d watchers", n)
	}
	prof.Folders = []string{"Sent", "inbox"}
	_, _ = s.Store.UpsertIMAPProfile(ctx, prof)
	if n := len(s.idleTargets(ctx)); n != 1 {
		t.Errorf("profile with inbox has %d watchers, want 1", n)
	}
}

func TestScanUnscannedProfilesOnce(t *testing.T) {
	s, _ := newPushServer(t)
	saveSyncProfile(t, s, "Work", "pw", true)
	calls := 0
	s.listFolders = func(importer.IMAPConfig) ([]store.IMAPFolder, error) {
		calls++
		return []store.IMAPFolder{{Name: "INBOX"}}, nil
	}
	s.scanUnscannedProfiles(context.Background())
	s.scanUnscannedProfiles(context.Background())
	if calls != 1 {
		t.Errorf("scanned %d times, want once", calls)
	}
}
