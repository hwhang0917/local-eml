package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hwhang0917/local-eml/internal/store"
)

// Built by concatenation so scanners don't flag the repository itself.
var testAWSKey = "AKIA" + "Z7XQ4K2M9P1R5T8W"

const secretBody = "Server access for the migration.\n" +
	"host: db.internal\npassword: hunter2xyz\n" +
	"Thanks!"

func secretEML(body string) string {
	return "From: Ops <ops@example.com>\r\nTo: me@example.com\r\nSubject: Server access\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=B\r\n\r\n" +
		"--B\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + strings.ReplaceAll(body, "\n", "\r\n") + "\r\n" +
		"--B\r\nContent-Type: text/plain; name=keys.txt\r\nContent-Disposition: attachment; filename=keys.txt\r\n\r\n" +
		"aws_access_key_id " + testAWSKey + "\r\n" +
		"--B--\r\n"
}

// newSecretMCPServer adds, next to the usual fixtures, a message holding a
// password and an AWS key, and one imported "before" masking existed.
func newSecretMCPServer(t *testing.T) (*Server, *httptest.Server, func(string) string) {
	t.Helper()
	s, ts, sha := newMCPServer(t)
	p := s.Importer.Paths
	ctx := context.Background()
	for _, r := range []struct {
		sha, subject, body string
	}{
		{sha("e"), "Server access", secretBody},
		{sha("f"), "Old wifi note", "office wifi password: oldwifi77 see you"},
	} {
		row := store.EmailRow{
			Email: store.Email{SHA256: r.sha, Subject: r.subject, FromAddr: "ops@example.com",
				SentAt: time.Date(2026, 3, 6, 9, 0, 0, 0, time.UTC), HasAttachments: true, AttachmentCount: 1},
			BodyText:    r.body,
			Attachments: []store.AttachmentMeta{{Index: 0, Filename: "keys.txt", ContentType: "text/plain", Size: 40}},
		}
		if _, err := s.Store.InsertEmail(ctx, row); err != nil {
			t.Fatal(err)
		}
		writeBlobAs(t, p, r.sha, secretEML(r.body))
	}
	// "f" predates the feature: no scan, no masked index row.
	if _, err := s.Store.DB.Exec(`UPDATE emails SET secret_scan = NULL, secret_count = NULL WHERE sha256 = ?`, sha("f")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.DB.Exec(`DELETE FROM emails_fts_masked WHERE rowid = (SELECT id FROM emails WHERE sha256 = ?)`, sha("f")); err != nil {
		t.Fatal(err)
	}
	return s, ts, sha
}

func setMaskSecrets(t *testing.T, s *Server, on bool) mcpInfo {
	t.Helper()
	body := `{"mask_secrets":false}`
	if on {
		body = `{"mask_secrets":true}`
	}
	rec := httptest.NewRecorder()
	s.Router().ServeHTTP(rec, newLoopbackRequest(http.MethodPut, "/api/mcp", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/mcp: %d %s", rec.Code, rec.Body)
	}
	return decodeInfo(t, rec)
}

func decodeInfo(t *testing.T, rec *httptest.ResponseRecorder) mcpInfo {
	t.Helper()
	var info mcpInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	return info
}

func TestMCPMasksSecretsInEveryTool(t *testing.T) {
	s, ts, sha := newSecretMCPServer(t)
	info := setMCP(t, s, true)
	if !info.MaskSecrets {
		t.Fatal("masking should be on by default")
	}
	cs := connectMCP(t, ts, info.Token)

	var mail readEmailOut
	if msg := call(t, cs, "read_email", map[string]any{"id": sha("e")}, &mail); msg != "" {
		t.Fatal(msg)
	}
	if strings.Contains(mail.Body, "hunter2xyz") || !strings.Contains(mail.Body, "password: [REDACTED:password]") {
		t.Errorf("body not masked: %q", mail.Body)
	}
	if mail.SecretsMasked != 1 || !strings.Contains(mail.Body, "host: db.internal") {
		t.Errorf("secrets_masked=%d body=%q", mail.SecretsMasked, mail.Body)
	}

	// Paging can't cut a secret in half and show both halves.
	var page readEmailOut
	for off := 0; off < mail.BodyChars; off += 7 {
		if msg := call(t, cs, "read_email", map[string]any{"id": sha("e"), "offset": off, "max_chars": 7}, &page); msg != "" {
			t.Fatal(msg)
		}
		if strings.Contains(page.Body, "hunt") || strings.Contains(page.Body, "2xyz") {
			t.Errorf("page at %d leaks: %q", off, page.Body)
		}
	}

	var att readAttachmentOut
	if msg := call(t, cs, "read_attachment", map[string]any{"email_id": sha("e"), "index": 0}, &att); msg != "" {
		t.Fatal(msg)
	}
	if strings.Contains(att.Text, testAWSKey) || att.SecretsMasked != 1 {
		t.Errorf("attachment not masked: %+v", att)
	}

	// Turning masking off applies from the next call, without reconnecting.
	if off := setMaskSecrets(t, s, false); off.MaskSecrets || !off.Enabled {
		t.Fatalf("mask off: %+v", off)
	}
	mail = readEmailOut{}
	if msg := call(t, cs, "read_email", map[string]any{"id": sha("e")}, &mail); msg != "" {
		t.Fatal(msg)
	}
	if !strings.Contains(mail.Body, "hunter2xyz") || mail.SecretsMasked != 0 {
		t.Errorf("mask off still masks: %+v", mail)
	}
}

func TestMCPSearchCannotRevealSecrets(t *testing.T) {
	s, ts, sha := newSecretMCPServer(t)
	cs := connectMCP(t, ts, setMCP(t, s, true).Token)

	search := func(q string) searchOut {
		t.Helper()
		var out searchOut
		if msg := call(t, cs, "search_emails", map[string]any{"query": q}, &out); msg != "" {
			t.Fatal(msg)
		}
		return out
	}
	has := func(out searchOut, id string) bool {
		for _, e := range out.Emails {
			if e.ID == id {
				return true
			}
		}
		return false
	}

	// Guessing the secret, spelling it out by prefix, or by phrase prefix
	// after its label: none may tell the agent it is there.
	for _, q := range []string{"hunter2xyz", "hunter2*", "hunt", "hun", `"password hunter2xyz"`, "password hunt",
		"subject:server hunter", "AKIAZ7XQ"} {
		if out := search(q); has(out, sha("e")) {
			t.Errorf("query %q found the secret's message", q)
		}
	}
	// Excluding the secret must not hide the message either.
	if out := search("-hunter2xyz server"); !has(out, sha("e")) {
		t.Errorf("negated secret changed the result: %+v", out)
	}
	// Everything else in it is still searchable, the label included.
	for _, q := range []string{"migration", "password", "db internal", "from:ops"} {
		if out := search(q); !has(out, sha("e")) {
			t.Errorf("query %q lost the message", q)
		}
	}

	// A message imported before masking existed can't be matched by words
	// until the backfill scans it, and the agent is told why.
	out := search("wifi")
	if has(out, sha("f")) || !strings.Contains(out.Note, "still being checked") {
		t.Errorf("unscanned message: %+v", out)
	}
	if out := search("after:2026-01"); out.Note != "" || !has(out, sha("f")) {
		t.Errorf("a query without words still lists it, without the note: %+v", out)
	}
	if n, err := s.Importer.BackfillSecretScan(context.Background()); err != nil || n != 1 {
		t.Fatalf("backfill: %d %v", n, err)
	}
	if out := search("wifi"); !has(out, sha("f")) || out.Note != "" {
		t.Errorf("after backfill: %+v", out)
	}
	if out := search("oldwifi77"); has(out, sha("f")) {
		t.Error("backfilled secret still searchable")
	}

	// With masking off, search reads the original text again.
	setMaskSecrets(t, s, false)
	if out := search("hunter2xyz"); !has(out, sha("e")) {
		t.Error("mask off: the user's own search should find it")
	}
}

func TestPutMCPNeedsAField(t *testing.T) {
	s, _, _ := newMCPServer(t)
	rec := httptest.NewRecorder()
	s.Router().ServeHTTP(rec, newLoopbackRequest(http.MethodPut, "/api/mcp", strings.NewReader(`{}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty PUT: %d", rec.Code)
	}
	// Turning masking off alone doesn't switch agent access on.
	if info := setMaskSecrets(t, s, false); info.Enabled || info.MaskSecrets {
		t.Errorf("%+v", info)
	}
}

// An attachment search can look at the subject of the message a file came in,
// so it must not tell an agent what a masked subject says.
func TestMCPAttachmentSearchDoesNotRevealSecrets(t *testing.T) {
	s, ts, sha := newSecretMCPServer(t)
	cs := connectMCP(t, ts, setMCP(t, s, true).Token)
	if _, err := s.Store.InsertEmail(context.Background(), store.EmailRow{
		Email: store.Email{SHA256: sha("8"), Subject: "Router password: hunter2xyz", FromAddr: "ops@example.com",
			SentAt: time.Date(2026, 3, 8, 9, 0, 0, 0, time.UTC), HasAttachments: true, AttachmentCount: 1},
		Attachments: []store.AttachmentMeta{{Index: 0, Filename: "router.pdf", ContentType: "application/pdf", Size: 40}},
	}); err != nil {
		t.Fatal(err)
	}
	total := func(q string) (int, string) {
		t.Helper()
		var out listAttachmentsOut
		if msg := call(t, cs, "list_attachments", map[string]any{"query": q}, &out); msg != "" {
			t.Fatal(msg)
		}
		return out.Total, out.Note
	}
	if n, _ := total("subject:router"); n != 1 {
		t.Errorf("subject:router = %d, want 1", n)
	}
	if n, _ := total("subject:hunter2xyz"); n != 0 {
		t.Errorf("a masked subject matched: %d", n)
	}
	if n, _ := total("subject:hunter"); n != 0 {
		t.Errorf("a masked subject matched by prefix: %d", n)
	}
	// One message in the fixtures is still unscanned.
	if _, note := total("subject:router"); !strings.Contains(note, "still being checked") {
		t.Errorf("note = %q", note)
	}
	if _, note := total("ext:pdf"); note != "" {
		t.Errorf("a search on files alone needs no note: %q", note)
	}
}
