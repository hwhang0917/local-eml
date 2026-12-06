package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hwhang0917/local-eml/internal/store"
)

func TestContactsHandlers(t *testing.T) {
	s := newTestServer(t)
	ctx := context.Background()
	for i, from := range []string{"Ann <ann@x.com>", "Ann <ann@x.com>", "bo@y.com"} {
		if _, err := s.Store.InsertEmail(ctx, store.EmailRow{Email: store.Email{
			SHA256: strings.Repeat(string(rune('a'+i)), 64), FromAddr: from,
			ToAddrs: []string{"me@z.com"}, SentAt: time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC),
		}}); err != nil {
			t.Fatal(err)
		}
	}

	rec := doJSON(t, s, http.MethodGet, "/api/contacts", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	var list struct {
		Total int             `json:"total"`
		Items []store.Contact `json:"items"`
		Me    []string        `json:"me"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if list.Total != 2 || list.Items[0].Address != "ann@x.com" || len(list.Me) != 1 {
		t.Errorf("list = %+v", list)
	}

	rec = doJSON(t, s, http.MethodGet, "/api/contacts/one?address=ANN%40x.com", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"count":2`) {
		t.Errorf("one: %d %s", rec.Code, rec.Body)
	}
	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodGet, "/api/contacts/one?address=nobody%40x.com", "", http.StatusNotFound},
		{http.MethodGet, "/api/contacts/one?address=nope", "", http.StatusBadRequest},
		{http.MethodPut, "/api/contacts/star", `{"address":"ann@x.com","starred":true}`, http.StatusNoContent},
		{http.MethodPut, "/api/contacts/me", `{"addresses":["me@z.com","bo@y.com"]}`, http.StatusNoContent},
		{http.MethodPut, "/api/contacts/me", `{"addresses":["junk"]}`, http.StatusBadRequest},
		{http.MethodPost, "/api/contacts/category", `{"address":"ann@x.com","category_id":1}`, http.StatusOK},
		{http.MethodPost, "/api/contacts/category", `{"address":"ann@x.com","category_id":99999}`, http.StatusBadRequest},
	} {
		if rec := doJSON(t, s, c.method, c.path, c.body); rec.Code != c.want {
			t.Errorf("%s %s: %d %s, want %d", c.method, c.path, rec.Code, rec.Body, c.want)
		}
	}
	rec = doJSON(t, s, http.MethodGet, "/api/contacts?starred=1", "")
	if !strings.Contains(rec.Body.String(), `"total":1`) || !strings.Contains(rec.Body.String(), `"starred":true`) {
		t.Errorf("starred list: %s", rec.Body)
	}
	rec = doJSON(t, s, http.MethodGet, "/api/emails?q=with%3Aann%40x.com", "")
	if !strings.Contains(rec.Body.String(), `"total":2`) {
		t.Errorf("with: search: %s", rec.Body)
	}
}
