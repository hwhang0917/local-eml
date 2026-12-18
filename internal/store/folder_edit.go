package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// The folder view's per-folder menu: rename, delete and "every message in
// this folder" for the bulk actions. Folders still mirror their source (see
// folders.go); a rename only sets a display label next to the mirrored name,
// so the next import or sync, which rewrites name and path, leaves it alone.

// ErrFolderNotFound is returned for an unknown folder id.
var ErrFolderNotFound = errors.New("folder not found")

// ErrFolderIsAccount is returned when deleting a folder of a mail account
// that a saved account still syncs in the background: the next sync would
// bring the mail straight back. Turning sync off, or deleting the saved
// account, lifts it.
var ErrFolderIsAccount = errors.New("folders of a synced account can't be deleted")

// MaxFolderLabel bounds a display name, in characters.
const MaxFolderLabel = 200

type folderRef struct {
	id       int64
	sourceID int64
	kind     string
	path     string
}

func (s *Store) folderRef(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (folderRef, error) {
	f := folderRef{id: id}
	err := q.QueryRowContext(ctx, `
		SELECT f.source_id, m.kind, f.path FROM folders f
		JOIN mail_sources m ON m.id = f.source_id WHERE f.id = ?`, id).
		Scan(&f.sourceID, &f.kind, &f.path)
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrFolderNotFound
	}
	return f, err
}

// RenameFolder sets the name the folder view shows for a folder. On a
// source's own folder (path "") it names the whole account or file. An empty
// label goes back to the name the source gave it. Nothing on disk or on the
// mail server changes.
func (s *Store) RenameFolder(ctx context.Context, id int64, label string) error {
	label = strings.TrimSpace(label)
	if n := []rune(label); len(n) > MaxFolderLabel {
		label = string(n[:MaxFolderLabel])
	}
	f, err := s.folderRef(ctx, s.DB, id)
	if err != nil {
		return err
	}
	if f.path == "" {
		_, err = s.DB.ExecContext(ctx, `UPDATE mail_sources SET label = ? WHERE id = ?`, label, f.sourceID)
	} else {
		_, err = s.DB.ExecContext(ctx, `UPDATE folders SET label = ? WHERE id = ?`, label, id)
	}
	return err
}

// FolderSHAs lists the messages the list shows for this folder: its own
// mail, or the whole account or file for a source's own folder. Quarantined
// mail is left out, as it is from the list.
func (s *Store) FolderSHAs(ctx context.Context, id int64) ([]string, error) {
	if _, err := s.folderRef(ctx, s.DB, id); err != nil {
		return nil, err
	}
	return queryAll(ctx, s.DB, func(rs rowScanner) (string, error) {
		var v string
		err := rs.Scan(&v)
		return v, err
	}, `
		SELECT e.sha256 FROM emails e
		WHERE e.`+notQuarantined+` AND e.id IN (
		  SELECT ef.email_id FROM email_folders ef
		  JOIN folders f ON f.id = ef.folder_id
		  JOIN folders p ON p.source_id = f.source_id
		  WHERE p.id = ? AND (p.path = '' OR f.id = p.id))
		ORDER BY e.id`, id)
}

// FolderDeleteResult says what DeleteFolder did.
type FolderDeleteResult struct {
	// Deleted are the messages that were only in the removed folders; their
	// rows are gone and the caller removes their .eml files.
	Deleted []string `json:"-"`
	// Kept counts messages that were also filed somewhere else: they only
	// leave the removed folders.
	Kept int64 `json:"kept"`
	// Folders counts the folder rows removed (the folder and its subfolders).
	Folders int64 `json:"folders"`
}

