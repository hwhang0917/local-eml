package server

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/importer"
	"github.com/hwhang0917/local-eml/internal/ziplist"
)

func TestZipEntriesHandler(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	_, _ = w.Create("docs/")
	fw, _ := w.CreateHeader(&zip.FileHeader{Name: "docs/plan.pdf", Flags: 0x1})
	_, _ = fw.Write([]byte("secret"))
	_ = w.Close()

	eml := strings.ReplaceAll(`From: a@example.com
Subject: zip
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary="B"

--B
Content-Type: text/plain

hi
--B
Content-Type: application/zip
Content-Disposition: attachment; filename="files.zip"
Content-Transfer-Encoding: base64

`+base64.StdEncoding.EncodeToString(buf.Bytes())+`
--B
Content-Type: application/zip
Content-Disposition: attachment; filename="bad.zip"

nope
--B--
`, "\n", "\r\n")
	p := newTestPaths(t)
	sha := strings.Repeat("d", 64)
	writeBlobAs(t, p, sha, eml)
	s := &Server{Importer: &importer.Importer{Paths: p}, Token: testToken}

	rec := doJSON(t, s, http.MethodGet, "/api/emails/"+sha+"/attachments/0/entries", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var l ziplist.Listing
	if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	if l.Files != 1 || l.Dirs != 1 || l.Encrypted != 1 || len(l.Entries) != 2 || !l.Entries[1].Encrypted {
		t.Fatalf("listing = %+v", l)
	}

	if rec := doJSON(t, s, http.MethodGet, "/api/emails/"+sha+"/attachments/1/entries", ""); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("broken zip status = %d, want 422", rec.Code)
	}
	if rec := doJSON(t, s, http.MethodGet, "/api/emails/"+sha+"/attachments/9/entries", ""); rec.Code != http.StatusNotFound {
		t.Errorf("out of range status = %d, want 404", rec.Code)
	}
}

func TestZipEntryHandler(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	add := func(h *zip.FileHeader, body string) {
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte(body))
	}
	add(&zip.FileHeader{Name: "docs/"}, "")
	add(&zip.FileHeader{Name: "docs/계약서.pdf"}, "%PDF-1.4")
	add(&zip.FileHeader{Name: "page.html"}, "<script>alert(1)</script>")
	add(&zip.FileHeader{Name: "logo.svg"}, "<svg/>")
	add(&zip.FileHeader{Name: "locked.txt", Flags: 0x1}, "secret")
	add(&zip.FileHeader{Name: "damaged.txt", Method: zip.Store}, "UNDAMAGED")
	_ = w.Close()
	data := bytes.Replace(buf.Bytes(), []byte("UNDAMAGED"), []byte("NOWBROKEN"), 1)

	eml := "Subject: zip\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"B\"\r\n\r\n" +
		"--B\r\nContent-Type: application/zip\r\nContent-Disposition: attachment; filename=\"files.zip\"\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString(data) + "\r\n--B--\r\n"
	p := newTestPaths(t)
	sha := strings.Repeat("e", 64)
	writeBlobAs(t, p, sha, eml)
	s := &Server{Importer: &importer.Importer{Paths: p}, Token: testToken}
	base := "/api/emails/" + sha + "/attachments/0/entries/"

	for _, c := range []struct {
		path, body, disposition, contentType, csp string
	}{
		{"0?inline=1", "%PDF-1.4", "inline", "application/pdf", "default-src 'none'"},
		{"0", "%PDF-1.4", "attachment", "application/pdf", ""},
		// HTML never renders in the app's origin, whatever the query says.
		{"1?inline=1", "<script>alert(1)</script>", "attachment", "application/octet-stream", ""},
		{"2?inline=1", "<svg/>", "inline", "image/svg+xml", sandboxCSP},
	} {
		rec := doJSON(t, s, http.MethodGet, base+c.path, "")
		h := rec.Header()
		if rec.Code != http.StatusOK || rec.Body.String() != c.body {
			t.Errorf("%s: status %d, body %q", c.path, rec.Code, rec.Body)
		}
		if d := h.Get("Content-Disposition"); !strings.HasPrefix(d, c.disposition+";") {
			t.Errorf("%s: disposition %q", c.path, d)
		}
		if h.Get("Content-Type") != c.contentType || h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: headers %v", c.path, h)
		}
		if c.csp != "" && h.Get("Content-Security-Policy") != c.csp {
			t.Errorf("%s: CSP %q", c.path, h.Get("Content-Security-Policy"))
		}
	}
	for path, want := range map[string]int{"3": http.StatusLocked, "0/text": http.StatusUnprocessableEntity, "3/text": http.StatusLocked, "4/text": http.StatusUnprocessableEntity, "9": http.StatusNotFound, "x": http.StatusBadRequest} {
		if rec := doJSON(t, s, http.MethodGet, base+path, ""); rec.Code != want {
			t.Errorf("%s: status %d, want %d", path, rec.Code, want)
		}
	}

	// Damaged data shows up mid-response: the connection drops, so the file
	// can't pass for a complete one.
	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler {
			t.Errorf("damaged file: recovered %v, want ErrAbortHandler", rec)
		}
	}()
	doJSON(t, s, http.MethodGet, base+"4", "")
	t.Error("damaged file was served as if complete")
}
