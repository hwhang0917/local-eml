package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/hwhang0917/local-eml/internal/redact"
)

// Secret masking for AI agents. The MCP tools mask passwords, keys and tokens
// in everything they return, but masking the output is not enough on its own:
// search would still match the original text, so an agent could confirm a
// guess ("hunter2" finds one message) or spell a secret out one prefix at a
// time ("password h*", "password hu*", ...). So every message is scanned once,
// on import or by the backfill, and those with secrets get a second index row
// holding their masked text. A masked search (ListOptions.MaskSecrets) reads
// that row for them and the normal index for everyone else.
//
// A row not yet scanned (secret_scan NULL, during the backfill) matches no
// word in a masked search: it can't be searched safely until it is scanned.

// maskedFields is the masked copy of a message's searchable text.
type maskedFields struct {
	subject, from, to, cc, body, chosung string
	count                                int
}

func maskFields(subject, from string, to, cc []string, body string) maskedFields {
	var m maskedFields
	var n int
	m.subject, n = redact.Mask(subject)
	m.count += n
	m.from, n = redact.Mask(from)
	m.count += n
	maskList := func(list []string) string {
		out := make([]string, len(list))
		for i, a := range list {
			out[i], n = redact.Mask(a)
			m.count += n
		}
		b, _ := json.Marshal(out)
		return string(b)
	}
	m.to, m.cc = maskList(stringsOrEmpty(to)), maskList(stringsOrEmpty(cc))
	m.body, n = redact.Mask(body)
	m.count += n
	m.chosung = toChosung(m.subject + " " + m.from)
	return m
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// writeSecretScan records the scan of row id and keeps its masked index row
// in step: present while the message has secrets, gone once it has none.
func writeSecretScan(ctx context.Context, db execer, id int64, m maskedFields) error {
	if _, err := db.ExecContext(ctx,
		`UPDATE emails SET secret_scan = ?, secret_count = ? WHERE id = ?`,
		redact.Version, m.count, id); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM emails_fts_masked WHERE rowid = ?`, id); err != nil {
		return err
	}
	if m.count == 0 {
		return nil
	}
	_, err := db.ExecContext(ctx, `
		INSERT INTO emails_fts_masked (rowid, subject, from_addr, to_addrs, body_text, cc_addrs, chosung)
		VALUES (?,?,?,?,?,?,?)`,
		id, m.subject, m.from, m.to, m.body, m.cc, m.chosung)
	return err
}

// ListEmailsNeedingSecretScan returns rows never scanned for secrets, or
// scanned by an older rule set.
func (s *Store) ListEmailsNeedingSecretScan(ctx context.Context) ([]BackfillRow, error) {
	return queryAll(ctx, s.DB, func(rs rowScanner) (BackfillRow, error) {
		var r BackfillRow
		err := rs.Scan(&r.ID, &r.SHA256)
		return r, err
	}, `SELECT id, sha256 FROM emails WHERE secret_scan IS NULL OR secret_scan < ?`, redact.Version)
}

// SetSecretScan scans a stored message, given its body text re-read from the
// blob, and records the result.
func (s *Store) SetSecretScan(ctx context.Context, id int64, body string) error {
	var subject, from, toJSON, ccJSON sql.NullString
	if err := s.DB.QueryRowContext(ctx,
		`SELECT subject, from_addr, to_addrs, cc_addrs FROM emails WHERE id = ?`, id).
		Scan(&subject, &from, &toJSON, &ccJSON); err != nil {
		return err
	}
	var to, cc []string
	_ = json.Unmarshal([]byte(toJSON.String), &to)
	_ = json.Unmarshal([]byte(ccJSON.String), &cc)
	m := maskFields(subject.String, from.String, to, cc, body)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := writeSecretScan(ctx, tx, id, m); err != nil {
		return err
	}
	return tx.Commit()
}

// CountSecretScanPending is how many messages a masked search can't match
// by text yet, because the backfill hasn't scanned them.
func (s *Store) CountSecretScanPending(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM emails WHERE secret_scan IS NULL OR secret_scan < ?`, redact.Version).Scan(&n)
	return n, err
}
