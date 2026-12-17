package importer

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeGmail answers the Gmail API calls the source makes.
type fakeGmail struct {
	mu          sync.Mutex
	history     string // current historyId
	historyGone bool
	throttle    int // requests answered 429 before the first message fetch succeeds
	paths       []string
	auth        []string
}

func (f *fakeGmail) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paths = append(f.paths, r.URL.Path+"?"+r.URL.RawQuery)
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	enc := json.NewEncoder(w)
	switch {
	case r.URL.Path == "/labels":
		_ = enc.Encode(map[string]any{"labels": []map[string]string{
			{"id": "INBOX", "name": "INBOX", "type": "system"},
			{"id": "SENT", "name": "SENT", "type": "system"},
			{"id": "UNREAD", "name": "UNREAD", "type": "system"},
			{"id": "CATEGORY_SOCIAL", "name": "CATEGORY_SOCIAL", "type": "system"},
			{"id": "Label_7", "name": "Work/2019", "type": "user"},
		}})
	case r.URL.Path == "/profile":
		_ = enc.Encode(map[string]string{"emailAddress": "me@gmail.com", "historyId": f.history})
	case r.URL.Path == "/messages":
		switch {
		case q.Get("labelIds") == "INBOX" && q.Get("pageToken") == "":
			_ = enc.Encode(map[string]any{"messages": []map[string]string{{"id": "m1"}}, "nextPageToken": "p2"})
		case q.Get("labelIds") == "INBOX":
			_ = enc.Encode(map[string]any{"messages": []map[string]string{{"id": "m2"}}})
		case q.Get("labelIds") == "Label_7":
			_ = enc.Encode(map[string]any{"messages": []map[string]string{{"id": "m3"}}})
		default:
			_ = enc.Encode(map[string]any{})
		}
	case r.URL.Path == "/history":
		if f.historyGone {
			w.WriteHeader(http.StatusNotFound)
			_ = enc.Encode(map[string]any{"error": map[string]any{"message": "Requested entity was not found."}})
			return
		}
		_ = enc.Encode(map[string]any{"history": []map[string]any{
			{"messagesAdded": []map[string]any{{"message": map[string]any{"id": "m9", "labelIds": []string{"INBOX"}}}}},
			{"messagesAdded": []map[string]any{{"message": map[string]any{"id": "m9", "labelIds": []string{"INBOX"}}}}},
		}})
	case strings.HasPrefix(r.URL.Path, "/messages/"):
		if q.Get("format") != "raw" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if f.throttle > 0 {
			f.throttle--
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/messages/")
		raw := "Subject: " + id + "\r\nMessage-ID: <" + id + "@x>\r\n\r\nbody " + id + "\r\n"
		_ = enc.Encode(map[string]string{"id": id, "raw": base64.URLEncoding.EncodeToString([]byte(raw))})
	default:
		http.NotFound(w, r)
	}
}

func gmailTestConfig(t *testing.T, f *fakeGmail) IMAPConfig {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	old, oldWait := gmailAPIBase, gmailBackoff
	gmailAPIBase, gmailBackoff = srv.URL, time.Millisecond
	t.Cleanup(func() { gmailAPIBase, gmailBackoff = old, oldWait })
	return IMAPConfig{
		Host: "imap.gmail.com", Port: 993, Username: "me@gmail.com", Gmail: true,
		OAuthToken: func(context.Context) (string, error) { return "GAT", nil },
	}
}

func readGmailItem(t *testing.T, it Item) string {
	t.Helper()
	rc, err := it.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	return string(b)
}

func TestGmailFolders(t *testing.T) {
	cfg := gmailTestConfig(t, &fakeGmail{history: "100"})
	got, err := ListIMAPFolders(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range got {
		names = append(names, f.Name)
	}
	want := "INBOX,[Gmail]/All Mail,[Gmail]/Sent Mail,Work/2019"
	if strings.Join(names, ",") != want {
		t.Fatalf("folders %v, want %s", names, want)
	}
	if got[2].Special != "sent" || got[1].Special != "all" {
		t.Errorf("special uses %+v", got)
	}
}

func TestGmailScanFullThenIncremental(t *testing.T) {
	f := &fakeGmail{history: "100", throttle: 2}
	cfg := gmailTestConfig(t, f)
	cfg.Folders = []string{"inbox", "Work/2019"}

	src := NewIMAPSource(cfg)
	items, err := src.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || items[0].Folder != "INBOX" || items[2].Folder != "Work/2019" {
		t.Fatalf("items %+v", items)
	}
	// Rate-limited fetches are retried.
	if body := readGmailItem(t, items[0]); !strings.Contains(body, "Subject: m1") {
		t.Fatalf("raw message %q", body)
	}
	res, ok := src.(SyncReporter).SyncResult()
	if !ok || res.Cursors["INBOX"].HistoryID != 100 || res.Cursors["Work/2019"].HistoryID != 100 {
		t.Fatalf("cursors %+v", res.Cursors)
	}
	for _, a := range f.auth {
		if a != "Bearer GAT" {
			t.Fatalf("auth header %q", a)
		}
	}

	// Next sync: only what history says was added, each message once.
	cfg.Incremental, cfg.Cursors, cfg.Folders = true, res.Cursors, []string{"INBOX"}
	f.history = "150"
	items, err = NewIMAPSource(cfg).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name != "gmail-m9.eml" {
		t.Fatalf("incremental items %+v", items)
	}
	if !strings.Contains(f.paths[len(f.paths)-1], "startHistoryId=100") {
		t.Fatalf("history request %s", f.paths[len(f.paths)-1])
	}

	// History too old: the folder is listed in full again.
	f.historyGone = true
	items, err = NewIMAPSource(cfg).Scan(context.Background())
	if err != nil || len(items) != 2 {
		t.Fatalf("after expired history: %d items, %v", len(items), err)
	}
}

func TestGmailUnknownFolder(t *testing.T) {
	cfg := gmailTestConfig(t, &fakeGmail{history: "1"})
	cfg.Folders = []string{"Nope"}
	if _, err := NewIMAPSource(cfg).Scan(context.Background()); err == nil || !strings.Contains(err.Error(), "[Gmail]/All Mail") {
		t.Fatalf("err = %v", err)
	}
}

// The Gmail source only ever reads.
func TestGmailReadOnly(t *testing.T) {
	f := &fakeGmail{history: "1"}
	cfg := gmailTestConfig(t, f)
	cfg.Folders = []string{"INBOX"}
	items, err := NewIMAPSource(cfg).Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		readGmailItem(t, it)
	}
	for _, p := range f.paths {
		if strings.Contains(p, "modify") || strings.Contains(p, "trash") || strings.Contains(p, "send") {
			t.Fatalf("write call %s", p)
		}
	}
}
