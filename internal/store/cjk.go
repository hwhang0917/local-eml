package store

import (
	"context"
	"encoding/json"
	"strings"
)

// Chinese and Japanese search. The main index (emails_fts, unicode61) splits
// on spaces and punctuation, and Chinese and Japanese don't put spaces
// between words, so a whole run like 关于北京出差的安排 is one token. A search
// is a prefix match on tokens, so 关于北京 finds it but 北京 and 出差 never do.
//
// emails_fts_cjk fixes that without touching the main index: it holds only
// the CJK runs of each message, cut into overlapping two-character pieces
// (中国银行 → 中国 国银 银行), and a search for a CJK word looks for the same
// pieces (银行 → "银行", 北京出差 → "北京" AND "京出" AND "出差"). Every run also
// ends with its last character alone, so a one-character search ("株") can be
// a prefix match on the pieces and still find a character at the end of a run.
//
// The index keeps which column a piece is in but not where (detail=column),
// which makes it about half the size of a positional index, roughly the size
// of the CJK text it covers. The price is that a word of three or more characters matches when
// all its pieces are in the same field, even if not next to each other, which
// in practice is rare and only ever adds results.
//
// Like emails_fts it is contentless: a deleted email's rows are orphaned,
// which is harmless because email ids are never reused (see email_id_seq).
// emails.cjk_indexed marks rows already written, so the startup repair can
// fill in rows imported before the table existed.

const cjkFTSSchema = `
CREATE VIRTUAL TABLE IF NOT EXISTS emails_fts_cjk USING fts5(
  subject, from_addr, to_addrs, body_text,
  content='', tokenize='unicode61', detail=column
);`

// isCJK reports whether r is written without spaces between words: Han
// ideographs, kana and the iteration mark. Hangul is not: Korean puts spaces
// between words, so the main index already handles it.
func isCJK(r rune) bool {
	switch {
	case r >= 0x3041 && r <= 0x30FF: // hiragana, katakana (incl. ー and ・ which unicode61 drops)
		return r != 0x30FB
	case r >= 0x3400 && r <= 0x4DBF, // CJK extension A
		r >= 0x4E00 && r <= 0x9FFF,   // CJK unified ideographs
		r >= 0xF900 && r <= 0xFAFF,   // compatibility ideographs
		r >= 0x20000 && r <= 0x323AF, // extensions B–H
		r == 0x3005,                  // 々
		r >= 0x31F0 && r <= 0x31FF,   // katakana phonetic extensions
		r >= 0xFF66 && r <= 0xFF9D:   // half-width katakana
		return true
	}
	return false
}

func hasCJK(s string) bool {
	for _, r := range s {
		if isCJK(r) {
			return true
		}
	}
	return false
}

// cjkRuns returns the runs of CJK characters in s.
func cjkRuns(s string) [][]rune {
	var runs [][]rune
	var cur []rune
	for _, r := range s {
		if isCJK(r) {
			cur = append(cur, r)
			continue
		}
		if len(cur) > 0 {
			runs = append(runs, cur)
			cur = nil
		}
	}
	if len(cur) > 0 {
		runs = append(runs, cur)
	}
	return runs
}

// cjkIndexText is what emails_fts_cjk stores for s: the two-character pieces
// of each CJK run, then its last character. Everything else in s is left out;
// the main index has it.
func cjkIndexText(s string) string {
	runs := cjkRuns(s)
	if len(runs) == 0 {
		return ""
	}
	var b strings.Builder
	for _, run := range runs {
		for i := 0; i+1 < len(run); i++ {
			b.WriteRune(run[i])
			b.WriteRune(run[i+1])
			b.WriteByte(' ')
		}
		b.WriteRune(run[len(run)-1])
		b.WriteByte(' ')
	}
	return b.String()
}

// cjkQuery is the emails_fts_cjk MATCH expression for the CJK parts of a
// search term, or "" when it has none: every piece of every run must appear.
func cjkQuery(term string) string {
	var parts []string
	for _, run := range cjkRuns(term) {
		if len(run) == 1 {
			parts = append(parts, `"`+string(run)+`"*`)
			continue
		}
		for i := 0; i+1 < len(run); i++ {
			parts = append(parts, `"`+string(run[i:i+2])+`"`)
		}
	}
	return strings.Join(parts, " AND ")
}

// cjkLatinRest is what is left of term once its CJK runs are taken out, e.g.
// "Q3" from "Q3销售报告". The main index still has to match it.
func cjkLatinRest(term string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if isCJK(r) {
			return ' '
		}
		return r
	}, term))
}

