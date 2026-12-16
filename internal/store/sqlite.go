package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

type Store struct {
	DB *sql.DB

	// contacts caches whole-archive contact figures; see contacts_cache.go.
	contacts contactsCache
	searches searchCache
	readings readingsState
}

// connParams are applied by the driver to every connection it opens. They
// cannot go through db.ExecContext like the pragmas in Open: database/sql
// keeps a pool, and an Exec reaches only whichever connection served it. The
// rest would run with busy_timeout 0 and fail with "database is locked" the
// moment another connection (an import, IMAP sync, a backfill) is writing.
//
// _txlock=immediate makes BeginTx take the write lock up front. Our
// transactions read before they write (Upsert checks for an existing row
// first), and a deferred one that has to upgrade its lock after another
// writer committed gets SQLITE_BUSY straight away, without the busy wait.
var connParams = []string{
	"_pragma=busy_timeout(10000)",
	"_txlock=immediate",
}

// withConnParams appends connParams and the synchronous level to dsn, which
// may be a plain path or a file: URI that already carries a query.
func withConnParams(dsn string, cfg openConfig) string {
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	params := append([]string{}, connParams...)
	if cfg.fullSync {
		params = append(params, "_pragma=synchronous(FULL)")
	} else {
		params = append(params, "_pragma=synchronous(NORMAL)")
	}
	if !cfg.noMmap {
		params = append(params, fmt.Sprintf("_pragma=mmap_size(%d)", mmapSize))
	}
	return dsn + sep + strings.Join(params, "&")
}

// mmapSize is how much of the database file SQLite reads through memory
// mapping instead of read calls. Its own page cache is 2 MB per connection,
// while a 100k-message library's database is about 120 MB, so most reads went
// to the OS every time. Mapped pages are the OS's file cache itself, shared
// by every connection, so this adds no memory of its own the way a larger
// per-connection cache_size would (that one made the Stats page slower: its
// parallel queries each warmed a cache of their own). At 100k messages it
// made listings, searches, Stats and Contacts 10 to 35% faster. Only address
// space is reserved; every release is 64-bit.
const mmapSize = 256 << 20

type openConfig struct {
	fullSync bool
	noMmap   bool
}

// Option changes how Open sets up the database.
type Option func(*openConfig)

// FullSync makes every commit wait until it is on disk (synchronous=FULL)
// instead of until the next checkpoint (NORMAL, the default). WAL with
// NORMAL never corrupts the database, but the last commits before a power
// cut can be lost. The browser app needs FULL: its "disk" lives in the
// guest's memory until the kernel writes it out about a second later, and
// people close tabs at any moment.
func FullSync() Option {
	return func(c *openConfig) { c.fullSync = true }
}

// NoMmap reads the database with plain reads only. The browser app uses it:
// its disk and memory are the same few hundred MB inside the tab, and mapping
// the file there would only count the same pages twice. LOCAL_EML_MMAP=off
// sets it too, for a library on a network share or removable drive: with a
// map, a read the disk can't serve ends the process instead of failing.
func NoMmap() Option {
	return func(c *openConfig) { c.noMmap = true }
}

func Open(ctx context.Context, dsn string, opts ...Option) (*Store, error) {
	var cfg openConfig
	for _, o := range opts {
		o(&cfg)
	}
	db, err := sql.Open("sqlite", withConnParams(dsn, cfg))
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	// journal_mode is stored in the database file, so once is enough.
	// foreign_keys stays one-shot on purpose: code already avoids relying on
	// it (see SetEmailCategory), and turning it on for every connection is a
	// behaviour change of its own.
	for _, pragma := range []string{
		"PRAGMA journal_mode = WAL",
		"PRAGMA foreign_keys = ON",
	} {
		if _, err := db.ExecContext(ctx, pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("%s: %w", pragma, err)
		}
	}
	s := &Store{DB: db}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.DB.Close()
}

// requireRow turns an UPDATE or DELETE that matched nothing into notFound.
func requireRow(res sql.Result, notFound error) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return notFound
	}
	return nil
}

