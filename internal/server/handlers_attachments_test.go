package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/importer"
)

const attachmentFixture = `From: sender@example.com
Subject: attachments
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary="B"

--B
Content-Type: text/plain

see attached
--B
Content-Type: image/png
Content-Disposition: attachment; filename="pixel.png"
Content-Transfer-Encoding: base64

iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==
--B
Content-Type: text/html
Content-Disposition: attachment; filename="page.html"

<script>alert(1)</script>
--B
Content-Type: application/pdf
Content-Disposition: attachment; filename="=?UTF-8?B?67aA7ISc67Cw7LmYLnBkZg==?="

%PDF-1.4 fake
--B--
`

func newAttachmentTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	p := newTestPaths(t)
	sha := strings.Repeat("b", 64)
	writeBlobAs(t, p, sha, attachmentFixture)
	return &Server{Importer: &importer.Importer{Paths: p}, Token: testToken}, sha
}

func TestAttachmentInlineOnlyForSafeTypes(t *testing.T) {
	s, sha := newAttachmentTestServer(t)
	get := func(path string) *httptest.ResponseRecorder { return doJSON(t, s, http.MethodGet, path, "") }

	// Without inline=1 the image stays a download.
	if d := get("/api/emails/" + sha + "/attachments/0").Header().Get("Content-Disposition"); !strings.HasPrefix(d, "attachment") {
		t.Errorf("default disposition = %q, want attachment", d)
	}

	// inline=1 on a safe type serves inline with the lockdown CSP.
	rec := get("/api/emails/" + sha + "/attachments/0?inline=1")
	if d := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(d, "inline") {
		t.Errorf("png inline disposition = %q, want inline", d)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); csp != "default-src 'none'; sandbox" {
		t.Errorf("png CSP = %q", csp)
	}

	// inline=1 on HTML must stay a download — it would execute in our origin.
	rec = get("/api/emails/" + sha + "/attachments/1?inline=1")
	if d := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(d, "attachment") {
		t.Errorf("html disposition = %q, want attachment despite inline=1", d)
	}

	// Non-ASCII filenames (부서배치.pdf) must go out RFC 2231-encoded, not as
	// raw UTF-8 header bytes that browsers decode as Latin-1 mojibake.
	rec = get("/api/emails/" + sha + "/attachments/2?inline=1")
	d := rec.Header().Get("Content-Disposition")
	if !strings.Contains(d, "filename*=utf-8''%EB%B6%80%EC%84%9C%EB%B0%B0%EC%B9%98.pdf") {
		t.Errorf("korean filename not RFC 2231 encoded: %q", d)
	}
	if !strings.HasPrefix(d, "inline") {
		t.Errorf("pdf disposition = %q, want inline", d)
	}
}

// An SVG may be shown, but only locked down: opened directly it must not run
// its scripts or load anything, and it must never lose that header.
func TestAttachmentInlineSVGIsSandboxed(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`
	parts := []struct {
		contentType, filename string
		inline                bool
	}{
		{"image/svg+xml", "logo.svg", true},
		{"IMAGE/SVG+XML; charset=utf-8", "logo.svg", true},
		{"image/svg", "logo.svg", true},
		{"application/octet-stream", "Logo.SVG", true},
		{"application/octet-stream", "logo.svg.html", false},
		{"text/html", "logo.svg", false},
	}
	var b strings.Builder
	b.WriteString("From: a@example.com\nSubject: svg\nMIME-Version: 1.0\nContent-Type: multipart/mixed; boundary=\"B\"\n\n--B\nContent-Type: text/plain\n\nhi\n")
	for _, p := range parts {
		b.WriteString("--B\nContent-Type: " + p.contentType + "\nContent-Disposition: attachment; filename=\"" + p.filename + "\"\n\n" + svg + "\n")
	}
	b.WriteString("--B--\n")
	paths := newTestPaths(t)
	sha := strings.Repeat("c", 64)
	writeBlobAs(t, paths, sha, b.String())
	s := &Server{Importer: &importer.Importer{Paths: paths}, Token: testToken}

	for i, p := range parts {
		url := fmt.Sprintf("/api/emails/%s/attachments/%d", sha, i)
		if d := doJSON(t, s, http.MethodGet, url, "").Header().Get("Content-Disposition"); !strings.HasPrefix(d, "attachment") {
			t.Errorf("%s %s: default disposition = %q, want attachment", p.contentType, p.filename, d)
		}
		h := doJSON(t, s, http.MethodGet, url+"?inline=1", "").Header()
		if !p.inline {
			if d := h.Get("Content-Disposition"); !strings.HasPrefix(d, "attachment") {
				t.Errorf("%s %s: disposition = %q, want attachment", p.contentType, p.filename, d)
			}
			continue
		}
		if d := h.Get("Content-Disposition"); !strings.HasPrefix(d, "inline") {
			t.Errorf("%s %s: disposition = %q, want inline", p.contentType, p.filename, d)
		}
		if ct := h.Get("Content-Type"); ct != "image/svg+xml" {
			t.Errorf("%s %s: type = %q", p.contentType, p.filename, ct)
		}
		if csp := h.Get("Content-Security-Policy"); csp != "default-src 'none'; sandbox" {
			t.Errorf("%s %s: CSP = %q", p.contentType, p.filename, csp)
		}
		if h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s %s: nosniff missing", p.contentType, p.filename)
		}
	}
}

func TestInlineSafe(t *testing.T) {
	for ct, want := range map[string]bool{
		"image/png":                true,
		"image/jpeg; name=\"x\"":   true,
		"image/svg+xml":            false,
		"application/pdf":          true,
		"audio/mpeg":               true,
		"video/mp4":                true,
		"text/plain":               true,
		"text/html":                false,
		"application/octet-stream": false,
	} {
		if got := inlineSafe(ct); got != want {
			t.Errorf("inlineSafe(%q) = %v, want %v", ct, got, want)
		}
	}
}
