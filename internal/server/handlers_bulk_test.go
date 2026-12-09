package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/store"
)

// seedBulk stores three messages with blobs: a and b share a conversation,
// c stands alone.
func seedBulk(t *testing.T) (*Server, func(string) string) {
	t.Helper()
	s, p := newDriftServer(t)
	sha := func(c string) string { return strings.Repeat(c, 64) }
	for _, e := range []store.Email{
		{SHA256: sha("a"), ThreadID: "root@x"},
		{SHA256: sha("b"), ThreadID: "root@x"},
		{SHA256: sha("c")},
	} {
		if _, err := s.Store.InsertEmail(context.Background(), store.EmailRow{Email: e}); err != nil {
			t.Fatal(err)
		}
		writeBlobAs(t, p, e.SHA256, "body")
	}
	return s, sha
}

func bulkBody(action string, threads bool, shas ...string) string {
	b := `{"action":"` + action + `","sha256s":["` + strings.Join(shas, `","`) + `"]`
	if threads {
		b += `,"threads":true`
	}
	return b + "}"
}

func isRead(t *testing.T, s *Server, sha string) bool {
	t.Helper()
	e, err := s.Store.GetEmailBySHA(context.Background(), sha)
	if err != nil {
		t.Fatal(err)
	}
	return e.Read
}

func TestBulkReadUnread(t *testing.T) {
	s, sha := seedBulk(t)

	rec := doJSON(t, s, http.MethodPost, "/api/emails/bulk", bulkBody("read", false, sha("a"), sha("c"), sha("f")))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"affected":2`) {
		t.Fatalf("read: %d %s", rec.Code, rec.Body)
	}
	if !isRead(t, s, sha("a")) || isRead(t, s, sha("b")) || !isRead(t, s, sha("c")) {
		t.Fatal("read must touch only the listed messages")
	}

	// A grouped row stands for its whole conversation.
	rec = doJSON(t, s, http.MethodPost, "/api/emails/bulk", bulkBody("unread", true, sha("b")))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"affected":2`) {
		t.Fatalf("unread thread: %d %s", rec.Code, rec.Body)
	}
	if isRead(t, s, sha("a")) || isRead(t, s, sha("b")) || !isRead(t, s, sha("c")) {
		t.Fatal("threads must widen to the conversation and no further")
	}
}

func TestBulkDeleteRemovesRowsAndBlobs(t *testing.T) {
	s, sha := seedBulk(t)

	rec := doJSON(t, s, http.MethodPost, "/api/emails/bulk", bulkBody("delete", true, sha("a")))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"affected":2`) {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	for _, c := range []string{"a", "b"} {
		if ok, err := s.Store.EmailExists(context.Background(), sha(c)); ok || err != nil {
			t.Errorf("%s row survived: %v", c, err)
		}
		if _, err := os.Stat(s.Importer.Paths.BlobFor(sha(c))); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s blob survived: %v", c, err)
		}
	}
	if _, err := os.Stat(s.Importer.Paths.BlobFor(sha("c"))); err != nil {
		t.Errorf("unselected blob removed: %v", err)
	}
}

func TestBulkRejectsBadInput(t *testing.T) {
	s, sha := seedBulk(t)
	for name, body := range map[string]string{
		"unknown action": bulkBody("archive", false, sha("a")),
		"no shas":        `{"action":"read","sha256s":[]}`,
		"bad sha":        bulkBody("delete", false, "../../etc/passwd"),
	} {
		if rec := doJSON(t, s, http.MethodPost, "/api/emails/bulk", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if _, err := os.Stat(s.Importer.Paths.BlobFor(sha("a"))); err != nil {
		t.Errorf("rejected request touched a blob: %v", err)
	}
}

func TestBulkCategory(t *testing.T) {
	s, sha := seedBulk(t)
	ctx := context.Background()
	list, err := s.Store.ListCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	id := list[2].ID
	body := func(cat string, threads bool, shas ...string) string {
		b := bulkBody("category", threads, shas...)
		return strings.TrimSuffix(b, "}") + `,"category_id":` + cat + "}"
	}
	catOf := func(h string) *int64 {
		e, err := s.Store.GetEmailBySHA(ctx, h)
		if err != nil {
			t.Fatal(err)
		}
		return e.CategoryID
	}

	rec := doJSON(t, s, http.MethodPost, "/api/emails/bulk", body(strconv.FormatInt(id, 10), true, sha("a"), sha("f")))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"affected":2`) {
		t.Fatalf("set: %d %s", rec.Code, rec.Body)
	}
	if c := catOf(sha("b")); c == nil || *c != id {
		t.Error("threads must widen the category to the conversation")
	}
	if catOf(sha("c")) != nil {
		t.Error("unlisted message was categorized")
	}

	if rec := doJSON(t, s, http.MethodPost, "/api/emails/bulk", body("9999", false, sha("c"))); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown category = %d, want 400", rec.Code)
	}

	rec = doJSON(t, s, http.MethodPost, "/api/emails/bulk", body("null", false, sha("a")))
	if rec.Code != http.StatusOK || catOf(sha("a")) != nil || catOf(sha("b")) == nil {
		t.Fatalf("clear: %d %s", rec.Code, rec.Body)
	}
}

// The response names only the messages whose state the call changed, so an
// undo puts back exactly those and leaves already-read mail read.
func TestBulkReportsWhatChanged(t *testing.T) {
	s, sha := seedBulk(t)
	ctx := context.Background()

	if _, _, err := s.Store.SetEmailsRead(ctx, []string{sha("a")}, true); err != nil {
		t.Fatal(err)
	}
	var r bulkResult
	rec := doJSON(t, s, http.MethodPost, "/api/emails/bulk", bulkBody("read", true, sha("a"), sha("c")))
	if rec.Code != http.StatusOK {
		t.Fatalf("read: %d %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if r.Affected != 3 || strings.Join(r.Changed, ",") != sha("b")+","+sha("c") {
		t.Fatalf("read changed = %v (affected %d), want b and c", r.Changed, r.Affected)
	}

	list, err := s.Store.ListCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	first, second := list[0].ID, list[1].ID
	if _, _, err := s.Store.SetEmailsCategory(ctx, []string{sha("a")}, &first); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Store.SetEmailsCategory(ctx, []string{sha("c")}, &second); err != nil {
		t.Fatal(err)
	}
	body := bulkBody("category", true, sha("a"), sha("c"))
	body = strings.TrimSuffix(body, "}") + `,"category_id":` + strconv.FormatInt(second, 10) + "}"
	rec = doJSON(t, s, http.MethodPost, "/api/emails/bulk", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("category: %d %s", rec.Code, rec.Body)
	}
	r = bulkResult{}
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	// a had the first category, b had none, c already had the second.
	if len(r.Previous) != 2 ||
		r.Previous[0].CategoryID == nil || *r.Previous[0].CategoryID != first ||
		strings.Join(r.Previous[0].SHA256s, ",") != sha("a") ||
		r.Previous[1].CategoryID != nil || strings.Join(r.Previous[1].SHA256s, ",") != sha("b") {
		t.Fatalf("previous = %s", rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"category_id":null`) {
		t.Errorf("no category must come back as null: %s", rec.Body)
	}
}
