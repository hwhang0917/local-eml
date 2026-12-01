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
