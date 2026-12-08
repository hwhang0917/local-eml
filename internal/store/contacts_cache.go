package store

import (
	"context"
	"sync"
)

// dataGenSQL keeps a counter that moves whenever something the contact
// figures are computed from changes: a message added, deleted or
// (un)quarantined, its addresses or date edited, an address row written, an
// IMAP login renamed. Triggers do the counting, so no write path can forget
// to; reading it is one primary-key lookup. Created after every column the
// triggers name exists.
const dataGenSQL = `
CREATE TABLE IF NOT EXISTS data_gen (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  n INTEGER NOT NULL
);
INSERT OR IGNORE INTO data_gen (id, n) VALUES (1, 0);
CREATE TRIGGER IF NOT EXISTS data_gen_email_insert AFTER INSERT ON emails
BEGIN UPDATE data_gen SET n = n + 1 WHERE id = 1; END;
CREATE TRIGGER IF NOT EXISTS data_gen_email_delete AFTER DELETE ON emails
BEGIN UPDATE data_gen SET n = n + 1 WHERE id = 1; END;
CREATE TRIGGER IF NOT EXISTS data_gen_email_update
AFTER UPDATE OF flag, sent_at, from_addr, to_addrs, cc_addrs ON emails
BEGIN UPDATE data_gen SET n = n + 1 WHERE id = 1; END;
CREATE TRIGGER IF NOT EXISTS data_gen_addr_insert AFTER INSERT ON email_addrs
BEGIN UPDATE data_gen SET n = n + 1 WHERE id = 1; END;
CREATE TRIGGER IF NOT EXISTS data_gen_addr_delete AFTER DELETE ON email_addrs
BEGIN UPDATE data_gen SET n = n + 1 WHERE id = 1; END;
CREATE TRIGGER IF NOT EXISTS data_gen_addr_update AFTER UPDATE ON email_addrs
BEGIN UPDATE data_gen SET n = n + 1 WHERE id = 1; END;
CREATE TRIGGER IF NOT EXISTS data_gen_imap_insert AFTER INSERT ON imap_profiles
BEGIN UPDATE data_gen SET n = n + 1 WHERE id = 1; END;
CREATE TRIGGER IF NOT EXISTS data_gen_imap_delete AFTER DELETE ON imap_profiles
BEGIN UPDATE data_gen SET n = n + 1 WHERE id = 1; END;
CREATE TRIGGER IF NOT EXISTS data_gen_imap_update AFTER UPDATE OF username ON imap_profiles
BEGIN UPDATE data_gen SET n = n + 1 WHERE id = 1; END;
`

// contactsCache holds the two whole-archive figures the contact pages need
// on every request: every contact's totals (aggregateContacts over all of
// email_addrs, about 0.6 s at 100k messages) and the guessed owner addresses
// (guessMe, about 70 ms). Both are kept until data_gen moves.
//
// The zero value is ready to use. Cached maps and slices are shared: callers
// must not change them.
type contactsCache struct {
	mu sync.Mutex

	aggsGen int64
	aggs    map[string]*contactAgg // nil until computed

	meGen   int64
	me      []string
	meValid bool
}

func (s *Store) dataGen(ctx context.Context) (int64, error) {
	var n int64
	err := s.DB.QueryRowContext(ctx, `SELECT n FROM data_gen WHERE id = 1`).Scan(&n)
	return n, err
}

// allContacts is aggregateContacts(ctx, "") through the cache. Two requests
// that miss at once both compute; the second result simply replaces the
// first. The generation is read before computing, so a write that lands
// meanwhile leaves the entry already stale for the next request.
func (s *Store) allContacts(ctx context.Context) (map[string]*contactAgg, error) {
	gen, err := s.dataGen(ctx)
	if err != nil {
		return nil, err
	}
	c := &s.contacts
	c.mu.Lock()
	if c.aggs != nil && c.aggsGen == gen {
		aggs := c.aggs
		c.mu.Unlock()
		return aggs, nil
	}
	c.mu.Unlock()

	aggs, err := s.aggregateContacts(ctx, "")
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.aggs, c.aggsGen = aggs, gen
	c.mu.Unlock()
	return aggs, nil
}

// cachedGuessMe is guessMe through the cache.
func (s *Store) cachedGuessMe(ctx context.Context) ([]string, error) {
	gen, err := s.dataGen(ctx)
	if err != nil {
		return nil, err
	}
	c := &s.contacts
	c.mu.Lock()
	if c.meValid && c.meGen == gen {
		me := c.me
		c.mu.Unlock()
		return me, nil
	}
	c.mu.Unlock()

	me, err := s.guessMe(ctx)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.me, c.meGen, c.meValid = me, gen, true
	c.mu.Unlock()
	return me, nil
}
