package store

import (
	"context"
	"database/sql"
	"fmt"
)

// migrationStep brings one part of an existing database up to the current
// schema. Every step is idempotent: it runs on each start and does nothing
// once its change is in place.
type migrationStep func(s *Store, ctx context.Context) error

// migrate runs schemaSQL and then every step in migrationSteps, in order.
// Order matters: a column or index may depend on an earlier step, and the
// backfills read columns that earlier steps add.
func (s *Store) migrate(ctx context.Context) error {
	for _, step := range migrationSteps() {
		if err := step(s, ctx); err != nil {
			return err
		}
	}
	return nil
}

func migrationSteps() []migrationStep {
	return []migrationStep{
		execSQL(schemaSQL),
		addColumn("emails", "starred", "INTEGER NOT NULL DEFAULT 0"),
		// label: the name the person gave a source or folder in the folder view
		// (folder_edit.go); '' keeps the name the source gives it.
		addColumn("mail_sources", "label", "TEXT NOT NULL DEFAULT ''"),
		addColumn("folders", "label", "TEXT NOT NULL DEFAULT ''"),
		// endpoint/path_style: S3-compatible services (MinIO, R2, B2...). NULL
		// endpoint keeps a profile on AWS, which is what every older profile is.
		addColumn("s3_profiles", "endpoint", "TEXT"),
		addColumn("s3_profiles", "path_style", "INTEGER NOT NULL DEFAULT 0"),
		execSQL(`CREATE INDEX IF NOT EXISTS idx_emails_starred ON emails(starred) WHERE starred = 1`),
		addColumn("emails", "chosung_text", "TEXT"),
		// cjk_indexed: 1 once the row's Chinese/Japanese text is in
		// emails_fts_cjk (see cjk.go); NULL for rows the startup repair still
		// has to index.
		execSQL(cjkFTSSchema),
		addColumn("emails", "cjk_indexed", "INTEGER"),
		// fold_indexed: 1 once the row's accent-folded words are in
		// emails_fts_fold (see fold.go); NULL for rows the startup repair
		// still has to index. name_fold: a file name folded the same way, for
		// the LIKE match on names; NULL until BackfillFileFolds reaches it.
		execSQL(foldFTSSchema),
		addColumn("emails", "fold_indexed", "INTEGER"),
		// reading_text: pinyin of subject + sender for by:sound (readings.go);
		// NULL until BackfillReadings reaches rows from before it existed.
		addColumn("emails", "reading_text", "TEXT"),
		// reading_ja: Japanese readings of subject + sender
		// (japanese_readings.go), written only while the Japanese pack is
		// installed; NULL until then.
		addColumn("emails", "reading_ja", "TEXT"),
		// read: 0 until the message is opened. Only meaningful once read
		// tracking is switched on; the partial index serves "unread only".
		addColumn("emails", "read", "INTEGER NOT NULL DEFAULT 0"),
		execSQL(`CREATE INDEX IF NOT EXISTS idx_emails_unread ON emails(read) WHERE read = 0`),
		// flag: '' | 'spam' | 'phishing' | 'safe'. Quarantined mail is hidden
		// from listings and served as plain text only; the partial index
		// serves the settings page.
		addColumn("emails", "flag", "TEXT NOT NULL DEFAULT ''"),
		execSQL(`CREATE INDEX IF NOT EXISTS idx_emails_flag ON emails(flag) WHERE flag != ''`),
		// risk: JSON array of phishing findings. NULL means "not assessed yet"
		// so the startup backfill can find pre-existing rows; '[]' means clean.
		addColumn("emails", "risk", "TEXT"),
		// signature: the kind of signature the message carries (see
		// internal/mailsig), '' when unsigned, NULL until the startup repair
		// has looked. The partial index serves is:signed.
		addColumn("emails", "signature", "TEXT"),
		execSQL(`CREATE INDEX IF NOT EXISTS idx_emails_signed ON emails(signature) WHERE signature <> ''`),
		// SQLite only permits ADD COLUMN with a REFERENCES clause when the
		// default is NULL, which it is here.
		addColumn("emails", "category_id", "INTEGER REFERENCES categories(id) ON DELETE SET NULL"),
		execSQL(`CREATE INDEX IF NOT EXISTS idx_emails_category ON emails(category_id)
		 WHERE category_id IS NOT NULL`),
		addColumn("emails", "thread_id", "TEXT"),
		execSQL(`CREATE INDEX IF NOT EXISTS idx_emails_thread ON emails(thread_id)
		 WHERE thread_id IS NOT NULL`),
		// secret_scan: the redact.Version that scanned the row for secrets
		// (NULL before any scan); secret_count: how many it found. See
		// secrets.go.
		addColumn("emails", "secret_scan", "INTEGER"),
		addColumn("emails", "secret_count", "INTEGER"),
		addColumn("attachments", "entry_count", "INTEGER"),
		addColumn("attachments", "kind", "TEXT"),
		// File names searched by sound (file_readings.go): 초성, pinyin and,
		// with the Japanese pack, Japanese readings. NULL until written.
		addColumns([]string{"attachments", "zip_entries"}, []string{"chosung", "reading", "reading_ja"}, "TEXT"),
		addColumns([]string{"attachments", "zip_entries"}, []string{"name_fold"}, "TEXT"),
		execSQL(`CREATE INDEX IF NOT EXISTS idx_attachments_kind ON attachments(kind, size_bytes)`),
		// The stats page reads (sent_at, size_bytes) for every dated message
		// and the five largest by size; those two indexes let it skip the
		// wide rows.
		execSQL(`CREATE INDEX IF NOT EXISTS idx_emails_sent_size ON emails(sent_at, size_bytes)`),
		execSQL(`CREATE INDEX IF NOT EXISTS idx_emails_size ON emails(size_bytes)`),
		// GetContact's "goes by the same name" lookup matches names without
		// regard to case; without this it scanned every address row.
		execSQL(`CREATE INDEX IF NOT EXISTS idx_email_addrs_name ON email_addrs(name COLLATE NOCASE)`),
		(*Store).syncAttachmentKinds,
		(*Store).seedCategories,
		(*Store).backfillChosung,
		(*Store).backfillEmailAddrs,
		execSQL(`INSERT OR IGNORE INTO email_id_seq (id, next_id)
		 SELECT 1, IFNULL(MAX(id), 0) + 1 FROM emails`),
		addColumn("imap_profiles", "sync_enabled", "INTEGER NOT NULL DEFAULT 0"),
		addColumn("imap_profiles", "uid_validity", "INTEGER"),
		addColumn("imap_profiles", "last_uid", "INTEGER"),
		addColumn("imap_profiles", "last_synced_at", "INTEGER"),
		addColumn("imap_profiles", "encrypted_password", "BLOB"),
		(*Store).migrateIMAPFolders,
		execSQL(blockedEmailsSchema),
		// skipped: messages an import left out because they are blocked.
		addColumn("imports", "skipped", "INTEGER NOT NULL DEFAULT 0"),
		execSQL(dataGenSQL),
		execSQL(listGenSQL),
	}
}

func execSQL(query string) migrationStep {
	return func(s *Store, ctx context.Context) error {
		_, err := s.DB.ExecContext(ctx, query)
		return err
	}
}

func addColumn(table, column, ddl string) migrationStep {
	return func(s *Store, ctx context.Context) error {
		return s.ensureColumn(ctx, table, column, ddl)
	}
}

// addColumns adds every column to every table, with the same definition.
func addColumns(tables, columns []string, ddl string) migrationStep {
	return func(s *Store, ctx context.Context) error {
		for _, table := range tables {
			for _, column := range columns {
				if err := s.ensureColumn(ctx, table, column, ddl); err != nil {
					return err
				}
			}
		}
		return nil
	}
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
