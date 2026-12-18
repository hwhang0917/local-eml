package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type IMAPProfile struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     *int   `json:"port,omitempty"`
	Username string `json:"username"`
	// Auth is how the profile signs in: AuthPassword, or AuthMicrosoft or
	// AuthGoogle (OAuth, with the refresh token stored where a password
	// would be).
	Auth string `json:"auth"`
	// Folders are the mailboxes imported, in the order picked. Empty means
	// INBOX only, which is what every profile saved before folder picking
	// meant.
	Folders     []string `json:"folders"`
	SyncEnabled bool     `json:"sync_enabled"`
	// Cursors is where each folder's last sync stopped. Internal: the
	// incremental fetch reads it, the UI doesn't need it.
	Cursors      map[string]FolderCursor `json:"-"`
	LastSyncedAt *int64                  `json:"last_synced_at,omitempty"`
	// KnownFolders is the server's folder list as of FoldersScannedAt, so the
	// form can show checkboxes without logging in again.
	KnownFolders     []IMAPFolder `json:"known_folders,omitempty"`
	FoldersScannedAt *int64       `json:"folders_scanned_at,omitempty"`
	HasPassword      bool         `json:"has_password"`
	CreatedAt        int64        `json:"created_at"`
	UpdatedAt        int64        `json:"updated_at"`
}

// IMAPFolder is one selectable mailbox on the server.
type IMAPFolder struct {
	Name string `json:"name"`
	// Delim is the server's hierarchy separator ("/" or "."), empty for a
	// flat namespace.
	Delim string `json:"delim,omitempty"`
	// Special is the folder's RFC 6154 role when the server marks one:
	// sent, drafts, trash, junk, archive, all or flagged.
	Special string `json:"special,omitempty"`
}

// FolderCursor is a folder's incremental-sync position: its UIDVALIDITY and
// the highest UID already fetched.
type FolderCursor struct {
	UIDValidity uint32 `json:"uid_validity"`
	LastUID     uint32 `json:"last_uid"`
	// HistoryID is a Gmail API profile's position instead: the mailbox's
	// history ID when the folder was last read (see importer/source_gmail.go).
	HistoryID uint64 `json:"history_id,omitempty"`
}

// Sign-in methods of an IMAP profile.
const (
	AuthPassword  = "password"
	AuthMicrosoft = "microsoft"
	AuthGoogle    = "google"
)

var ErrIMAPProfileNotFound = errors.New("imap profile not found")

// imapProfileCols is the projection scanIMAPProfile expects, in order.
const imapProfileCols = `id, name, host, port, username, auth, folder, folders,
	sync_enabled, folder_cursors, last_synced_at, known_folders, folders_scanned_at,
	encrypted_password IS NOT NULL AND length(encrypted_password) > 0,
	created_at, updated_at`

// revokeIMAPSyncSet is the SET clause that takes a profile out of background
// sync: no stored password and no cursor. Disabling sync, wiping the library
// and exporting a snapshot all apply the same reset.
const revokeIMAPSyncSet = `sync_enabled = 0, encrypted_password = NULL,
	uid_validity = NULL, last_uid = NULL, folder_cursors = NULL, last_synced_at = NULL`

// revokeIMAPSyncKeepSignInSet turns sync off for a signed-in account but
// keeps its refresh token.
const revokeIMAPSyncKeepSignInSet = `sync_enabled = 0,
	uid_validity = NULL, last_uid = NULL, folder_cursors = NULL, last_synced_at = NULL`

// IsOAuthAuth reports whether auth names a provider sign-in rather than a
// password.
func IsOAuthAuth(auth string) bool { return auth == AuthMicrosoft || auth == AuthGoogle }

func (s *Store) ListIMAPProfiles(ctx context.Context) ([]IMAPProfile, error) {
	return s.queryIMAPProfiles(ctx, ``)
}

// ListIMAPProfilesForSync returns every profile flagged sync_enabled=1 that
// also has a stored encrypted password — the precondition for unattended sync.
func (s *Store) ListIMAPProfilesForSync(ctx context.Context) ([]IMAPProfile, error) {
	return s.queryIMAPProfiles(ctx, `
		WHERE sync_enabled = 1
		  AND encrypted_password IS NOT NULL
		  AND length(encrypted_password) > 0`)
}

func (s *Store) queryIMAPProfiles(ctx context.Context, where string) ([]IMAPProfile, error) {
	return queryAll(ctx, s.DB, scanIMAPProfile,
		`SELECT `+imapProfileCols+` FROM imap_profiles `+where+` ORDER BY name COLLATE NOCASE`)
}

