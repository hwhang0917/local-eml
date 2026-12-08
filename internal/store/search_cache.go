package store

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// A search for a common word matches most of the library. Listing one page
// of it makes SQLite collect every match (about 100k ids at 100k messages)
// once to count them and again to sort them, about 0.25 s, and the next page
// or a return to the list repeats all of it. So a search's sorted ids are
// kept: one query fills them, and every page after that, and the count, read
// from memory.
//
// listGenSQL keeps a counter that moves on any write a search can see:
// messages (including read, star and category changes), their attachments,
// zip listings and addresses, folder membership, and categories. A cached list is used only
// while the counter hasn't moved. Triggers do the counting, so no write path
// can forget to.
var listGenSQL = `
CREATE TABLE IF NOT EXISTS list_gen (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  n INTEGER NOT NULL
);
INSERT OR IGNORE INTO list_gen (id, n) VALUES (1, 0);
` + listGenTriggers

var listGenTriggers = func() string {
	var b strings.Builder
	for _, t := range []string{"emails", "attachments", "zip_entries", "email_addrs", "categories", "email_folders"} {
		for _, ev := range []string{"INSERT", "DELETE", "UPDATE"} {
			fmt.Fprintf(&b, "CREATE TRIGGER IF NOT EXISTS list_gen_%s_%s AFTER %s ON %s\n"+
				"BEGIN UPDATE list_gen SET n = n + 1 WHERE id = 1; END;\n",
				t, strings.ToLower(ev), ev, t)
		}
	}
	return b.String()
}()

const (
	// searchCacheEntries is how many searches are kept: enough for a couple
	// of sort orders of the current search and the one before it.
	searchCacheEntries = 4
	// searchCacheMaxIDs bounds one entry (8 bytes an id).
	searchCacheMaxIDs = 2_000_000
	// searchCacheTTL drops an entry even if the counter missed a change.
	searchCacheTTL = 2 * time.Minute
)

// searchCacheOn lets tests compare against the uncached listing.
var searchCacheOn = true

type searchEntry struct {
	key  string
	gen  int64
	at   time.Time
	ids  []int64
	used time.Time
}

// searchCache is a small LRU of sorted match ids. The zero value is ready.
// Cached slices are shared: callers must not change them.
type searchCache struct {
	mu      sync.Mutex
	entries []*searchEntry
	filling map[string]bool
}

func (c *searchCache) startFill(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.filling[key] {
		return false
	}
	if c.filling == nil {
		c.filling = map[string]bool{}
	}
	c.filling[key] = true
	return true
}

func (c *searchCache) endFill(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.filling, key)
}

func (c *searchCache) get(key string, gen int64, now time.Time) ([]int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.entries {
		if e.key == key && e.gen == gen && now.Sub(e.at) < searchCacheTTL {
			e.used = now
			return e.ids, true
		}
	}
	return nil, false
}

func (c *searchCache) put(key string, gen int64, now time.Time, ids []int64) {
	if len(ids) > searchCacheMaxIDs {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, e := range c.entries {
		if e.key == key {
			c.entries[i] = &searchEntry{key: key, gen: gen, at: now, used: now, ids: ids}
			return
		}
	}
	if len(c.entries) < searchCacheEntries {
		c.entries = append(c.entries, &searchEntry{key: key, gen: gen, at: now, used: now, ids: ids})
		return
	}
	oldest := 0
	for i, e := range c.entries {
		if e.used.Before(c.entries[oldest].used) {
			oldest = i
		}
	}
	c.entries[oldest] = &searchEntry{key: key, gen: gen, at: now, used: now, ids: ids}
}

func (s *Store) listGen(ctx context.Context) (int64, error) {
	var n int64
	err := s.DB.QueryRowContext(ctx, `SELECT n FROM list_gen WHERE id = 1`).Scan(&n)
	return n, err
}

// usesSearchCache says whether a listing goes through the cache: one with a
// full-text condition, where matches are collected before sorting. Listings
// filtered only on columns walk an index and stop after a page, which is
// already fast. Masked searches (for AI agents) also depend on the secret
// scan state, which the counter doesn't follow.
func usesSearchCache(where string, opts ListOptions) bool {
	return searchCacheOn && !opts.MaskSecrets && strings.Contains(where, " MATCH ")
}

func searchKey(where string, args []any, sortCol, order string) string {
	return fmt.Sprintf("%s\x00%s %s\x00%#v", where, sortCol, order, args)
}

// cachedSearch returns the sorted ids of a search if they are cached and
// still current.
func (s *Store) cachedSearch(ctx context.Context, where string, args []any, sortCol, order string) ([]int64, bool, error) {
	gen, err := s.listGen(ctx)
	if err != nil {
		return nil, false, err
	}
	ids, ok := s.searches.get(searchKey(where, args, sortCol, order), gen, time.Now())
	return ids, ok, nil
}

// fillSearch collects and caches every id matching where, sorted for
// display. Sorting all matches by date is cheaper than counting them and
// sorting one page apart, so the newest-first listing fills the cache on the
// spot. Other orders need every match's sort value, which costs more than a
// one-page sort, so the page is served the old way and this runs after it,
// one fill per search at a time.
func (s *Store) fillSearch(ctx context.Context, where string, args []any, sortCol, order string) ([]int64, error) {
	key := searchKey(where, args, sortCol, order)
	// The generation is read before the query, so a write that lands
	// meanwhile leaves this entry stale for the next request.
	gen, err := s.listGen(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	ids, err := queryAll(ctx, s.DB, func(rs rowScanner) (int64, error) {
		var id int64
		return id, rs.Scan(&id)
	}, `SELECT id FROM emails `+where+` ORDER BY `+sortCol+` `+order+`, id `+order, args...)
	if err != nil {
		return nil, err
	}
	s.searches.put(key, gen, now, ids)
	return ids, nil
}

// fillSearchLater runs fillSearch in the background unless one is running.
func (s *Store) fillSearchLater(where string, args []any, sortCol, order string) {
	key := searchKey(where, args, sortCol, order)
	if !s.searches.startFill(key) {
		return
	}
	go func() {
		defer s.searches.endFill(key)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = s.fillSearch(ctx, where, args, sortCol, order)
	}()
}

// emailsByID loads the given messages, in the order given. An id that no
// longer exists is left out.
func (s *Store) emailsByID(ctx context.Context, ids []int64) ([]Email, error) {
	if len(ids) == 0 {
		return []Email{}, nil
	}
	ph := strings.Repeat("?,", len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := queryAll(ctx, s.DB, scanEmailValue,
		`SELECT `+emailCols+` FROM emails WHERE id IN (`+ph[:len(ph)-1]+`)`, args...)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]Email, len(rows))
	for _, e := range rows {
		byID[e.ID] = e
	}
	out := make([]Email, 0, len(ids))
	for _, id := range ids {
		if e, ok := byID[id]; ok {
			out = append(out, e)
		}
	}
	return out, nil
}
