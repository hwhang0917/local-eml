package server

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/importer"
)

// A data: image big enough for the sanitizer to move out of the document.
var inlineImageBytes = []byte(strings.Repeat("p", 64<<10))

func newInlineTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	p := newTestPaths(t)
	sha := strings.Repeat("b", 64)
	html := `<p>hi</p><img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(inlineImageBytes) + `">`
	writeBlobAs(t, p, sha, "From: sender@example.com\nSubject: pasted screenshot\nMIME-Version: 1.0\nContent-Type: text/html\nContent-Transfer-Encoding: base64\n\n"+
		base64.StdEncoding.EncodeToString([]byte(html))+"\n")
	return &Server{Importer: &importer.Importer{Paths: p}, Token: testToken}, sha
}

// The body the viewer loads points at the image instead of carrying it, and
// the image comes back whole from where it points, under the body's CSP.
func TestLargeDataImageIsServedOutsideTheBody(t *testing.T) {
	s, sha := newInlineTestServer(t)
	imgURL := "/api/emails/" + sha + "/inline/0"

	rec := httptest.NewRecorder()
	s.Router().ServeHTTP(rec, newLoopbackRequest(http.MethodGet, "/api/emails/"+sha+"/html", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("html status = %d; body=%s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); !strings.Contains(body, `src="`+imgURL+`"`) || len(body) > 1024 {
		t.Fatalf("body still carries the image (%d bytes): %.200s", len(body), body)
	}
	if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "/api/emails/"+sha+"/inline/ ") {
		t.Errorf("body CSP does not allow its own inline images: %q", got)
	}

	rec = httptest.NewRecorder()
	s.Router().ServeHTTP(rec, newLoopbackRequest(http.MethodGet, imgURL, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("image status = %d; body=%s", rec.Code, rec.Body.String())
	}
	for header, want := range map[string]string{
		"Content-Type":            "image/png",
		"X-Content-Type-Options":  "nosniff",
		"Content-Disposition":     "inline",
		"Content-Security-Policy": "default-src 'none'; sandbox",
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if rec.Body.String() != string(inlineImageBytes) {
		t.Errorf("image body = %d bytes, want %d", rec.Body.Len(), len(inlineImageBytes))
	}
}

func TestInlineImageRejectsUnknownIndexes(t *testing.T) {
	s, sha := newInlineTestServer(t)
	for path, want := range map[string]int{
		"/inline/1":  http.StatusNotFound,
		"/inline/-1": http.StatusNotFound,
		"/inline/x":  http.StatusBadRequest,
	} {
		rec := httptest.NewRecorder()
		s.Router().ServeHTTP(rec, newLoopbackRequest(http.MethodGet, "/api/emails/"+sha+path, nil))
		if rec.Code != want {
			t.Errorf("%s: status = %d, want %d", path, rec.Code, want)
		}
	}
}