func (s *Store) GetIMAPProfile(ctx context.Context, id int64) (*IMAPProfile, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT `+imapProfileCols+` FROM imap_profiles WHERE id = ?`, id)
	p, err := scanIMAPProfile(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIMAPProfileNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) GetIMAPProfilePassword(ctx context.Context, id int64) ([]byte, error) {
	var blob []byte
	err := s.DB.QueryRowContext(ctx,
		`SELECT encrypted_password FROM imap_profiles WHERE id = ?`, id).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIMAPProfileNotFound
	}
	return blob, err
}

// ClearIMAPProfilePassword drops the stored secret, for a refresh token
// Microsoft no longer accepts: the card then asks for a new sign-in.
func (s *Store) ClearIMAPProfilePassword(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx,
		`UPDATE imap_profiles SET encrypted_password = NULL, updated_at = ? WHERE id = ?`,
		time.Now().Unix(), id)
	return err
}

func (s *Store) SetIMAPProfilePassword(ctx context.Context, id int64, blob []byte) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE imap_profiles SET encrypted_password = ?, updated_at = ? WHERE id = ?`,
		blob, time.Now().Unix(), id)
	if err != nil {
		return err
	}
	return requireRow(res, ErrIMAPProfileNotFound)
}

// UpdateIMAPProfileSyncState records where a sync stopped. cursors holds the
// folders that run read; other folders keep theirs, so unticking a folder and
// ticking it again later still resumes instead of starting over.
func (s *Store) UpdateIMAPProfileSyncState(ctx context.Context, id int64,
	cursors map[string]FolderCursor, syncedAt int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var raw sql.Null[string]
	err = tx.QueryRowContext(ctx,
		`SELECT folder_cursors FROM imap_profiles WHERE id = ?`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrIMAPProfileNotFound
	}
	if err != nil {
		return err
	}
	merged := decodeCursors(raw)
	if merged == nil {
		merged = map[string]FolderCursor{}
	}
	for name, c := range cursors {
		merged[name] = c
	}
	blob, err := json.Marshal(merged)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE imap_profiles
		SET folder_cursors = ?, last_synced_at = ?, updated_at = ?
		WHERE id = ?`,
		string(blob), syncedAt, time.Now().Unix(), id); err != nil {
		return err
	}
	return tx.Commit()
}

// SetIMAPKnownFolders stores the folder list a scan of the profile's server
// returned.
func (s *Store) SetIMAPKnownFolders(ctx context.Context, id int64, folders []IMAPFolder, scannedAt int64) error {
	if folders == nil {
		folders = []IMAPFolder{}
	}
	blob, err := json.Marshal(folders)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx,
		`UPDATE imap_profiles SET known_folders = ?, folders_scanned_at = ? WHERE id = ?`,
		string(blob), scannedAt, id)
	if err != nil {
		return err
	}
	return requireRow(res, ErrIMAPProfileNotFound)
}

// UpsertIMAPProfile saves a profile by name. An empty Auth keeps the saved
// profile's sign-in method (older clients don't send one), and means
// password for a new profile.
func (s *Store) UpsertIMAPProfile(ctx context.Context, p IMAPProfile) (IMAPProfile, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return IMAPProfile{}, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().Unix()
	portVal := nullable(p.Port)
	// folder keeps the first pick so an older build reading this database
	// still imports something sensible.
	var folderVal, foldersVal any
	if len(p.Folders) > 0 {
		folderVal = p.Folders[0]
		blob, err := json.Marshal(p.Folders)
		if err != nil {
			return IMAPProfile{}, err
		}
		foldersVal = string(blob)
	}

	var existingID, existingCreated int64
	err = tx.QueryRowContext(ctx,
		`SELECT id, created_at FROM imap_profiles WHERE name = ?`, p.Name,
	).Scan(&existingID, &existingCreated)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if p.Auth == "" {
			p.Auth = AuthPassword
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO imap_profiles
			  (name, host, port, username, auth, folder, folders, sync_enabled, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			p.Name, p.Host, portVal, p.Username, p.Auth, folderVal, foldersVal, p.SyncEnabled, now, now)
		if err != nil {
			return IMAPProfile{}, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return IMAPProfile{}, err
		}
		p.ID = id
		p.CreatedAt = now
		p.UpdatedAt = now
	case err == nil:
		// A stored secret belongs to one way of signing in: a refresh token
		// is no password, and the reverse. Switching drops it.
		var oldAuth string
		if err := tx.QueryRowContext(ctx,
			`SELECT auth FROM imap_profiles WHERE id = ?`, existingID).Scan(&oldAuth); err != nil {
			return IMAPProfile{}, err
		}
		if p.Auth == "" {
			p.Auth = oldAuth
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE imap_profiles
			SET host = ?, port = ?, username = ?, auth = ?, folder = ?, folders = ?,
			    sync_enabled = ?, updated_at = ?
			WHERE id = ?`,
			p.Host, portVal, p.Username, p.Auth, folderVal, foldersVal, p.SyncEnabled, now, existingID); err != nil {
			return IMAPProfile{}, err
		}
		if oldAuth != p.Auth {
			if _, err := tx.ExecContext(ctx,
				`UPDATE imap_profiles SET encrypted_password = NULL WHERE id = ?`, existingID); err != nil {
				return IMAPProfile{}, err
			}
		}
		// Disabling sync revokes the stored password + sync cursor. The README
		// promises this behavior; failing to drop the secret here would leave
		// an unused but still-decryptable blob in the database. A sign-in
		// (Microsoft, Google) stays: it is a read-only key the user can revoke
		// at the provider, and keeping it is what lets a saved account import
		// again without signing in each time.
		if !p.SyncEnabled {
			set := revokeIMAPSyncSet
			if IsOAuthAuth(p.Auth) {
				set = revokeIMAPSyncKeepSignInSet
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE imap_profiles SET `+set+` WHERE id = ?`, existingID); err != nil {
				return IMAPProfile{}, err
			}
		}
		p.ID = existingID
		p.CreatedAt = existingCreated
		p.UpdatedAt = now
	default:
		return IMAPProfile{}, err
	}

	if err := tx.Commit(); err != nil {
		return IMAPProfile{}, err
	}
	return p, nil
}

func (s *Store) DeleteIMAPProfile(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM imap_profiles WHERE id = ?`, id)
	if err != nil {
		return err
	}
	return requireRow(res, ErrIMAPProfileNotFound)
}

