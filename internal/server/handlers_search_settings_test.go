package server

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/store"
)

// The list offers "N more by pronunciation" on the first page, unless the
// setting is off; by:sound itself works either way.
func TestSoundExtra(t *testing.T) {
	s, _ := newDriftServer(t)
	ctx := context.Background()
	for i, subj := range []string{"重庆分公司会议纪要", "重慶分公司", "CQ notes"} {
		if _, err := s.Store.InsertEmail(ctx, store.EmailRow{Email: store.Email{
			SHA256: strings.Repeat(string(rune('a'+i)), 64), Subject: subj}}); err != nil {
			t.Fatal(err)
		}
	}
	get := func(url string) string {
		rec := doJSON(t, s, http.MethodGet, url, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", url, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	if body := get("/api/search-settings"); !strings.Contains(body, `"sound":true`) {
		t.Fatalf("default setting: %s", body)
	}
	if body := get("/api/emails?q=cq&sound_extra=1"); !strings.Contains(body, `"total":1`) || !strings.Contains(body, `"sound_extra":2`) {
		t.Errorf("offer: %s", body)
	}
	if body := get("/api/emails?q=cq"); strings.Contains(body, `sound_extra`) {
		t.Errorf("counted without asking: %s", body)
	}
	if body := get("/api/emails?q=cq&sound_extra=1&offset=50"); strings.Contains(body, `sound_extra`) {
		t.Errorf("counted on a later page: %s", body)
	}
	if body := get("/api/emails?q=cq+by:sound&sound_extra=1"); !strings.Contains(body, `"total":3`) || strings.Contains(body, `sound_extra`) {
		t.Errorf("by:sound: %s", body)
	}

	if rec := doJSON(t, s, http.MethodPut, "/api/search-settings", `{"sound":false}`); rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	if body := get("/api/emails?q=cq&sound_extra=1"); strings.Contains(body, `sound_extra`) {
		t.Errorf("offered while off: %s", body)
	}
	if body := get("/api/emails?q=cq+by:sound"); !strings.Contains(body, `"total":3`) {
		t.Errorf("by:sound while off: %s", body)
	}
}
