package store

import (
	"context"
	"database/sql"
	"strings"

	"github.com/hwhang0917/local-eml/internal/japanese"
	"github.com/hwhang0917/local-eml/internal/pinyin"
)

// Attachment and zip entry names are searched by sound too: ㄱㅈㅅ finds
// 견적서.pdf, bj finds 北京会议日程.txt and, with the Japanese pack, tokyo
// finds 東京出張_日程表.txt. Each row of attachments and zip_entries keeps
// its own readings, the way emails keeps them for subject and sender:
//
//   - chosung: the 초성 form of the name, '' when it has no Hangul
//   - reading: its pinyin (pinyin.Fold), '' when it has no Chinese characters
//   - reading_ja: its Japanese reading, written only while the Japanese pack
//     is installed (BackfillJapanese)
//
// NULL means not written yet. The first two are written with the row; rows
// from before they existed get them from BackfillFileReadings.

// fileReadings returns the 초성 and pinyin columns for a file name.
func fileReadings(name string) (chosung, reading string) {
	if hasHangul(name) {
		chosung = toChosung(name)
	}
	return chosung, pinyin.Fold(name)
}

// filesHaveHan reports whether any attachment or zip entry name has Chinese
// characters, i.e. pinyin to match.
func filesHaveHan(atts []AttachmentMeta) bool {
	for _, a := range atts {
		if pinyin.HasHan(a.Filename) {
			return true
		}
		if a.Zip != nil {
			for _, e := range a.Zip.Entries {
				if pinyin.HasHan(e.Name) {
					return true
				}
			}
		}
	}
	return false
}

func hasHangul(s string) bool {
	for _, r := range s {
		if r >= hangulSyllableFirst && r <= hangulSyllableLast {
			return true
		}
	}
	return false
}

// fileTables are the tables whose rows are file names: the column with the
// name, and the columns that identify a row (zip_entries has no rowid).
var fileTables = []struct {
	table, name string
	key         []string
}{
	{"attachments", "filename", []string{"id"}},
	{"zip_entries", "name", []string{"email_id", "att_idx", "pos"}},
}

// fileBatch is how many names a backfill writes per transaction.
const fileBatch = 1000

// eachFileBatch reads up to fileBatch names whose column col is NULL from
// table and sets the given columns to what fill returns for each, in one
// transaction. It reports how many rows it wrote and whether fill said any
// had something to read.
func (s *Store) eachFileBatch(ctx context.Context, t int, col string, set []string,
	fill func(name string) ([]any, bool)) (int, bool, error) {
	ft := fileTables[t]
	keys := strings.Join(ft.key, ", ")
	rows, err := s.DB.QueryContext(ctx,
		`SELECT `+keys+`, `+ft.name+` FROM `+ft.table+` WHERE `+col+` IS NULL LIMIT ?`, fileBatch)
	if err != nil {
		return 0, false, err
	}
	type row struct {
		key  []any
		name string
	}
	var batch []row
	for rows.Next() {
		key := make([]any, len(ft.key))
		ptrs := make([]any, len(ft.key)+1)
		for i := range key {
			key[i] = new(int64)
			ptrs[i] = key[i]
		}
		var name string
		ptrs[len(key)] = &name
		if err := rows.Scan(ptrs...); err != nil {
			rows.Close()
			return 0, false, err
		}
		for i := range key {
			key[i] = *key[i].(*int64)
		}
		batch = append(batch, row{key, name})
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(batch) == 0 {
		return 0, false, err
	}
	update := `UPDATE ` + ft.table + ` SET ` + strings.Join(set, " = ?, ") + ` = ? WHERE ` +
		strings.Join(ft.key, " = ? AND ") + ` = ?`
	some := false
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		for _, r := range batch {
			vals, ok := fill(r.name)
			some = some || ok
			if _, err := tx.ExecContext(ctx, update, append(vals, r.key...)...); err != nil {
				return err
			}
		}
		return nil
	})
	return len(batch), some, err
}

// BackfillFileReadings writes the 초성 and pinyin of every attachment and zip
// entry name stored before those columns existed, and returns how many rows
// it wrote. The names are in the tables already, so no message is re-read.
func (s *Store) BackfillFileReadings(ctx context.Context) (int, error) {
	done := 0
	for t := range fileTables {
		for {
			n, some, err := s.eachFileBatch(ctx, t, "chosung", []string{"chosung", "reading"},
				func(name string) ([]any, bool) {
					ch, rd := fileReadings(name)
					return []any{ch, rd}, rd != ""
				})
			done += n
			if err != nil {
				return done, err
			}
			if some {
				s.readings.mark()
			}
			if n < fileBatch {
				break
			}
		}
	}
	return done, nil
}

// backfillJapaneseFiles writes reading_ja for one batch of file names without
// one, and reports how many rows it wrote and whether any had Japanese.
func (s *Store) backfillJapaneseFiles(ctx context.Context, rd *japanese.Reader, t int) (int, bool, error) {
	return s.eachFileBatch(ctx, t, "reading_ja", []string{"reading_ja"},
		func(name string) ([]any, bool) {
			text := ""
			if japanese.HasJapanese(name) {
				text = rd.Fold(name)
			}
			return []any{text}, text != ""
		})
}

// fileSoundMatch is a condition on the messages that have an attachment or
// zip entry whose column col is LIKE the next two arguments.
func fileSoundMatch(col string) string {
	return `id IN (SELECT email_id FROM attachments WHERE ` + col + ` LIKE ?)
				OR id IN (SELECT email_id FROM zip_entries WHERE ` + col + ` LIKE ?)`
}