// DeleteFolder removes a folder and every folder under it from the library,
// with the mail filed there. A message also filed in a folder that stays is
// only unfiled from the removed ones, so deleting a PST never takes away the
// IMAP copy of the same bytes. On a source's own folder the whole imported
// file goes, source row included. An account that background sync still
// fetches is refused (ErrFolderIsAccount).
//
// The original file and any mail server are never touched; importing the
// file again brings everything back.
func (s *Store) DeleteFolder(ctx context.Context, id int64) (FolderDeleteResult, error) {
	var res FolderDeleteResult
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		f, err := s.folderRef(ctx, tx, id)
		if err != nil {
			return err
		}
		if f.kind == SourceIMAP {
			// The source key is lower(username@host), as the importer names
			// an IMAP login (Gmail and Outlook included).
			var synced bool
			if err := tx.QueryRowContext(ctx, `
				SELECT EXISTS (SELECT 1 FROM imap_profiles p JOIN mail_sources m ON m.id = ?
				  WHERE p.sync_enabled = 1 AND lower(p.username || '@' || p.host) = m.key)`,
				f.sourceID).Scan(&synced); err != nil {
				return err
			}
			if synced {
				return ErrFolderIsAccount
			}
		}
		// The doomed folders go into a temp table so the queries below can
		// say "inside" and "outside" without repeating the path match.
		if _, err := tx.ExecContext(ctx, `CREATE TEMP TABLE IF NOT EXISTS doomed_folders (id INTEGER PRIMARY KEY)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM temp.doomed_folders`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO temp.doomed_folders (id)
			SELECT id FROM folders WHERE source_id = ?
			  AND (? = '' OR path = ? OR substr(path, 1, length(?) + 1) = ? || '/')`,
			f.sourceID, f.path, f.path, f.path, f.path); err != nil {
			return err
		}
		inside := `SELECT DISTINCT ef.email_id FROM email_folders ef WHERE ef.folder_id IN (SELECT id FROM temp.doomed_folders)`
		elsewhere := `EXISTS (SELECT 1 FROM email_folders o WHERE o.email_id = e.id
			AND o.folder_id NOT IN (SELECT id FROM temp.doomed_folders))`
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM emails e WHERE e.id IN (`+inside+`) AND `+elsewhere).Scan(&res.Kept); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx,
			`SELECT e.sha256 FROM emails e WHERE e.id IN (`+inside+`) AND NOT `+elsewhere)
		if err != nil {
			return err
		}
		for rows.Next() {
			var sha string
			if err := rows.Scan(&sha); err != nil {
				rows.Close()
				return err
			}
			res.Deleted = append(res.Deleted, sha)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		del, err := tx.PrepareContext(ctx, `DELETE FROM emails WHERE sha256 = ?`)
		if err != nil {
			return err
		}
		defer del.Close()
		for _, sha := range res.Deleted {
			if _, err := del.ExecContext(ctx, sha); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM email_folders WHERE folder_id IN (SELECT id FROM temp.doomed_folders)`); err != nil {
			return err
		}
		r, err := tx.ExecContext(ctx, `DELETE FROM folders WHERE id IN (SELECT id FROM temp.doomed_folders)`)
		if err != nil {
			return err
		}
		res.Folders, _ = r.RowsAffected()
		if f.path == "" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM mail_sources WHERE id = ?`, f.sourceID); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM temp.doomed_folders`)
		return err
	})
	if err != nil {
		return FolderDeleteResult{}, err
	}
	return res, nil
}

// folderLabels maps (source, path) to the display label of every renamed
// folder of the given sources, for EmailFolders.
func (s *Store) folderLabels(ctx context.Context, sourceIDs []int64) (map[int64]map[string]string, error) {
	out := map[int64]map[string]string{}
	if len(sourceIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(sourceIDs))
	marks := make([]string, len(sourceIDs))
	for i, id := range sourceIDs {
		args[i] = id
		marks[i] = "?"
	}
	type row struct {
		src         int64
		path, label string
	}
	rows, err := queryAll(ctx, s.DB, func(rs rowScanner) (row, error) {
		var r row
		err := rs.Scan(&r.src, &r.path, &r.label)
		return r, err
	}, `SELECT source_id, path, label FROM folders WHERE label <> '' AND path <> ''
		AND source_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if out[r.src] == nil {
			out[r.src] = map[string]string{}
		}
		out[r.src][r.path] = r.label
	}
	return out, nil
}

// labelPath swaps each segment of path for its folder's label, if renamed.
func labelPath(path string, labels map[string]string) string {
	if path == "" || len(labels) == 0 {
		return path
	}
	segs := strings.Split(path, "/")
	out := make([]string, len(segs))
	for i := range segs {
		full := strings.Join(segs[:i+1], "/")
		if l := labels[full]; l != "" {
			out[i] = strings.ReplaceAll(l, "/", "∕")
		} else {
			out[i] = segs[i]
		}
	}
	return strings.Join(out, "/")
}
