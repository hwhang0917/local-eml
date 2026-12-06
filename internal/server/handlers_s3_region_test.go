package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A misspelled AWS region must be refused before a job starts or a profile is
// saved; with a custom endpoint any region goes through.
func TestS3HandlersRejectMalformedAWSRegion(t *testing.T) {
	s := newTestServer(t)
	r := s.Router()

	post := func(path string, body map[string]any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		req := newLoopbackRequest(http.MethodPost, path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	for _, path := range []string{"/api/imports/s3", "/api/exports/s3"} {
		rec := post(path, map[string]any{"bucket": "b", "region": "ap-northeast-02"})
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"ap-northeast-2"`) {
			t.Errorf("%s: status %d body %q, want 400 suggesting ap-northeast-2", path, rec.Code, rec.Body.String())
		}
	}

	rec := post("/api/s3/profiles", map[string]any{"name": "p", "bucket": "b", "region": "ap-northeast-02"})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("profile with bad region: status %d, want 400", rec.Code)
	}
	rec = post("/api/s3/profiles", map[string]any{"name": "p", "bucket": "b", "region": "garage", "endpoint": "http://localhost:3900"})
	if rec.Code != http.StatusOK {
		t.Errorf("profile with custom endpoint: status %d body %q, want 200", rec.Code, rec.Body.String())
	}
}
