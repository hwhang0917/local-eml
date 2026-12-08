package store

import (
	"context"
	"fmt"
	"math/rand"
	"testing"
	"time"
)

func seedSearchStore(t *testing.T, n int) *Store {
	t.Helper()
	s := newTestStore(t)
	ctx := context.Background()
	r := rand.New(rand.NewSource(3))
	words := []string{"invoice", "meeting", "zebra", "lunch", "report"}
	for i := 0; i < n; i++ {
		body := words[r.Intn(len(words))] + " " + words[r.Intn(len(words))]
		row := EmailRow{Email: Email{
			SHA256:   fmt.Sprintf("%064x", i+1),
			Subject:  fmt.Sprintf("subject %d %s", r.Intn(20), words[r.Intn(len(words))]),
			FromAddr: fmt.Sprintf("sender%d@example.com", r.Intn(15)),
			// Coarse times so many share a second and the tie-break matters.
			SentAt:  time.Unix(int64(1_700_000_000+r.Intn(40)*3600), 0),
			Starred: r.Intn(4) == 0,
		}, BodyText: body}
		if _, err := s.InsertEmail(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func listIDs(t *testing.T, s *Store, o ListOptions) ([]int64, int) {
	t.Helper()
	got, total, err := s.ListEmails(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, len(got))
	for i, e := range got {
		ids[i] = e.ID
	}
	return ids, total
}

func withSearchCache(t *testing.T, on bool) {
	t.Helper()
	old := searchCacheOn
	searchCacheOn = on
	t.Cleanup(func() { searchCacheOn = old })
}

// waitFills waits for background fills so the next call reads the cache.
func waitFills(s *Store) {
	for {
		s.searches.mu.Lock()
		n := len(s.searches.filling)
		s.searches.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// Every page of a cached search must equal the uncached listing: same rows,
// same order (ties included), same total, for every sort and direction.
func TestSearchCacheMatchesUncached(t *testing.T) {
	s := seedSearchStore(t, 400)
	for _, q := range []string{"invoice", "zebra", "invoice -lunch", "meeting is:starred", "report from:sender3", "nosuchword"} {
		for _, sortBy := range []string{"", "from_addr", "subject", "size_bytes", "imported_at"} {
			for _, order := range []string{"", "asc"} {
				for _, off := range []int{0, 7, 50, 390} {
					o := ListOptions{Query: q, Sort: sortBy, Order: order, Limit: 25, Offset: off}
					withSearchCache(t, false)
					want, wantTotal := listIDs(t, s, o)
					withSearchCache(t, true)
					for pass := 0; pass < 2; pass++ { // a miss, then a hit
						got, total := listIDs(t, s, o)
						if total != wantTotal || fmt.Sprint(got) != fmt.Sprint(want) {
							t.Fatalf("%+v pass %d:\n got %v (%d)\nwant %v (%d)", o, pass, got, total, want, wantTotal)
						}
						waitFills(s)
					}
				}
			}
		}
	}
}

// A change to anything a search can filter on must show up on the next
// listing, not after the cache expires.
func TestSearchCacheFollowsChanges(t *testing.T) {
	ctx := context.Background()
	s := seedSearchStore(t, 60)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO categories (name, color) VALUES ('work', '#ff0000')`); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		query  string
		change string
	}{
		{"invoice", `DELETE FROM emails WHERE id = (SELECT MIN(rowid) FROM emails_fts WHERE emails_fts MATCH 'invoice')`},
		{"invoice is:starred", `UPDATE emails SET starred = 1 - starred WHERE id IN (SELECT rowid FROM emails_fts WHERE emails_fts MATCH 'invoice')`},
		{"invoice is:unread", `UPDATE emails SET read = 1 WHERE id IN (SELECT rowid FROM emails_fts WHERE emails_fts MATCH 'invoice') AND id % 2 = 0`},
		{"invoice", `UPDATE emails SET flag = 'spam' WHERE id IN (SELECT rowid FROM emails_fts WHERE emails_fts MATCH 'invoice') AND id % 3 = 0`},
		{"invoice category:work", `UPDATE emails SET category_id = (SELECT id FROM categories WHERE name = 'work') WHERE id % 2 = 1`},
		{"meeting", `INSERT INTO attachments (email_id, idx, filename, content_type, size_bytes) SELECT id, 99, 'meeting-notes.pdf', 'application/pdf', 1 FROM emails WHERE id NOT IN (SELECT rowid FROM emails_fts WHERE emails_fts MATCH 'meeting') LIMIT 1`},
	}
	sorts := []string{"", "from_addr"}
	for _, c := range cases {
		withSearchCache(t, false)
		before, _ := listIDs(t, s, ListOptions{Query: c.query, Limit: 500})
		withSearchCache(t, true)
		for _, sortBy := range sorts {
			o := ListOptions{Query: c.query, Sort: sortBy, Limit: 500}
			listIDs(t, s, o)
			waitFills(s)
			listIDs(t, s, o) // now served from the cache
		}
		if _, err := s.DB.ExecContext(ctx, c.change); err != nil {
			t.Fatalf("%s: %v", c.change, err)
		}
		for _, sortBy := range sorts {
			o := ListOptions{Query: c.query, Sort: sortBy, Limit: 500}
			withSearchCache(t, true)
			got, total := listIDs(t, s, o)
			withSearchCache(t, false)
			want, wantTotal := listIDs(t, s, o)
			if total != wantTotal || fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("%q sort %q after %q: cached %d rows, fresh %d rows", c.query, sortBy, c.change, total, wantTotal)
			}
			if sortBy == "" && fmt.Sprint(before) == fmt.Sprint(want) {
				t.Fatalf("%q: the change did not alter the result, so the case tests nothing", c.query)
			}
		}
	}
}

// Searches without a text match keep the uncached path, and a cached list is
// shared only between identical searches.
func TestSearchCacheScope(t *testing.T) {
	if usesSearchCache("WHERE starred = 1", ListOptions{}) {
		t.Error("a column-only filter should not use the cache")
	}
	if usesSearchCache("WHERE id IN (SELECT rowid FROM emails_fts_masked WHERE emails_fts_masked MATCH ?)", ListOptions{MaskSecrets: true}) {
		t.Error("masked searches should not use the cache")
	}
	a := searchKey("WHERE x MATCH ?", []any{"invoice"}, "sent_at", "DESC")
	b := searchKey("WHERE x MATCH ?", []any{"invoices"}, "sent_at", "DESC")
	c := searchKey("WHERE x MATCH ?", []any{"invoice"}, "sent_at", "ASC")
	if a == b || a == c {
		t.Error("different searches share a cache key")
	}
}
