package store

import (
	"context"
	"database/sql"
)

// Blocked emails: messages deleted with "don't bring back". Only the SHA-256
// of the message's bytes is kept, which is all an import needs to recognize
// it. The same email from another kind of source (a Takeout .mbox instead of
// IMAP, say) has different bytes, so it isn't recognized.

const blockedEmailsSchema = `CREATE TABLE IF NOT EXISTS blocked_emails (
  sha256 TEXT PRIMARY KEY
) WITHOUT ROWID`

func blockEmails(ctx context.Context, tx *sql.Tx, shas []string) error {
	stmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO blocked_emails (sha256) VALUES (?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, sha := range shas {
		if _, err := stmt.ExecContext(ctx, sha); err != nil {
			return err
		}
	}
	return nil
}

// EmailBlocked reports whether imports must skip the message with this hash.
func (s *Store) EmailBlocked(ctx context.Context, sha string) (bool, error) {
	var blocked bool
	err := s.DB.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM blocked_emails WHERE sha256 = ?)`, sha).Scan(&blocked)
	return blocked, err
}

// CountBlockedEmails returns how many messages imports skip.
func (s *Store) CountBlockedEmails(ctx context.Context) (int64, error) {
	var n int64
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM blocked_emails`).Scan(&n)
	return n, err
}

// UnblockEmail lets imports bring one message back. A message that wasn't
// blocked is not an error.
func (s *Store) UnblockEmail(ctx context.Context, sha string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM blocked_emails WHERE sha256 = ?`, sha)
	return err
}

// UnblockAllEmails forgets every blocked message and returns how many there
// were.
func (s *Store) UnblockAllEmails(ctx context.Context) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM blocked_emails`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