func scanIMAPProfile(rs rowScanner) (IMAPProfile, error) {
	var p IMAPProfile
	var port sql.Null[int]
	var folder, folders, cursors, known sql.Null[string]
	var lastSyncedAt, scannedAt sql.Null[int64]
	if err := rs.Scan(&p.ID, &p.Name, &p.Host, &port, &p.Username, &p.Auth, &folder, &folders,
		&p.SyncEnabled, &cursors, &lastSyncedAt, &known, &scannedAt, &p.HasPassword,
		&p.CreatedAt, &p.UpdatedAt); err != nil {
		return IMAPProfile{}, err
	}
	p.Port = nullPtr(port)
	p.Folders = []string{}
	switch {
	case folders.Valid:
		if err := json.Unmarshal([]byte(folders.V), &p.Folders); err != nil {
			return IMAPProfile{}, fmt.Errorf("profile %d folders: %w", p.ID, err)
		}
	case folder.Valid && folder.V != "":
		p.Folders = []string{folder.V}
	}
	p.Cursors = decodeCursors(cursors)
	if known.Valid {
		_ = json.Unmarshal([]byte(known.V), &p.KnownFolders)
	}
	p.LastSyncedAt = nullPtr(lastSyncedAt)
	p.FoldersScannedAt = nullPtr(scannedAt)
	return p, nil
}

func decodeCursors(raw sql.Null[string]) map[string]FolderCursor {
	if !raw.Valid {
		return nil
	}
	var m map[string]FolderCursor
	if json.Unmarshal([]byte(raw.V), &m) != nil {
		return nil // a damaged cursor only costs one full re-scan
	}
	return m
}

// migrateIMAPFolders adds the folder-picking columns and moves the single
// per-profile cursor of older builds onto the folder it belonged to, so the
// first sync after upgrading stays incremental.
func (s *Store) migrateIMAPFolders(ctx context.Context) error {
	for _, col := range []struct{ name, ddl string }{
		{"folders", "TEXT"},
		{"folder_cursors", "TEXT"},
		{"known_folders", "TEXT"},
		{"folders_scanned_at", "INTEGER"},
		// auth: how the profile signs in (password, microsoft or google).
		{"auth", "TEXT NOT NULL DEFAULT 'password'"},
	} {
		if err := s.ensureColumn(ctx, "imap_profiles", col.name, col.ddl); err != nil {
			return err
		}
	}
	_, err := s.DB.ExecContext(ctx, `
		UPDATE imap_profiles
		SET folder_cursors = json_object(
		      COALESCE(NULLIF(folder, ''), 'INBOX'),
		      json_object('uid_validity', uid_validity, 'last_uid', last_uid)),
		    uid_validity = NULL, last_uid = NULL
		WHERE folder_cursors IS NULL AND uid_validity IS NOT NULL AND last_uid IS NOT NULL`)
	return err
}
