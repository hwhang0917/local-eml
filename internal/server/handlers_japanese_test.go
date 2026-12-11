package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ikawaha/kagome-dict/ipa"

	"github.com/hwhang0917/local-eml/internal/japanese"
	"github.com/hwhang0917/local-eml/internal/netguard"
	"github.com/hwhang0917/local-eml/internal/store"
)

func japaneseState(t *testing.T, s *Server) japaneseStatus {
	t.Helper()
	rec := doJSON(t, s, http.MethodGet, "/api/search-settings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	var body searchSettings
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Japanese == nil {
		t.Fatalf("body %s: %v", rec.Body, err)
	}
	return *body.Japanese
}

// With the pack in place, mail already there and mail imported later both
// get readings in the background; removing the pack forgets them.
func TestJapanesePack(t *testing.T) {
	s, p := newDriftServer(t)
	ctx := context.Background()
	insert := func(sha, subject string) {
		if _, err := s.Store.InsertEmail(ctx, store.EmailRow{Email: store.Email{
			SHA256: strings.Repeat(sha, 64), Subject: subject}}); err != nil {
			t.Fatal(err)
		}
	}
	insert("a", "東京支社のご案内")

	st := japaneseState(t, s)
	if !st.Available || st.Installed || st.Size != japanese.PackSize {
		t.Fatalf("before: %+v", st)
	}

	// Offline mode refuses the download before anything starts.
	netguard.SetOffline(true)
	rec := doJSON(t, s, http.MethodPost, "/api/search/japanese", "")
	netguard.SetOffline(false)
	if rec.Code != http.StatusConflict {
		t.Fatalf("offline download: %d", rec.Code)
	}

	// Stand in for a finished download: a file of the pack's size, and the
	// dictionary the Go module embeds instead of reading it.
	if err := os.MkdirAll(p.Packs(), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(japanese.Path(p.Packs()))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(japanese.PackSize); err != nil {
		t.Fatal(err)
	}
	f.Close()
	s.japanese.load = func(string) (*japanese.Reader, error) { return japanese.FromDict(ipa.Dict()) }

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.StartJapanese(runCtx)
	waitRead := func(want int) {
		t.Helper()
		// Loading the dictionary takes over 10 s under -race on CI.
		deadline := time.Now().Add(2 * time.Minute)
		for {
			st := japaneseState(t, s)
			if st.Installed && !st.Indexing && st.Read == want {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("waiting for %d readings: %+v", want, st)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	waitRead(1)

	search := func(q string) int {
		_, total, err := s.Store.ListEmails(ctx, store.ListOptions{Query: q, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return total
	}
	if n := search("tokyo by:sound"); n != 1 {
		t.Fatalf("tokyo by:sound = %d", n)
	}

	// Mail that arrives later is read once its import is announced.
	insert("b", "大阪の会議")
	s.kickJapanese()
	waitRead(2)
	if n := search("oosaka by:sound"); n != 1 {
		t.Fatalf("oosaka by:sound = %d", n)
	}

	rec = doJSON(t, s, http.MethodDelete, "/api/search/japanese", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	if st := japaneseState(t, s); st.Installed || st.Read != 0 {
		t.Fatalf("after remove: %+v", st)
	}
	if n := search("tokyo by:sound"); n != 0 {
		t.Fatalf("tokyo by:sound after remove = %d", n)
	}
}

func TestJapanesePackDemo(t *testing.T) {
	s, _ := newDriftServer(t)
	s.Demo = true
	if st := japaneseState(t, s); st.Available {
		t.Fatal("available in the demo")
	}
	if rec := doJSON(t, s, http.MethodPost, "/api/search/japanese", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("demo download: %d", rec.Code)
	}
}
