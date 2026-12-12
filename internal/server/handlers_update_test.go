package server

import (
	"net/http"
	"strings"
	"testing"
)

func TestUpdateNoticeSetting(t *testing.T) {
	s, _ := newDriftServer(t)

	// Nothing saved yet: the app checks on its own and skips nothing.
	rec := doJSON(t, s, http.MethodGet, "/api/update/notice", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"auto_check":true}` {
		t.Fatalf("default: %d %s", rec.Code, rec.Body)
	}

	if rec := doJSON(t, s, http.MethodPut, "/api/update/notice", `{"auto_check":true,"snoozed_until":"tomorrow"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad snooze time: %d %s", rec.Code, rec.Body)
	}

	body := `{"auto_check":false,"skipped":"v0.21.0","snoozed_until":"2026-12-13T00:00:00Z"}`
	if rec := doJSON(t, s, http.MethodPut, "/api/update/notice", body); rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	rec = doJSON(t, s, http.MethodGet, "/api/update/notice", "")
	if strings.TrimSpace(rec.Body.String()) != body {
		t.Fatalf("round trip: %s", rec.Body)
	}
}

func TestUpdateProgressIdle(t *testing.T) {
	s, _ := newDriftServer(t)
	rec := doJSON(t, s, http.MethodGet, "/api/update/progress", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"phase":"idle"`) {
		t.Fatalf("idle progress: %d %s", rec.Code, rec.Body)
	}
}