// insertCJK writes row id's CJK pieces, if it has any, and marks it indexed.
func insertCJK(ctx context.Context, db execer, id int64, subject, from string, to []string, body string) error {
	toText := strings.Join(to, " ")
	if hasCJK(subject) || hasCJK(from) || hasCJK(toText) || hasCJK(body) {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO emails_fts_cjk (rowid, subject, from_addr, to_addrs, body_text)
			VALUES (?,?,?,?,?)`,
			id, cjkIndexText(subject), cjkIndexText(from), cjkIndexText(toText), cjkIndexText(body)); err != nil {
			return err
		}
	}
	_, err := db.ExecContext(ctx, `UPDATE emails SET cjk_indexed = 1 WHERE id = ?`, id)
	return err
}

// ListEmailsMissingCJK returns rows imported before emails_fts_cjk existed.
func (s *Store) ListEmailsMissingCJK(ctx context.Context) ([]BackfillRow, error) {
	return queryAll(ctx, s.DB, func(rs rowScanner) (BackfillRow, error) {
		var r BackfillRow
		err := rs.Scan(&r.ID, &r.SHA256)
		return r, err
	}, `SELECT id, sha256 FROM emails WHERE cjk_indexed IS NULL`)
}

// SetCJKIndex indexes a stored message's CJK text, given its body re-read
// from the blob. A row that was indexed meanwhile is left alone, so the
// repair never writes the same pieces twice.
func (s *Store) SetCJKIndex(ctx context.Context, id int64, body string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var subject, from, toJSON stringOrNull
	var done *int
	if err := tx.QueryRowContext(ctx,
		`SELECT subject, from_addr, to_addrs, cjk_indexed FROM emails WHERE id = ?`, id).
		Scan(&subject, &from, &toJSON, &done); err != nil {
		return err
	}
	if done != nil {
		return nil
	}
	var to []string
	_ = json.Unmarshal([]byte(toJSON), &to)
	if err := insertCJK(ctx, tx, id, string(subject), string(from), to, body); err != nil {
		return err
	}
	return tx.Commit()
}

// stringOrNull scans a nullable TEXT column as "" when NULL.
type stringOrNull string

func (s *stringOrNull) Scan(v any) error {
	switch x := v.(type) {
	case nil:
		*s = ""
	case string:
		*s = stringOrNull(x)
	case []byte:
		*s = stringOrNull(x)
	}
	return nil
}

// cjkMaskedLike is the masked-index test for a CJK term: rows with secrets
// keep their masked text in emails_fts_masked (which has content), and there
// are few of them, so a substring scan is enough. cols are the columns to
// look in.
func cjkMaskedLike(term string, cols ...string) (string, []any) {
	var conds []string
	var args []any
	for _, run := range cjkRuns(term) {
		pat := likeContains(string(run))
		var either []string
		for _, c := range cols {
			either = append(either, c+` LIKE ? ESCAPE '\'`)
			args = append(args, pat)
		}
		conds = append(conds, "("+strings.Join(either, " OR ")+")")
	}
	return `SELECT rowid FROM emails_fts_masked WHERE ` + strings.Join(conds, " AND "), args
}

// withCJK widens m, a main-index match of term, so a term with Chinese or
// Japanese in it also matches through emails_fts_cjk. col limits the match
// to one column ("" for all); maskedCols are the emails_fts_masked columns to
// scan for rows with secrets. Any non-CJK part of the term ("Q3" in
// "Q3销售") must still match the main index.
func withCJK(m textMatch, term, col string, maskedCols ...string) textMatch {
	q := cjkQuery(term)
	if q == "" {
		return m
	}
	if col != "" {
		q = col + " : (" + q + ")"
	}
	cond := `id IN (SELECT rowid FROM emails_fts_cjk WHERE emails_fts_cjk MATCH ?)`
	args := []any{q}
	if rest := cjkLatinRest(term); rest != "" {
		r := ftsPhrase(rest, false)
		if col != "" {
			r = col + " : " + r
		}
		cond += ` AND id IN (SELECT rowid FROM emails_fts WHERE emails_fts MATCH ?)`
		args = append(args, r)
	}
	m.cond = "(" + m.cond + " OR (" + cond + "))"
	m.args = append(m.args, args...)
	like, likeArgs := cjkMaskedLike(term, maskedCols...)
	m.maskedRowids += " UNION " + like
	m.maskedArgs = append(m.maskedArgs, likeArgs...)
	return m
}
