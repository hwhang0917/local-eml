package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// The folder view (Settings → General → Mail layout) groups the library by
// where each message came from: an account or an imported file, and the
// folder inside it. See the mail_sources, folders and email_folders tables in
// sqlite.go. Everything here is bookkeeping in the database; the .eml files
// stay a flat list named by hash.

// Source kinds. An account is something you keep syncing (IMAP, S3); the
// others are one-off imports of a file or a picked folder.
const (
	SourceIMAP   = "imap"
	SourceS3     = "s3"
	SourcePST    = "pst"
	SourceMbox   = "mbox"
	SourceZip    = "zip"
	SourceFolder = "folder"
	SourceUpload = "upload"
)

// Folder roles let "All inboxes" and "All sent" span every account.
const (
	RoleInbox = "inbox"
	RoleSent  = "sent"
)

// MailSource is one account or imported file in the folder tree.
type MailSource struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Label is the name the person gave it in the folder view ("" for none).
	Label   string        `json:"label,omitempty"`
	Folders []FolderCount `json:"folders"`
}

// FolderCount is one folder with the messages filed directly in it (not in
// its subfolders). Path "" is the source itself.
type FolderCount struct {
	ID   int64  `json:"id"`
	Path string `json:"path"`
	Role string `json:"role,omitempty"`
	// Label replaces the last part of Path in the folder view ("" for none).
	Label  string `json:"label,omitempty"`
	Total  int    `json:"total"`
	Unread int    `json:"unread"`
}

// FolderTree is everything the folder sidebar shows.
type FolderTree struct {
	Sources []MailSource `json:"sources"`
	// Unsorted counts messages that are in no folder: everything imported
	// before folders existed, and anything restored from a lost blob.
	Unsorted       int `json:"unsorted"`
	UnsortedUnread int `json:"unsorted_unread"`
}

// CleanFolderPath turns a source's folder name into the stored form:
// "/"-separated, no empty or dot segments, no surrounding slashes.
func CleanFolderPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	var parts []string
	for _, seg := range strings.Split(p, "/") {
		seg = strings.TrimSpace(seg)
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		parts = append(parts, seg)
	}
	return strings.Join(parts, "/")
}

// folderRoles maps a folder's own name, lower-cased, to its role. Mail
// programs name these folders in the user's language, so the common
// spellings of the app's languages and of the issue that asked for this
// (Chinese) are listed.
var folderRoles = map[string]string{
	"inbox": RoleInbox, "받은편지함": RoleInbox, "받은 편지함": RoleInbox,
	"受信トレイ": RoleInbox, "收件箱": RoleInbox, "收件匣": RoleInbox,
	"sent": RoleSent, "sent items": RoleSent, "sent mail": RoleSent,
	"sent messages": RoleSent, "보낸편지함": RoleSent, "보낸 편지함": RoleSent,
	"送信済みアイテム": RoleSent, "送信済み": RoleSent, "已发送": RoleSent,
	"已发送邮件": RoleSent, "寄件備份": RoleSent,
}

// FolderRole guesses a folder's role from the last part of its path.
func FolderRole(path string) string {
	last := path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		last = path[i+1:]
	}
	return folderRoles[strings.ToLower(strings.TrimSpace(last))]
}

// EnsureMailSource returns the id of the source kind/key, creating it (and
// its root folder) on first use. A non-empty name replaces the stored one,
// so a display name can follow a renamed file or login.
func (s *Store) EnsureMailSource(ctx context.Context, kind, key, name string) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `
		INSERT INTO mail_sources (kind, key, name, created_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (kind, key) DO UPDATE SET name = excluded.name
		  WHERE excluded.name <> '' AND excluded.name <> mail_sources.name
		RETURNING id`, kind, key, name, time.Now().Unix()).Scan(&id)
	if err == sql.ErrNoRows {
		// The upsert changed nothing, so RETURNING had no row.
		err = s.DB.QueryRowContext(ctx,
			`SELECT id FROM mail_sources WHERE kind = ? AND key = ?`, kind, key).Scan(&id)
	}
	if err != nil {
		return 0, err
	}
	if _, err := s.EnsureFolder(ctx, id, ""); err != nil {
		return 0, err
	}
	return id, nil
}

// EnsureFolder returns the id of path inside source, creating it and every
// folder above it, so the tree never has a gap.
func (s *Store) EnsureFolder(ctx context.Context, sourceID int64, path string) (int64, error) {
	path = CleanFolderPath(path)
	prefixes := []string{""}
	if path != "" {
		segs := strings.Split(path, "/")
		for i := range segs {
			prefixes = append(prefixes, strings.Join(segs[:i+1], "/"))
		}
	}
	var id int64
	for _, p := range prefixes {
		if _, err := s.DB.ExecContext(ctx,
			`INSERT OR IGNORE INTO folders (source_id, path, role) VALUES (?, ?, ?)`,
			sourceID, p, FolderRole(p)); err != nil {
			return 0, err
		}
	}
	err := s.DB.QueryRowContext(ctx,
		`SELECT id FROM folders WHERE source_id = ? AND path = ?`, sourceID, path).Scan(&id)
	return id, err
}

