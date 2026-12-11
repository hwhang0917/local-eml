package server

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/store"
)

// The list offers "N more by pronunciation" on the first page.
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

	// The library's own request, made after the list is on screen.
	for url, want := range map[string]string{
		"/api/emails/sound-extra?q=cq":              `{"extra":2}`,
		"/api/emails/sound-extra?q=cq&group=thread": `{"extra":2}`,
		"/api/emails/sound-extra?q=cq+by:sound":     `{"extra":0}`,
		"/api/emails/sound-extra?q=":                `{"extra":0}`,
		"/api/emails/sound-extra?q=%E9%87%8D":       `{"extra":0}`,
	} {
		if body := strings.TrimSpace(get(url)); body != want {
			t.Errorf("%s: got %s, want %s", url, body, want)
		}
	}

	// The switch is gone: an old stored "off" changes nothing.
	if err := s.Store.SetSetting(ctx, "search_sound", "off"); err != nil {
		t.Fatal(err)
	}
	if body := get("/api/emails?q=cq&sound_extra=1"); !strings.Contains(body, `"sound_extra":2`) {
		t.Errorf("old setting hid the offer: %s", body)
	}
}
