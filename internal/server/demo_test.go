package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDemoGuard(t *testing.T) {
	cases := []struct {
		method, path string
		blocked      bool
	}{
		{http.MethodPost, "/api/imports/imap", true},
		{http.MethodPost, "/api/imports/s3", true},
		{http.MethodPost, "/api/imap/profiles", true},
		{http.MethodPost, "/api/imap/profiles/1/sync", true},
		{http.MethodPost, "/api/s3/profiles", true},
		{http.MethodPost, "/api/exports/s3", true},
		{http.MethodPut, "/api/backup", true},
		{http.MethodPost, "/api/backup/run", true},
		{http.MethodPut, "/api/mcp", true},
		{http.MethodGet, "/api/update/check", true},
		{http.MethodPost, MCPPath, true},
		{http.MethodGet, "/api/imap/profiles", false},
		{http.MethodGet, "/api/backup", false},
		{http.MethodGet, "/api/emails", false},
		{http.MethodGet, "/api/session", false},
	}
	for _, demo := range []bool{false, true} {
		s := newTestServer(t)
		s.Demo = demo
		r := s.Router()
		for _, c := range cases {
			req := newLoopbackRequest(c.method, c.path, strings.NewReader("{}"))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			refused := rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), "demo")
			if refused != (demo && c.blocked) {
				t.Errorf("demo=%v %s %s: status %d body %q", demo, c.method, c.path, rec.Code, rec.Body.String())
			}
		}
	}
}

func TestSessionReportsDemo(t *testing.T) {
	s := newTestServer(t)
	s.Demo = true
	rec := httptest.NewRecorder()
	s.Router().ServeHTTP(rec, newLoopbackRequest(http.MethodGet, "/api/session", nil))
	var got struct{ Demo bool }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || !got.Demo {
		t.Fatalf("session: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSessionReportsDemoOwnFiles(t *testing.T) {
	s := newTestServer(t)
	s.Demo, s.DemoOwnFiles = true, true
	rec := httptest.NewRecorder()
	s.Router().ServeHTTP(rec, newLoopbackRequest(http.MethodGet, "/api/session", nil))
	var got struct {
		Demo         bool `json:"demo"`
		DemoOwnFiles bool `json:"demo_own_files"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || !got.Demo || !got.DemoOwnFiles {
		t.Fatalf("session: %d %s", rec.Code, rec.Body.String())
	}
}
