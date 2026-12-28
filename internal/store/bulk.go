package store

import (
	"context"
	"database/sql"
	"errors"
)

// ExpandThreads returns shas plus every visible message that shares a
// conversation with one of them, so a bulk action on a grouped row reaches
// the whole conversation. Unknown shas are kept: the caller's write decides
// what to do with them. Quarantined members stay out, as they do in the list.
func (s *Store) ExpandThreads(ctx context.Context, shas []string) ([]string, error) {
	seen := make(map[string]bool, len(shas))
	out := make([]string, 0, len(shas))
	add := func(sha string) {
		if !seen[sha] {
			seen[sha] = true
			out = append(out, sha)
		}
	}
	stmt, err := s.DB.PrepareContext(ctx, `
		SELECT sha256 FROM emails
		WHERE thread_id = (SELECT thread_id FROM emails WHERE sha256 = ?)
		  AND `+notQuarantined)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	for _, sha := range shas {
		add(sha)
		rows, err := stmt.QueryContext(ctx, sha)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var member string
			if err := rows.Scan(&member); err != nil {
				rows.Close()
				return nil, err
			}
			add(member)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SetEmailsRead sets the read state of every listed message in one
// transaction. It returns how many listed messages exist, and the shas whose
// state actually flipped: those are what an undo has to put back, since a
// message that was already read before "mark read" must stay read. Unknown
// shas are skipped rather than failing the batch: the list may be stale by a
// message or two.
func (s *Store) SetEmailsRead(ctx context.Context, shas []string, read bool) (int64, []string, error) {
	var n int64
	changed := []string{}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		get, err := tx.PrepareContext(ctx, `SELECT read FROM emails WHERE sha256 = ?`)
		if err != nil {
			return err
		}
		defer get.Close()
		set, err := tx.PrepareContext(ctx, `UPDATE emails SET read = ? WHERE sha256 = ?`)
		if err != nil {
			return err
		}
		defer set.Close()
		for _, sha := range shas {
			var was bool
			if err := get.QueryRowContext(ctx, sha).Scan(&was); errors.Is(err, sql.ErrNoRows) {
				continue
			} else if err != nil {
				return err
			}
			n++
			if was == read {
				continue
			}
			if _, err := set.ExecContext(ctx, read, sha); err != nil {
				return err
			}
			changed = append(changed, sha)
		}
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	return n, changed, nil
}

// PriorCategory groups messages by the category they had before a bulk
// category change; a nil CategoryID means they had none.
type PriorCategory struct {
	CategoryID *int64   `json:"category_id"`
	SHA256s    []string `json:"sha256s"`
}

// inTx runs fn in one transaction and commits when it returns nil.
func (s *Store) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteEmailsBySHA removes the rows of every listed message in one
// transaction and returns the shas it actually deleted, so the caller removes
// only those blobs. With block set, imports skip those messages from then on
// (see blocked.go). As with DeleteEmailBySHA, the contentless FTS entries
// stay behind and resolve to no row.
func (s *Store) DeleteEmailsBySHA(ctx context.Context, shas []string, block bool) ([]string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `DELETE FROM emails WHERE sha256 = ?`)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	deleted := make([]string, 0, len(shas))
	for _, sha := range shas {
		res, err := stmt.ExecContext(ctx, sha)
		if err != nil {
			return nil, err
		}
		if err := requireRow(res, ErrEmailNotFound); err != nil {
			if errors.Is(err, ErrEmailNotFound) {
				continue
			}
			return nil, err
		}
		deleted = append(deleted, sha)
	}
	if block {
		if err := blockEmails(ctx, tx, deleted); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return deleted, nil
}
