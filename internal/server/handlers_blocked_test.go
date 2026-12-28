package server

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/importer"
	"github.com/hwhang0917/local-eml/internal/store"
)

func importDrift(t *testing.T, s *Server) *importer.Result {
	t.Helper()
	res, err := s.Importer.ImportReader(context.Background(), strings.NewReader(driftEML), "a.eml")
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func deleteDrift(t *testing.T, s *Server, sha string, block bool) {
	t.Helper()
	body := bulkBody("delete", false, sha)
	if block {
		body = strings.TrimSuffix(body, "}") + `,"block":true}`
	}
	if rec := doJSON(t, s, http.MethodPost, "/api/emails/bulk", body); rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
}

func TestDeleteWithoutBlockCanComeBack(t *testing.T) {
	s, _ := newDriftServer(t)
	sha := importDrift(t, s).SHA256
	deleteDrift(t, s, sha, false)
	if res := importDrift(t, s); res.Blocked || res.EmailID == 0 {
		t.Fatalf("plain delete kept the message out: %+v", res)
	}
}

func TestBlockedDeleteStaysOutUntilCleared(t *testing.T) {
	s, _ := newDriftServer(t)
	sha := importDrift(t, s).SHA256
	deleteDrift(t, s, sha, true)

	if res := importDrift(t, s); !res.Blocked || res.Duplicate {
		t.Fatalf("blocked message imported: %+v", res)
	}
	if _, err := os.Stat(s.Importer.Paths.BlobFor(sha)); !os.IsNotExist(err) {
		t.Fatalf("blocked message left a file: %v", err)
	}
	if rec := doJSON(t, s, http.MethodGet, "/api/blocked-emails", ""); !strings.Contains(rec.Body.String(), `"count":1`) {
		t.Fatalf("count: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s, http.MethodDelete, "/api/blocked-emails", ""); !strings.Contains(rec.Body.String(), `"count":1`) {
		t.Fatalf("clear: %d %s", rec.Code, rec.Body)
	}
	if res := importDrift(t, s); res.Blocked || res.EmailID == 0 {
		t.Fatalf("cleared message still kept out: %+v", res)
	}
}

// Only messages the request really deleted are remembered.
func TestBlockIgnoresUnknownMessages(t *testing.T) {
	s, _ := newDriftServer(t)
	deleteDrift(t, s, strings.Repeat("f", 64), true)
	if n, err := s.Store.CountBlockedEmails(context.Background()); n != 0 || err != nil {
		t.Fatalf("blocked %d, %v", n, err)
	}
}

// Adding one orphaned file by hand is a direct request for that message.
func TestIndexingAnOrphanUnblocksIt(t *testing.T) {
	s, p := newDriftServer(t)
	sha := importDrift(t, s).SHA256
	deleteDrift(t, s, sha, true)
	writeBlobAs(t, p, sha, driftEML)
	if rec := doJSON(t, s, http.MethodPost, "/api/emails/"+sha+"/index", ""); rec.Code != http.StatusOK {
		t.Fatalf("index: %d %s", rec.Code, rec.Body)
	}
	if ok, err := s.Store.EmailExists(context.Background(), sha); !ok || err != nil {
		t.Fatalf("not indexed: %v", err)
	}
	if n, _ := s.Store.CountBlockedEmails(context.Background()); n != 0 {
		t.Fatalf("still blocked: %d", n)
	}
}

// Skipped messages are not new mail: tabs must not be told about them.
func TestSkippedMailIsNotAnnounced(t *testing.T) {
	s, _ := newDriftServer(t)
	ctx := context.Background()
	if err := s.Store.CreateImport(ctx, store.Import{ID: "x", SourceKind: "imap-sync", Status: store.ImportRunning}); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.IncImportSkipped(ctx, "x"); err != nil {
		t.Fatal(err)
	}
	ch, cancel := s.mail.subscribe()
	defer cancel()
	s.announceImported("x", "imap-sync")
	select {
	case ev := <-ch:
		t.Fatalf("announced %+v", ev)
	default:
	}
}
