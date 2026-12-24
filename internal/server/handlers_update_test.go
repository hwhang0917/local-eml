package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/updater"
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

func TestWingetOffered(t *testing.T) {
	latest := &updater.Release{Tag: "v0.22.0", Body: "new"}
	byTag := 0
	oldByTag, oldLatest := releaseByTag, wingetLatest
	t.Cleanup(func() { releaseByTag, wingetLatest = oldByTag, oldLatest })
	releaseByTag = func(_ context.Context, tag string) (*updater.Release, error) {
		byTag++
		return &updater.Release{Tag: tag, Body: "old"}, nil
	}

	cases := []struct {
		winget string
		err    error
		want   string
	}{
		{"v0.21.0", nil, "v0.21.0"}, // winget PR not merged yet
		{"v0.22.0", nil, "v0.22.0"}, // winget caught up
		{"", errors.New("rate limited"), "v0.22.0"},
	}
	for _, tc := range cases {
		wingetLatest = func(context.Context) (string, error) { return tc.winget, tc.err }
		c := &wingetCache{}
		got := c.offered(context.Background(), latest, false)
		if got.Tag != tc.want {
			t.Errorf("winget %q err %v: offered %s, want %s", tc.winget, tc.err, got.Tag, tc.want)
		}
	}
	if byTag != 1 {
		t.Errorf("releaseByTag called %d times, want 1", byTag)
	}

	// Cached until GitHub's latest changes.
	calls := 0
	wingetLatest = func(context.Context) (string, error) { calls++; return "v0.21.0", nil }
	c := &wingetCache{}
	c.offered(context.Background(), latest, false)
	c.offered(context.Background(), latest, false)
	c.offered(context.Background(), &updater.Release{Tag: "v0.23.0"}, false)
	if calls != 2 {
		t.Errorf("winget list fetched %d times, want 2", calls)
	}
}

// Only an update this version can't read may point to another way to install
// it; one that fails the check must not.
func TestProvenanceFailure(t *testing.T) {
	for _, c := range []struct {
		err       error
		code, msg string
	}{
		{fmt.Errorf("%w: x", updater.ErrUnreadable), codeUnreadable, "too old"},
		{fmt.Errorf("%w: x", updater.ErrNoProvenance), "", "could not be verified as an official build"},
		{errors.New("fetch attestations: timeout"), "", "could not check this update's signature"},
	} {
		code, msg := provenanceFailure(c.err)
		if code != c.code || !strings.Contains(msg, c.msg) {
			t.Errorf("%v: got %q %q", c.err, code, msg)
		}
	}
}
