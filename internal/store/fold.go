package store

import (
	"context"
	"encoding/json"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Accent-insensitive search for European scripts. The main index (emails_fts,
// unicode61 with remove_diacritics 2) already folds case everywhere and
// strips accents from Latin letters, so cafe finds Café and muller finds
// Müller. It leaves alone everything that isn't a Latin letter plus a mark:
//
//   - letters that are their own letter: ß, ł, ø, æ, œ, đ, ð, þ, ħ, Turkish ı
//   - Greek accents (Καλημέρα is not καλημερα) and final sigma (ς vs σ)
//   - Cyrillic marks (ёлка is not елка)
//
// fold handles those too. emails_fts_fold holds, for each message, only the
// words whose fold differs from what unicode61 makes of them (Straße is
// stored as strasse, Καλημέρα as καλημερα), so a mailbox in English or Korean
// adds next to nothing to it. A search looks the folded term up there as
// well as in the main index (withFold).
//
// The index keeps which column a word is in but not where (detail=column),
// like emails_fts_cjk. A quoted phrase is matched through it word by word,
// which only ever adds results. Like emails_fts it is contentless, and
// emails.fold_indexed marks rows already written so the startup repair can
// fill in older ones.
//
// web/src/lib/highlight.ts mirrors fold so the list highlights what matched.

const foldFTSSchema = `
CREATE VIRTUAL TABLE IF NOT EXISTS emails_fts_fold USING fts5(
  subject, from_addr, to_addrs, body_text,
  content='', tokenize='unicode61 remove_diacritics 2', detail=column
);`

// foldLetters are letters that fold to other letters rather than by dropping
// a mark. Keys are lower case.
var foldLetters = map[rune]string{
	'ß': "ss", 'ł': "l", 'ø': "o", 'æ': "ae", 'œ': "oe", 'ı': "i",
	'đ': "d", 'ð': "d", 'þ': "th", 'ħ': "h", 'ŀ': "l", 'ſ': "s",
	'ς': "σ",
}

// foldKeep are letters that only look like a letter plus a mark: й is its own
// letter in Russian (мой is not мои), as are Belarusian ў and Ukrainian ї.
var foldKeep = map[rune]bool{'й': true, 'ў': true, 'ї': true}

// foldScripts are the scripts whose marks fold drops. Others keep theirs:
// Japanese が is not か, and Hangul decomposes into jamo.
var foldScripts = []*unicode.RangeTable{unicode.Latin, unicode.Greek, unicode.Cyrillic}

// foldRune is what fold makes of one character.
func foldRune(r rune) string {
	r = unicode.ToLower(r)
	if s, ok := foldLetters[r]; ok {
		return s
	}
	if foldKeep[r] || r < 0x80 || !unicode.In(r, foldScripts...) {
		return string(r)
	}
	var b strings.Builder
	for _, d := range norm.NFD.String(string(r)) {
		if unicode.Is(unicode.Mn, d) {
			continue
		}
		if s, ok := foldLetters[d]; ok { // ǿ is ø plus a mark
			b.WriteString(s)
			continue
		}
		b.WriteRune(d)
	}
	return b.String()
}

// fold lowercases s, drops accents from Latin, Greek and Cyrillic letters
// and spells out the letters in foldLetters: Straße → strasse, Καλημέρα →
// καλημερα, Łódź → lodz.
func fold(s string) string {
	var b strings.Builder
	for _, r := range s {
		b.WriteString(foldRune(r))
	}
	return b.String()
}

// mainIndexRune is roughly what unicode61 with remove_diacritics 2 makes of
// r: lower case, and Latin letters without their marks.
func mainIndexRune(r rune) string {
	r = unicode.ToLower(r)
	if r < 0x80 || !unicode.Is(unicode.Latin, r) {
		return string(r)
	}
	var b strings.Builder
	for _, d := range norm.NFD.String(string(r)) {
		if !unicode.Is(unicode.Mn, d) {
			b.WriteRune(d)
		}
	}
	return b.String()
}

// needsFold reports whether the main index can't find s by its folded form,
// i.e. s has a character the main index keeps but fold changes.
func needsFold(s string) bool {
	for _, r := range s {
		if r >= 0x80 && foldRune(r) != mainIndexRune(r) {
			return true
		}
	}
	return false
}

// isWordRune is a character unicode61 keeps inside a token.
func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Mn, r)
}

// words splits s into words the way unicode61 does, near enough.
func words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !isWordRune(r) })
}

// foldIndexText is what emails_fts_fold stores for s: the folded form of each
// word the main index can't find by it, once each.
func foldIndexText(s string) string {
	var b strings.Builder
	seen := map[string]bool{}
	for _, w := range words(s) {
		if !needsFold(w) {
			continue
		}
		f := fold(w)
		if seen[f] {
			continue
		}
		seen[f] = true
		b.WriteString(f)
		b.WriteByte(' ')
	}
	return b.String()
}

