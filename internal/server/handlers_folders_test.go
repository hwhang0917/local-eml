package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/store"
)

func TestSplitPickedFolder(t *testing.T) {
	top, sub, ok := splitPickedFolder([]string{"mail", "mail/Inbox", "mail\\Inbox\\2019"})
	if !ok || top != "mail" || !slices.Equal(sub, []string{"", "Inbox", "Inbox/2019"}) {
		t.Fatalf("got %q %q %v", top, sub, ok)
	}
	for _, dirs := range [][]string{nil, {""}, {"a", "b"}} {
		if _, _, ok := splitPickedFolder(dirs); ok {
			t.Errorf("%q: want not a picked folder", dirs)
		}
	}
}

func TestFolderMenuEndpoints(t *testing.T) {
	s, sha := seedBulk(t)
	ctx := context.Background()
	src, err := s.Store.EnsureMailSource(ctx, store.SourceZip, "takeout.zip", "takeout.zip")
	if err != nil {
		t.Fatal(err)
	}
	star, _ := s.Store.EnsureFolder(ctx, src, "메일/별표")
	for _, c := range []string{"a", "b"} {
		if err := s.Store.LinkEmailFolder(ctx, sha(c), star); err != nil {
			t.Fatal(err)
		}
	}
	imap, _ := s.Store.EnsureMailSource(ctx, store.SourceIMAP, "me@x", "me@x")
	inbox, _ := s.Store.EnsureFolder(ctx, imap, "INBOX")
	_ = s.Store.LinkEmailFolder(ctx, sha("c"), inbox)
	id := strconv.FormatInt(star, 10)

	// Bulk by folder: every message in it, and the changed list for undo.
	rec := doJSON(t, s, http.MethodPost, "/api/emails/bulk", `{"action":"read","folder_id":`+id+`}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"affected":2`) {
		t.Fatalf("bulk folder: %d %s", rec.Code, rec.Body)
	}
	if !isRead(t, s, sha("a")) || !isRead(t, s, sha("b")) || isRead(t, s, sha("c")) {
		t.Fatal("folder bulk must touch only that folder")
	}
	if rec := doJSON(t, s, http.MethodPost, "/api/emails/bulk", `{"action":"delete","folder_id":`+id+`}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bulk delete by folder must be refused: %d", rec.Code)
	}

	if rec := doJSON(t, s, http.MethodPut, "/api/folders/"+id+"/label", `{"label":"Starred"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s, http.MethodPut, "/api/folders/999/label", `{"label":"x"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("rename unknown: %d", rec.Code)
	}

	// Refused while a saved account syncs it in the background.
	port := 993
	if _, err := s.Store.UpsertIMAPProfile(ctx, store.IMAPProfile{Name: "me", Host: "x", Port: &port, Username: "me", SyncEnabled: true}); err != nil {
		t.Fatal(err)
	}
	if rec := doJSON(t, s, http.MethodDelete, "/api/folders/"+strconv.FormatInt(inbox, 10), ``); rec.Code != http.StatusConflict {
		t.Fatalf("synced imap delete must be refused: %d", rec.Code)
	}
	rec = doJSON(t, s, http.MethodDelete, "/api/folders/"+id, ``)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"deleted":2`) {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	p := s.Importer.Paths
	for _, c := range []string{"a", "b"} {
		if _, err := os.Stat(p.BlobFor(sha(c))); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("blob %s should be gone: %v", c, err)
		}
	}
	if _, err := os.Stat(p.BlobFor(sha("c"))); err != nil {
		t.Errorf("blob c must stay: %v", err)
	}
}
