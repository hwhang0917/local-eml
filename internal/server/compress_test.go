package server

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// JSON API responses are gzipped for clients that ask; the Library's
// 500-row page is ~300 kB raw and sits on the first-paint path.
func TestAPIJSONIsGzipped(t *testing.T) {
	r := newTestServer(t).Router()

	req := newLoopbackRequest(http.MethodGet, "/api/emails?limit=500", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	body, _ := io.ReadAll(zr)
	var v map[string]any
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("decoded body is not JSON: %v (%q)", err, body)
	}

	// No Accept-Encoding, no gzip.
	req = newLoopbackRequest(http.MethodGet, "/api/emails?limit=500", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q without Accept-Encoding", got)
	}
}