// insertFold writes row id's folded words, if it has any, and marks it
// indexed.
func insertFold(ctx context.Context, db execer, id int64, subject, from string, to []string, body string) error {
	toText := strings.Join(to, " ")
	s, f, t, bd := foldIndexText(subject), foldIndexText(from), foldIndexText(toText), foldIndexText(body)
	if s != "" || f != "" || t != "" || bd != "" {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO emails_fts_fold (rowid, subject, from_addr, to_addrs, body_text)
			VALUES (?,?,?,?,?)`, id, s, f, t, bd); err != nil {
			return err
		}
	}
	_, err := db.ExecContext(ctx, `UPDATE emails SET fold_indexed = 1 WHERE id = ?`, id)
	return err
}

// ListEmailsMissingFold returns rows imported before emails_fts_fold existed.
func (s *Store) ListEmailsMissingFold(ctx context.Context) ([]BackfillRow, error) {
	return queryAll(ctx, s.DB, func(rs rowScanner) (BackfillRow, error) {
		var r BackfillRow
		err := rs.Scan(&r.ID, &r.SHA256)
		return r, err
	}, `SELECT id, sha256 FROM emails WHERE fold_indexed IS NULL`)
}

// SetFoldIndex indexes a stored message's folded words, given its body
// re-read from the blob. A row indexed meanwhile is left alone.
func (s *Store) SetFoldIndex(ctx context.Context, id int64, body string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var subject, from, toJSON stringOrNull
	var done *int
	if err := tx.QueryRowContext(ctx,
		`SELECT subject, from_addr, to_addrs, fold_indexed FROM emails WHERE id = ?`, id).
		Scan(&subject, &from, &toJSON, &done); err != nil {
		return err
	}
	if done != nil {
		return nil
	}
	var to []string
	_ = json.Unmarshal([]byte(toJSON), &to)
	if err := insertFold(ctx, tx, id, string(subject), string(from), to, body); err != nil {
		return err
	}
	return tx.Commit()
}

// hasFoldableLetter reports whether s has a Latin, Greek or Cyrillic letter,
// the only words emails_fts_fold can hold.
func hasFoldableLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) && unicode.In(r, foldScripts...) {
			return true
		}
	}
	return false
}

// withFold widens m, a main-index match of term, so the term also matches
// regardless of the accents and letters fold evens out: strasse finds
// Straße, Straße finds Strasse, καλημερα finds Καλημέρα. A word matches
// folded in emails_fts_fold, or (when folding changes it) folded in the main
// index. The last word is a prefix unless the term is exact. col limits the
// match to one column ("" for all).
//
// In a quoted phrase, every word must match, as typed or folded, and at
// least one of them folded; a phrase whose words all match as typed is m's
// to find, in order.
//
// Rows with secrets are matched for AI agents through emails_fts_masked only,
// which has no folded words, so those keep the plain accent rules.
func withFold(m textMatch, term, col string, exact bool) textMatch {
	if !hasFoldableLetter(term) {
		return m
	}
	ws := words(term)
	if len(ws) == 0 {
		return m
	}
	match := func(table, w string, prefix bool) (string, any) {
		q := ftsPhrase(w, !prefix)
		if col != "" {
			q = col + " : " + q
		}
		return `id IN (SELECT rowid FROM ` + table + ` WHERE ` + table + ` MATCH ?)`, q
	}
	var folded, either []string
	var foldedArgs, eitherArgs []any
	for i, w := range ws {
		prefix := !exact && i == len(ws)-1
		f := fold(w)
		c, a := match("emails_fts_fold", f, prefix)
		fc, fa := []string{c}, []any{a}
		if needsFold(w) {
			c, a = match("emails_fts", f, prefix)
			fc, fa = append(fc, c), append(fa, a)
		}
		folded = append(folded, "("+strings.Join(fc, " OR ")+")")
		foldedArgs = append(foldedArgs, fa...)
		c, a = match("emails_fts", w, prefix)
		either = append(either, "("+strings.Join(append(fc, c), " OR ")+")")
		eitherArgs = append(append(eitherArgs, fa...), a)
	}
	var cond string
	var args []any
	if len(ws) == 1 {
		cond, args = folded[0], foldedArgs
	} else {
		cond = "(" + strings.Join(either, " AND ") + " AND (" + strings.Join(folded, " OR ") + "))"
		args = append(eitherArgs, foldedArgs...)
	}
	m.cond = "(" + m.cond + " OR " + cond + ")"
	m.args = append(m.args, args...)
	return m
}

// fileFoldMatch is a condition on the messages that have an attachment or
// zip entry whose folded name is LIKE the first argument of each pair, or,
// while name_fold is still NULL, whose name is LIKE the second.
const fileFoldMatch = `id IN (SELECT email_id FROM attachments
					WHERE IFNULL(name_fold LIKE ? ESCAPE '\', filename LIKE ? ESCAPE '\'))
				OR id IN (SELECT email_id FROM zip_entries
					WHERE IFNULL(name_fold LIKE ? ESCAPE '\', name LIKE ? ESCAPE '\'))`

// BackfillFileFolds writes name_fold for every attachment and zip entry
// stored before the column existed, and returns how many rows it wrote. The
// names are in the tables already, so no message is re-read.
func (s *Store) BackfillFileFolds(ctx context.Context) (int, error) {
	done := 0
	for t := range fileTables {
		for {
			n, _, err := s.eachFileBatch(ctx, t, "name_fold", []string{"name_fold"},
				func(name string) ([]any, bool) { return []any{fold(name)}, true })
			done += n
			if err != nil {
				return done, err
			}
			if n < fileBatch {
				break
			}
		}
	}
	return done, nil
}
