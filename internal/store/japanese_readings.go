package store

import (
	"context"

	"github.com/hwhang0917/local-eml/internal/japanese"
)

// Japanese readings live in emails.reading_ja and only while the Japanese
// pack is installed: reading kanji needs its dictionary, so they are written
// in the background (BackfillJapanese) rather than at import, and the
// dictionary is loaded only for that. NULL means not read yet, '' means
// nothing Japanese to read. Removing the pack clears the column again.

// japaneseBatch is how many rows BackfillJapanese writes per transaction.
const japaneseBatch = 500

// JapanesePending is how many messages, attachment names and zip entry names
// have no Japanese reading yet.
func (s *Store) JapanesePending(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx,
		`SELECT (SELECT count(*) FROM emails WHERE reading_ja IS NULL)
		      + (SELECT count(*) FROM attachments WHERE reading_ja IS NULL)
		      + (SELECT count(*) FROM zip_entries WHERE reading_ja IS NULL)`).Scan(&n)
	return n, err
}

// JapaneseRead is how many messages have a Japanese reading to match.
func (s *Store) JapaneseRead(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx,
		`SELECT count(*) FROM emails WHERE reading_ja != ''`).Scan(&n)
	return n, err
}

// BackfillJapanese writes reading_ja for every message without one, reading
// subject and sender through rd, then for every attachment and zip entry
// name, and returns how many rows it wrote. progress is called after each
// batch with the running total. It stops early when ctx ends; the rest wait
// for the next run.
func (s *Store) BackfillJapanese(ctx context.Context, rd *japanese.Reader, progress func(done int)) (int, error) {
	done, err := s.backfillJapaneseEmails(ctx, rd, progress)
	if err != nil {
		return done, err
	}
	for t := range fileTables {
		for {
			n, some, err := s.backfillJapaneseFiles(ctx, rd, t)
			done += n
			if err != nil {
				return done, err
			}
			if some {
				s.readings.mark()
			}
			if n > 0 && progress != nil {
				progress(done)
			}
			if n < fileBatch {
				break
			}
			if ctx.Err() != nil {
				return done, ctx.Err()
			}
		}
	}
	return done, nil
}

func (s *Store) backfillJapaneseEmails(ctx context.Context, rd *japanese.Reader, progress func(done int)) (int, error) {
	done := 0
	var last int64 // walk by id so each batch starts where the last stopped
	for {
		type row struct {
			id   int64
			text string
		}
		var batch []row
		rows, err := s.DB.QueryContext(ctx,
			`SELECT id, COALESCE(subject, '') || ' ' || COALESCE(from_addr, '')
			 FROM emails WHERE reading_ja IS NULL AND id > ? ORDER BY id LIMIT ?`, last, japaneseBatch)
		if err != nil {
			return done, err
		}
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.id, &r.text); err != nil {
				rows.Close()
				return done, err
			}
			batch = append(batch, r)
			last = r.id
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
			text := ""
			if japanese.HasJapanese(r.text) {
				text = rd.Fold(r.text)
			}
			some = some || text != ""
			if _, err := tx.ExecContext(ctx,
				`UPDATE emails SET reading_ja = ? WHERE id = ?`, text, r.id); err != nil {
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
		if progress != nil {
			progress(done)
		}
		if ctx.Err() != nil {
			return done, ctx.Err()
		}
	}
}

// ClearJapanese forgets every Japanese reading, for when the pack is removed.
func (s *Store) ClearJapanese(ctx context.Context) error {
	for _, t := range []string{"emails", "attachments", "zip_entries"} {
		if _, err := s.DB.ExecContext(ctx,
			`UPDATE `+t+` SET reading_ja = NULL WHERE reading_ja IS NOT NULL`); err != nil {
			return err
		}
	}
	s.readings.reset()
	return nil
}