// SnapshotTo writes a consistent point-in-time copy of the database to path
// via VACUUM INTO, which is safe against a live WAL-mode database (a plain
// file copy is not). The target must not already exist.
//
// Encrypted IMAP passwords are scrubbed from the copy: the AES key never
// leaves this machine, so on any other install the ciphertext is unrecoverable
// noise — exporting it is pure liability. Sync flags and cursors are cleared
// with them so a restored profile doesn't try to sync without credentials.
func (s *Store) SnapshotTo(ctx context.Context, path string) error {
	if _, err := s.DB.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return err
	}
	snap, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer snap.Close()
	_, err = snap.ExecContext(ctx, `UPDATE imap_profiles SET `+revokeIMAPSyncSet)
	return err
}

const schemaSQL = `
-- Finder's model: a built-in set of colours, one row each, seeded in migrate and
-- only ever renamed, plus any the user adds with a "#rrggbb" colour (those can
-- be deleted). Colour is the identity and carries the UNIQUE, and an empty name
-- on a built-in row means "show the colour's own name", which keeps the
-- default localizable without the database knowing a locale.
-- Declared before emails so the foreign key below always resolves.
CREATE TABLE IF NOT EXISTS categories (
  id INTEGER PRIMARY KEY,
  color TEXT UNIQUE NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  position INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS emails (
  id INTEGER PRIMARY KEY,
  sha256 TEXT UNIQUE NOT NULL,
  filename TEXT,
  subject TEXT,
  from_addr TEXT,
  to_addrs TEXT,
  cc_addrs TEXT,
  message_id TEXT,
  sent_at INTEGER,
  received_at INTEGER,
  size_bytes INTEGER,
  has_attachments INTEGER,
  attachment_count INTEGER,
  imported_at INTEGER,
  starred INTEGER NOT NULL DEFAULT 0,
  category_id INTEGER REFERENCES categories(id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS idx_emails_sent_at ON emails(sent_at DESC);
CREATE INDEX IF NOT EXISTS idx_emails_from ON emails(from_addr);

CREATE VIRTUAL TABLE IF NOT EXISTS emails_fts USING fts5(
  subject, from_addr, to_addrs, body_text,
  content='', tokenize='unicode61 remove_diacritics 2'
);

-- The search index AI agents use when secret masking is on (see secrets.go):
-- the same columns with every detected secret replaced, for the few messages
-- that have one. It keeps its content (only masked text), so a rescan can
-- replace a row. Messages without secrets are searched in emails_fts as usual.
CREATE VIRTUAL TABLE IF NOT EXISTS emails_fts_masked USING fts5(
  subject, from_addr, to_addrs, body_text, cc_addrs UNINDEXED, chosung UNINDEXED,
  tokenize='unicode61 remove_diacritics 2'
);
CREATE TRIGGER IF NOT EXISTS emails_fts_masked_follow_email AFTER DELETE ON emails
BEGIN
  DELETE FROM emails_fts_masked WHERE rowid = old.id;
END;

-- emails_fts is contentless, so SQLite refuses a plain DELETE and the documented
-- 'delete' command needs the original body_text, which a contentless index does
-- not keep. Deleting a row therefore has to orphan its index entry, which is
-- harmless only while its rowid is never handed to a different email: a
-- duplicate rowid insert into a contentless index succeeds silently, and the
-- old terms would then resolve to the new message. Plain INTEGER PRIMARY KEY
-- reuses max(id)+1 after the highest row is deleted, so ids come from this
-- high-water mark instead and only ever move forward.
CREATE TABLE IF NOT EXISTS email_id_seq (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  next_id INTEGER NOT NULL
);

DROP TABLE IF EXISTS email_tags;
DROP TABLE IF EXISTS tags;

CREATE TABLE IF NOT EXISTS imports (
  id TEXT PRIMARY KEY,
  source_kind TEXT NOT NULL,
  source_name TEXT,
  status TEXT NOT NULL,
  total INTEGER DEFAULT 0,
  processed INTEGER DEFAULT 0,
  duplicates INTEGER DEFAULT 0,
  errors INTEGER DEFAULT 0,
  started_at INTEGER,
  finished_at INTEGER
);

CREATE TABLE IF NOT EXISTS import_errors (
  id INTEGER PRIMARY KEY,
  import_id TEXT NOT NULL,
  path TEXT,
  message TEXT,
  FOREIGN KEY (import_id) REFERENCES imports(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS imap_profiles (
  id INTEGER PRIMARY KEY,
  name TEXT UNIQUE NOT NULL,
  host TEXT NOT NULL,
  port INTEGER,
  username TEXT NOT NULL,
  folder TEXT,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS s3_profiles (
  id INTEGER PRIMARY KEY,
  name TEXT UNIQUE NOT NULL,
  bucket TEXT NOT NULL,
  prefix TEXT,
  region TEXT,
  access_key_id TEXT,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

-- One row per attachment (not inline cid: images), so the attachment browser
-- can list and sort them without re-parsing every message. idx is the part's
-- position in the parsed message's attachment list, the same index
-- /api/emails/{sha}/attachments/{idx} serves. Derived from the blob: filled on
-- import and by BackfillAttachments for older rows.
CREATE TABLE IF NOT EXISTS attachments (
  id INTEGER PRIMARY KEY,
  email_id INTEGER NOT NULL REFERENCES emails(id) ON DELETE CASCADE,
  idx INTEGER NOT NULL,
  filename TEXT NOT NULL DEFAULT '',
  content_type TEXT NOT NULL DEFAULT '',
  size_bytes INTEGER NOT NULL DEFAULT 0,
  UNIQUE (email_id, idx)
);
CREATE INDEX IF NOT EXISTS idx_attachments_size ON attachments(size_bytes);
-- PRAGMA foreign_keys is per connection and Open only sets it on one pooled
-- connection, so the cascade above cannot be relied on. The trigger can.
CREATE TRIGGER IF NOT EXISTS attachments_follow_email AFTER DELETE ON emails
BEGIN
  DELETE FROM attachments WHERE email_id = old.id;
END;

-- The files inside zip attachments (folders left out: their files carry the
-- full path), so the attachment browser and Library search can find a file
-- that only exists inside a zip. att_idx is attachments.idx; pos keeps the
-- archive's own order. attachments.entry_count says whether the list was
-- read: NULL not yet (or not a zip), -1 unreadable, else the file count.
CREATE TABLE IF NOT EXISTS zip_entries (
  email_id INTEGER NOT NULL,
  att_idx INTEGER NOT NULL,
  pos INTEGER NOT NULL,
  name TEXT NOT NULL,
  size_bytes INTEGER NOT NULL DEFAULT 0,
  encrypted INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (email_id, att_idx, pos)
) WITHOUT ROWID;
CREATE TRIGGER IF NOT EXISTS zip_entries_follow_email AFTER DELETE ON emails
BEGIN
  DELETE FROM zip_entries WHERE email_id = old.id;
END;

-- Every address on a message, lower-cased, one row per role (0 From, 1 To,
-- 2 Cc), with the display name it carried there. The contact pages and the
-- with: search operator read it. Derived from the emails row: filled on
-- import and by backfillEmailAddrs for older rows.
CREATE TABLE IF NOT EXISTS email_addrs (
  email_id INTEGER NOT NULL,
  role INTEGER NOT NULL,
  addr TEXT NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (email_id, role, addr)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_email_addrs_addr ON email_addrs(addr, role);
CREATE TRIGGER IF NOT EXISTS email_addrs_follow_email AFTER DELETE ON emails
BEGIN
  DELETE FROM email_addrs WHERE email_id = old.id;
END;

-- Where mail came from, for the folder view (see folders.go). A source is an
-- IMAP login, an S3 bucket or an imported file (PST, mbox, zip, a picked
-- folder, loose uploads); kind + key is its identity, so importing the same
-- file or account again lands in the same place. A folder is a path inside
-- one source ('' is the source itself). Folders only mirror the source: the
-- app never makes or moves one by hand. The .eml files on disk stay a flat
-- list; this is bookkeeping only, and a message with no email_folders row
-- (anything imported before this existed) is shown as Unsorted.
CREATE TABLE IF NOT EXISTS mail_sources (
  id INTEGER PRIMARY KEY,
  kind TEXT NOT NULL,
  key TEXT NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  UNIQUE (kind, key)
);
CREATE TABLE IF NOT EXISTS folders (
  id INTEGER PRIMARY KEY,
  source_id INTEGER NOT NULL REFERENCES mail_sources(id) ON DELETE CASCADE,
  path TEXT NOT NULL,
  role TEXT NOT NULL DEFAULT '',
  UNIQUE (source_id, path)
);
CREATE INDEX IF NOT EXISTS idx_folders_role ON folders(role) WHERE role <> '';
-- One message can sit in several folders: the same bytes imported from two
-- places (an IMAP Inbox and a PST backup of it) are one file and one row.
CREATE TABLE IF NOT EXISTS email_folders (
  email_id INTEGER NOT NULL,
  folder_id INTEGER NOT NULL,
  PRIMARY KEY (email_id, folder_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_email_folders_folder ON email_folders(folder_id, email_id);
CREATE TRIGGER IF NOT EXISTS email_folders_follow_email AFTER DELETE ON emails
BEGIN
  DELETE FROM email_folders WHERE email_id = old.id;
END;

-- User-tunable knobs the UI can change at runtime (e.g. the IMAP poll
-- interval), as opposed to env vars, which need a restart.
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
`

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.DB.ExecContext(ctx, schemaSQL); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "emails", "starred", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	// label: the name the person gave a source or folder in the folder view
	// (folder_edit.go); '' keeps the name the source gives it.
	if err := s.ensureColumn(ctx, "mail_sources", "label", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "folders", "label", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// endpoint/path_style: S3-compatible services (MinIO, R2, B2...). NULL
	// endpoint keeps a profile on AWS, which is what every older profile is.
	if err := s.ensureColumn(ctx, "s3_profiles", "endpoint", "TEXT"); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "s3_profiles", "path_style", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_emails_starred ON emails(starred) WHERE starred = 1`); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "emails", "chosung_text", "TEXT"); err != nil {
		return err
	}
	// cjk_indexed: 1 once the row's Chinese/Japanese text is in
	// emails_fts_cjk (see cjk.go); NULL for rows the startup repair still has
	// to index.
	if _, err := s.DB.ExecContext(ctx, cjkFTSSchema); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "emails", "cjk_indexed", "INTEGER"); err != nil {
		return err
	}
	// reading_text: pinyin of subject + sender for by:sound (readings.go);
	// NULL until BackfillReadings reaches rows from before it existed.
	if err := s.ensureColumn(ctx, "emails", "reading_text", "TEXT"); err != nil {
		return err
	}
	// reading_ja: Japanese readings of subject + sender (japanese_readings.go),
	// written only while the Japanese pack is installed; NULL until then.
	if err := s.ensureColumn(ctx, "emails", "reading_ja", "TEXT"); err != nil {
		return err
	}
	// read: 0 until the message is opened. Only meaningful once read tracking
	// is switched on; the partial index serves the "unread only" filter.
	if err := s.ensureColumn(ctx, "emails", "read", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_emails_unread ON emails(read) WHERE read = 0`); err != nil {
		return err
	}
	// flag: '' | 'spam' | 'phishing' | 'safe'. Quarantined mail is hidden from
	// listings and served as plain text only; the partial index serves the
	// settings page.
	if err := s.ensureColumn(ctx, "emails", "flag", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_emails_flag ON emails(flag) WHERE flag != ''`); err != nil {
		return err
	}
	// risk: JSON array of phishing findings. NULL means "not assessed yet" so
	// the startup backfill can find pre-existing rows; '[]' means clean.
	if err := s.ensureColumn(ctx, "emails", "risk", "TEXT"); err != nil {
		return err
	}
	// SQLite only permits ADD COLUMN with a REFERENCES clause when the default is
	// NULL, which it is here.
	if err := s.ensureColumn(ctx, "emails", "category_id",
		"INTEGER REFERENCES categories(id) ON DELETE SET NULL"); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_emails_category ON emails(category_id)
		 WHERE category_id IS NOT NULL`); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "emails", "thread_id", "TEXT"); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_emails_thread ON emails(thread_id)
		 WHERE thread_id IS NOT NULL`); err != nil {
		return err
	}
	// secret_scan: the redact.Version that scanned the row for secrets (NULL
	// before any scan); secret_count: how many it found. See secrets.go.
	if err := s.ensureColumn(ctx, "emails", "secret_scan", "INTEGER"); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "emails", "secret_count", "INTEGER"); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "attachments", "entry_count", "INTEGER"); err != nil {
		return err
	}
	if err := s.ensureColumn(ctx, "attachments", "kind", "TEXT"); err != nil {
		return err
	}
	// File names searched by sound (file_readings.go): 초성, pinyin and,
	// with the Japanese pack, Japanese readings. NULL until written.
	for _, t := range []string{"attachments", "zip_entries"} {
		for _, col := range []string{"chosung", "reading", "reading_ja"} {
			if err := s.ensureColumn(ctx, t, col, "TEXT"); err != nil {
				return err
			}
		}
	}
	if _, err := s.DB.ExecContext(ctx,
		`CREATE INDEX IF NOT EXISTS idx_attachments_kind ON attachments(kind, size_bytes)`); err != nil {
		return err
	}
	// The stats page reads (sent_at, size_bytes) for every dated message and
	// the five largest by size; those two indexes let it skip the wide rows.
	for _, ddl := range []string{
		`CREATE INDEX IF NOT EXISTS idx_emails_sent_size ON emails(sent_at, size_bytes)`,
		`CREATE INDEX IF NOT EXISTS idx_emails_size ON emails(size_bytes)`,
		// GetContact's "goes by the same name" lookup matches names without
		// regard to case; without this it scanned every address row.
		`CREATE INDEX IF NOT EXISTS idx_email_addrs_name ON email_addrs(name COLLATE NOCASE)`,
	} {
		if _, err := s.DB.ExecContext(ctx, ddl); err != nil {
			return err
		}
	}
	if err := s.syncAttachmentKinds(ctx); err != nil {
		return err
	}
	if err := s.seedCategories(ctx); err != nil {
		return err
	}
	if err := s.backfillChosung(ctx); err != nil {
		return err
	}
	if err := s.backfillEmailAddrs(ctx); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx,
		`INSERT OR IGNORE INTO email_id_seq (id, next_id)
		 SELECT 1, IFNULL(MAX(id), 0) + 1 FROM emails`); err != nil {
		return err
	}
	for _, col := range []struct{ name, ddl string }{
		{"sync_enabled", "INTEGER NOT NULL DEFAULT 0"},
		{"uid_validity", "INTEGER"},
		{"last_uid", "INTEGER"},
		{"last_synced_at", "INTEGER"},
		{"encrypted_password", "BLOB"},
	} {
		if err := s.ensureColumn(ctx, "imap_profiles", col.name, col.ddl); err != nil {
			return err
		}
	}
	if err := s.migrateIMAPFolders(ctx); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, dataGenSQL); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, listGenSQL); err != nil {
		return err
	}
	return nil
}

func (s *Store) backfillChosung(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, COALESCE(subject, ''), COALESCE(from_addr, '')
		 FROM emails WHERE chosung_text IS NULL`)
	if err != nil {
		return err
	}
	type pending struct {
		id   int64
		text string
	}
	var todo []pending
	for rows.Next() {
		var id int64
		var subject, from string
		if err := rows.Scan(&id, &subject, &from); err != nil {
			rows.Close()
			return err
		}
		todo = append(todo, pending{id: id, text: toChosung(subject + " " + from)})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, p := range todo {
		if _, err := s.DB.ExecContext(ctx,
			`UPDATE emails SET chosung_text = ? WHERE id = ?`, p.text, p.id); err != nil {
			return err
		}
	}
	return nil
}

// UserVersion reads SQLite's PRAGMA user_version, used as a marker for one-time
// data repairs that need more than SQL (e.g. re-parsing blobs).
func (s *Store) UserVersion(ctx context.Context) (int, error) {
	var v int
	err := s.DB.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	return v, err
}

func (s *Store) SetUserVersion(ctx context.Context, v int) error {
	// PRAGMA does not support parameter binding.
	_, err := s.DB.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", v))
	return err
}

func (s *Store) ensureColumn(ctx context.Context, table, column, ddl string) error {
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx,
		fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, ddl))
	return err
}
