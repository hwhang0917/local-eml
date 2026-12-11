package store

import (
	"context"
	"strings"
	"sync/atomic"

	"github.com/hwhang0917/local-eml/internal/japanese"
	"github.com/hwhang0917/local-eml/internal/pinyin"
)

// Search by pronunciation: pinyin for Chinese (bj or beijing finds 北京),
// and Japanese readings once the Japanese pack is installed (tokyo or
// とうきょう finds 東京; see japanese_readings.go).
//
// emails.reading_text holds the pinyin of the subject and sender (the
// same text 초성 search covers), written at import and filled in for older
// rows by BackfillReadings. NULL means not done yet, '' means nothing to read
// (no Chinese characters). emails.reading_ja is the same for Japanese.
//
// Unlike 초성, a pinyin query is plain Latin letters, which could just as well
// be an ordinary word: matching every "re" or "sh" against readings would
// flood the results. So readings only count when the query carries by:sound.
// Without it, the library asks how many more a by:sound search would find
// (ExtraBySound) and offers that as a one-click line under the results.

// soundOperator turns matching by pronunciation on for the whole query.
const soundOperator = "by:sound"

// readingsState caches whether any row has readings, so a library with no
// Chinese mail never pays for the extra count: 0 unknown, 1 none, 2 some.
type readingsState struct{ v atomic.Int32 }

func (r *readingsState) mark()  { r.v.Store(2) }
func (r *readingsState) reset() { r.v.Store(0) }

// HasReadings reports whether any message has readings to match.
func (s *Store) HasReadings(ctx context.Context) (bool, error) {
	switch s.readings.v.Load() {
	case 1:
		return false, nil
	case 2:
		return true, nil
	}
	var n int
	err := s.DB.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM emails WHERE reading_text != '' OR reading_ja != '')
		     OR EXISTS (SELECT 1 FROM attachments WHERE reading != '' OR reading_ja != '')
		     OR EXISTS (SELECT 1 FROM zip_entries WHERE reading != '' OR reading_ja != '')`).Scan(&n)
	if err != nil {
		return false, err
	}
	if n > 0 {
		s.readings.v.CompareAndSwap(0, 2)
		return true, nil
	}
	s.readings.v.CompareAndSwap(0, 1)
	return false, nil
}

// readingText is what reading_text stores for a message.
func readingText(subject, from string) string {
	return pinyin.Fold(subject + " " + from)
}

// readingsBatch is how many rows BackfillReadings writes per transaction.
const readingsBatch = 500

// BackfillReadings fills reading_text for rows imported before it existed and
// returns how many rows it wrote. It reads subject and sender from the row
// itself, so no message needs re-parsing, and stops early when ctx ends.
func (s *Store) BackfillReadings(ctx context.Context) (int, error) {
	done := 0
	for {
		type row struct {
			id            int64
			subject, from string
		}
		var batch []row
		rows, err := s.DB.QueryContext(ctx,
			`SELECT id, COALESCE(subject, ''), COALESCE(from_addr, '')
			 FROM emails WHERE reading_text IS NULL LIMIT ?`, readingsBatch)
		if err != nil {
			return done, err
		}
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.id, &r.subject, &r.from); err != nil {
				rows.Close()
				return done, err
			}
			batch = append(batch, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return done, err
		}
		if len(batch) == 0 {
			return done, nil
		}
		tx, err := s.DB.BeginTx(ctx, nil)
		if err != nil {
			return done, err
		}
		some := false
		for _, r := range batch {
			text := readingText(r.subject, r.from)
			some = some || text != ""
			if _, err := tx.ExecContext(ctx,
				`UPDATE emails SET reading_text = ? WHERE id = ?`, text, r.id); err != nil {
				_ = tx.Rollback()
				return done, err
			}
		}
		if err := tx.Commit(); err != nil {
			return done, err
		}
		if some {
			s.readings.mark()
		}
		done += len(batch)
		if ctx.Err() != nil {
			return done, ctx.Err()
		}
	}
}

// HasSoundOperator reports whether a query already matches by pronunciation.
func HasSoundOperator(raw string) bool {
	for _, c := range parseSearch(raw) {
		if c.isSound() {
			return true
		}
	}
	return false
}

// HasSoundTerms reports whether a query has a plain word that could be read
// as pinyin or a Japanese reading, i.e. whether by:sound could change its
// results.
func HasSoundTerms(raw string) bool {
	for _, c := range parseSearch(raw) {
		if c.field != "" || c.negate {
			continue
		}
		if pinyin.IsQuery(c.value) {
			return true
		}
		if _, ok := japanese.Query(c.value); ok {
			return true
		}
	}
	return false
}

func (c searchClause) isSound() bool {
	return c.field == "by" && strings.EqualFold(c.value, "sound") && !c.negate
}

// ExtraBySound is how many more messages the search would find with by:sound
// added, or 0 when it can't find more (no pinyin-like words, no readings, or
// already by:sound). total is what opts found without it.
func (s *Store) ExtraBySound(ctx context.Context, opts ListOptions, total int) (int, error) {
	if opts.MaskSecrets || HasSoundOperator(opts.Query) || !HasSoundTerms(opts.Query) {
		return 0, nil
	}
	if ok, err := s.HasReadings(ctx); err != nil || !ok {
		return 0, err
	}
	opts.Query += " " + soundOperator
	opts.Limit, opts.Offset = 1, 0
	_, withSound, err := s.ListEmails(ctx, opts)
	if err != nil {
		return 0, err
	}
	return max(withSound-total, 0), nil
}

// addBy handles by:sound, which searchConds reads before any word is added;
// it adds no condition of its own.
func (b *condBuilder) addBy(searchClause) {}

// soundMatch widens a plain word's match to its readings under by:sound.
func (b *condBuilder) soundMatch(m *textMatch, c searchClause) {
	if !b.sound || b.masked || c.negate {
		return
	}
	add := func(cond, arg string) {
		if m.extra != "" {
			cond = m.extra + " OR " + cond
		}
		m.extra = cond
		m.extraArgs = append(m.extraArgs, arg)
	}
	// Each reading is matched on the message (subject and sender) and on its
	// attachment and zip entry names.
	if pinyin.IsQuery(c.value) {
		arg := "%" + strings.ToLower(c.value) + "%"
		add(`reading_text LIKE ?`, arg)
		add(fileSoundMatch("reading"), arg)
		m.extraArgs = append(m.extraArgs, arg)
	}
	// Both kinds may apply: "lian" is pinyin and romaji alike.
	if q, ok := japanese.Query(c.value); ok {
		arg := "%" + q + "%"
		add(`reading_ja LIKE ?`, arg)
		add(fileSoundMatch("reading_ja"), arg)
		m.extraArgs = append(m.extraArgs, arg)
	}
}