// LinkEmailFolder files the message with this hash in a folder. Linking
// twice is a no-op, and an unknown hash links nothing.
func (s *Store) LinkEmailFolder(ctx context.Context, sha string, folderID int64) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT OR IGNORE INTO email_folders (email_id, folder_id)
		SELECT id, ? FROM emails WHERE sha256 = ?`, folderID, sha)
	return err
}

// EmailFolders lists where one message is filed, as "source name / path"
// pieces, for the reading pane.
type EmailFolder struct {
	FolderID   int64  `json:"folder_id"`
	SourceID   int64  `json:"source_id"`
	SourceKind string `json:"source_kind"`
	SourceName string `json:"source_name"`
	Path       string `json:"path"`
}

// EmailFolders returns every folder the message is in, with the names the
// person gave them in the folder view.
func (s *Store) EmailFolders(ctx context.Context, sha string) ([]EmailFolder, error) {
	out, err := queryAll(ctx, s.DB, func(rs rowScanner) (EmailFolder, error) {
		var f EmailFolder
		err := rs.Scan(&f.FolderID, &f.SourceID, &f.SourceKind, &f.SourceName, &f.Path)
		return f, err
	}, `
		SELECT f.id, m.id, m.kind, CASE WHEN m.label <> '' THEN m.label ELSE m.name END, f.path
		FROM emails e
		JOIN email_folders ef ON ef.email_id = e.id
		JOIN folders f ON f.id = ef.folder_id
		JOIN mail_sources m ON m.id = f.source_id
		WHERE e.sha256 = ?
		ORDER BY m.id, f.path`, sha)
	if err != nil || len(out) == 0 {
		return out, err
	}
	ids := make([]int64, 0, len(out))
	for _, f := range out {
		ids = append(ids, f.SourceID)
	}
	labels, err := s.folderLabels(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Path = labelPath(out[i].Path, labels[out[i].SourceID])
	}
	return out, nil
}

// FolderTree lists every source with its folders and their direct counts.
// Quarantined mail is left out, as it is from the library.
func (s *Store) FolderTree(ctx context.Context) (FolderTree, error) {
	var tree FolderTree
	srcs, err := queryAll(ctx, s.DB, func(rs rowScanner) (MailSource, error) {
		var m MailSource
		err := rs.Scan(&m.ID, &m.Kind, &m.Name, &m.Label)
		return m, err
	}, `SELECT id, kind, name, label FROM mail_sources ORDER BY id`)
	if err != nil {
		return tree, err
	}
	byID := map[int64]*MailSource{}
	for i := range srcs {
		srcs[i].Folders = []FolderCount{}
		byID[srcs[i].ID] = &srcs[i]
	}
	type row struct {
		src int64
		f   FolderCount
	}
	rows, err := queryAll(ctx, s.DB, func(rs rowScanner) (row, error) {
		var r row
		err := rs.Scan(&r.src, &r.f.ID, &r.f.Path, &r.f.Role, &r.f.Label, &r.f.Total, &r.f.Unread)
		return r, err
	}, `
		SELECT f.source_id, f.id, f.path, f.role, f.label,
		       COUNT(e.id), COALESCE(SUM(e.read = 0), 0)
		FROM folders f
		LEFT JOIN email_folders ef ON ef.folder_id = f.id
		LEFT JOIN emails e ON e.id = ef.email_id AND e.`+notQuarantined+`
		GROUP BY f.id
		ORDER BY f.source_id, f.path`)
	if err != nil {
		return tree, err
	}
	for _, r := range rows {
		if m := byID[r.src]; m != nil {
			m.Folders = append(m.Folders, r.f)
		}
	}
	tree.Sources = srcs
	err = s.DB.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(read = 0), 0) FROM emails
		WHERE `+notQuarantined+` AND id NOT IN (SELECT email_id FROM email_folders)`).
		Scan(&tree.Unsorted, &tree.UnsortedUnread)
	return tree, err
}

// EmailCopy is another stored copy of the same email (same Message-ID and
// Date, different bytes): a@'s Sent copy of a message b@ received.
type EmailCopy struct {
	SHA256  string        `json:"sha256"`
	Folders []EmailFolder `json:"folders"`
}

// OtherCopies lists the other copies of the message with this hash, with the
// folders each is in, so the reading pane can point from one to the other.
func (s *Store) OtherCopies(ctx context.Context, sha string) ([]EmailCopy, error) {
	shas, err := queryAll(ctx, s.DB, func(rs rowScanner) (string, error) {
		var v string
		err := rs.Scan(&v)
		return v, err
	}, `
		SELECT o.sha256 FROM emails e
		JOIN emails o ON `+strings.ReplaceAll(dupKey, "message_id", "o.message_id")+` = `+
		strings.ReplaceAll(dupKey, "message_id", "e.message_id")+`
		  AND o.sent_at = e.sent_at AND o.id <> e.id AND o.`+notQuarantined+`
		WHERE e.sha256 = ? AND e.message_id IS NOT NULL
		  AND trim(e.message_id, ' <>') <> '' AND e.sent_at > 0
		ORDER BY o.id`, sha)
	if err != nil {
		return nil, err
	}
	out := make([]EmailCopy, 0, len(shas))
	for _, o := range shas {
		fs, err := s.EmailFolders(ctx, o)
		if err != nil {
			return nil, err
		}
		out = append(out, EmailCopy{SHA256: o, Folders: fs})
	}
	return out, nil
}
