package exporter

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/hwhang0917/local-eml/internal/backupcrypt"
)

// A folder backup is the S3 export's layout on a local or mounted disk: one
// "<sha>.eml" per message under emails/, plus the database snapshot. Files are
// named by content, so a run only copies what the folder doesn't have yet and
// a backup of 100,000 messages costs seconds once the first run is done.
// Nothing is ever deleted from the folder: mail deleted from the library stays
// in the backup, which is the point of having one.

// BackupEmailsDir holds the .eml files inside a backup folder.
const BackupEmailsDir = "emails"

const backupReadme = `This folder is a Local Eml backup.

emails/        every message, one .eml file each, named by its SHA-256
local-eml.db   stars, categories, settings and profiles (no passwords)

To restore on a new computer:
1. In Local Eml, go to Import and drop the "emails" folder onto the page.
2. Go to Settings > Restore from backup and choose local-eml.db.

Local Eml adds to this folder on every backup and never deletes from it.
`

const backupReadmeEncrypted = `This folder is an encrypted Local Eml backup.

emails/            every message, one .eml.age file each, named by its SHA-256
local-eml.db.age   stars, categories, settings and profiles (no passwords)
key.age            the key that opens them, locked with your passphrase

Every file is encrypted with age (https://age-encryption.org). Without the
passphrase or the recovery key, nobody can read this backup, Local Eml
included.

To restore on a new computer: in Local Eml, go to Settings > Restore from
backup, choose "Encrypted backup folder", and give this folder's path and
your passphrase (or the recovery key).

Without Local Eml, the age command-line tool opens any file:
  age -d -o key.txt key.age                       (asks for the passphrase)
  age -d -i key.txt -o message.eml emails/<sha>.eml.age

Local Eml adds to this folder on every backup and never deletes from it.
`

// BackupEncryption encrypts a folder backup for one age recipient; see
// package backupcrypt. Wrapped is key.age's contents, written to a folder
// that doesn't have it yet.
type BackupEncryption struct {
	Recipient string
	Wrapped   []byte
}

var (
	// ErrBackupFolderEncrypted: the folder holds an encrypted backup, and
	// encryption is off.
	ErrBackupFolderEncrypted = errors.New("this folder holds an encrypted backup: turn encryption on with its passphrase, or choose another folder")
	// ErrBackupFolderPlain: the folder holds an unencrypted backup, and
	// encryption is on. Mixing the two would leave the old files readable.
	ErrBackupFolderPlain = errors.New("this folder holds an unencrypted backup: choose an empty folder for encrypted backups")
	// ErrBackupFolderOtherKey: the folder's key.age is not this library's.
	ErrBackupFolderOtherKey = errors.New("this folder holds a backup encrypted with another key: choose another folder")
)

// CheckBackupFolderKind refuses to mix encrypted and unencrypted backups in
// one folder, and backups made with different keys.
func CheckBackupFolderKind(dir string, enc *BackupEncryption) error {
	keyPath := filepath.Join(dir, backupcrypt.KeyFile)
	existing, keyErr := os.ReadFile(keyPath)
	hasKey := keyErr == nil
	if enc == nil {
		if hasKey {
			return ErrBackupFolderEncrypted
		}
		return nil
	}
	if hasKey && !bytes.Equal(bytes.TrimSpace(existing), bytes.TrimSpace(enc.Wrapped)) {
		return ErrBackupFolderOtherKey
	}
	if _, err := os.Stat(filepath.Join(dir, DBObjectName)); err == nil {
		return ErrBackupFolderPlain
	}
	ents, _ := os.ReadDir(filepath.Join(dir, BackupEmailsDir))
	for _, de := range ents {
		if strings.HasSuffix(de.Name(), ".eml") {
			return ErrBackupFolderPlain
		}
	}
	return nil
}

// BackupResult is what one run did.
type BackupResult struct {
	Added   int           `json:"added"`
	Total   int           `json:"total"`
	Failed  int           `json:"failed"`
	Elapsed time.Duration `json:"-"`
}

// CheckBackupDir makes sure dir is an absolute path Local Eml can write to,
// creating it if needed.
func CheckBackupDir(dir string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("the backup folder must be a full path, such as D:\\Backups\\Mail or /Volumes/Drive/Mail")
	}
	if err := os.MkdirAll(filepath.Join(dir, BackupEmailsDir), 0o700); err != nil {
		return fmt.Errorf("can't create the backup folder: %w", err)
	}
	probe, err := os.CreateTemp(dir, ".local-eml-write-test-")
	if err != nil {
		return fmt.Errorf("can't write to the backup folder: %w", err)
	}
	probe.Close()
	return os.Remove(probe.Name())
}

// BackupToFolder copies every message the folder lacks, then replaces the
// database snapshot. A message that fails to copy is counted and skipped; the
// run fails only when the folder itself is unusable.
//
// With enc, every file is encrypted for enc.Recipient: "<sha>.eml.age" and
// "local-eml.db.age", plus key.age. The database snapshot is taken in the
// library's own folder and only its encrypted copy reaches the backup.
func (e *Exporter) BackupToFolder(ctx context.Context, dir string, enc *BackupEncryption) (BackupResult, error) {
	start := time.Now()
	var res BackupResult
	if err := CheckBackupDir(dir); err != nil {
		return res, err
	}
	if err := CheckBackupFolderKind(dir, enc); err != nil {
		return res, err
	}
	emailsDir := filepath.Join(dir, BackupEmailsDir)
	suffix := ".eml"
	copyOne := copyFile
	if enc != nil {
		recipient, err := backupcrypt.ParseRecipient(enc.Recipient)
		if err != nil {
			return res, fmt.Errorf("backup key: %w", err)
		}
		keyPath := filepath.Join(dir, backupcrypt.KeyFile)
		if _, err := os.Stat(keyPath); err != nil {
			if err := os.WriteFile(keyPath, enc.Wrapped, 0o600); err != nil {
				return res, fmt.Errorf("save %s: %w", backupcrypt.KeyFile, err)
			}
		}
		suffix = ".eml" + backupcrypt.Suffix
		copyOne = func(src, dst string) error {
			return backupcrypt.EncryptFile(src, dst+backupcrypt.Suffix, recipient)
		}
	}

	have := map[string]bool{}
	ents, err := os.ReadDir(emailsDir)
	if err != nil {
		return res, err
	}
	for _, de := range ents {
		if name, ok := strings.CutSuffix(de.Name(), suffix); ok && len(name) == shaHexLen {
			have[name] = true
		}
	}

	entries, err := e.Store.AllExportEntries(ctx)
	if err != nil {
		return res, fmt.Errorf("list emails: %w", err)
	}
	res.Total = len(entries)
	var todo []string
	for _, em := range entries {
		if !have[em.SHA256] {
			have[em.SHA256] = true // a message listed twice is copied once
			todo = append(todo, em.SHA256)
		}
	}
	added, failed := e.copyToBackup(ctx, todo, emailsDir, copyOne)
	res.Added, res.Failed = added, failed
	if err := ctx.Err(); err != nil {
		return res, err
	}

	if enc != nil {
		if err := e.backupDBEncrypted(ctx, dir, copyOne); err != nil {
			return res, err
		}
		_ = os.WriteFile(filepath.Join(dir, "README.txt"), []byte(backupReadmeEncrypted), 0o600)
		res.Elapsed = time.Since(start)
		return res, nil
	}

	// The snapshot goes to a temp name in the folder and is renamed over the
	// old one, so an interrupted run never leaves a half-written database.
	tmp := filepath.Join(dir, "."+DBObjectName+".tmp")
	_ = os.Remove(tmp)
	if err := e.Store.SnapshotTo(ctx, tmp); err != nil {
		_ = os.Remove(tmp)
		return res, fmt.Errorf("snapshot db: %w", err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, DBObjectName)); err != nil {
		_ = os.Remove(tmp)
		return res, fmt.Errorf("save db snapshot: %w", err)
	}
	_ = os.WriteFile(filepath.Join(dir, "README.txt"), []byte(backupReadme), 0o600)

	res.Elapsed = time.Since(start)
	return res, nil
}

// backupDBEncrypted snapshots the database next to the library's own and
// writes only its encrypted copy into the backup folder.
func (e *Exporter) backupDBEncrypted(ctx context.Context, dir string, encrypt func(src, dst string) error) error {
	tmp, err := os.CreateTemp(filepath.Dir(e.Paths.DBFile()), ".backup-snapshot-*")
	if err != nil {
		return fmt.Errorf("snapshot db: %w", err)
	}
	tmp.Close()
	_ = os.Remove(tmp.Name()) // SnapshotTo wants to create it
	defer os.Remove(tmp.Name())
	if err := e.Store.SnapshotTo(ctx, tmp.Name()); err != nil {
		return fmt.Errorf("snapshot db: %w", err)
	}
	if err := encrypt(tmp.Name(), filepath.Join(dir, DBObjectName)); err != nil {
		return fmt.Errorf("save db snapshot: %w", err)
	}
	return nil
}

// backupWorkers is how many messages a backup copies at once. On a local
// disk one at a time is already about as fast as the disk, but on a network
// share, NAS or USB drive every file costs a few milliseconds of round trips
// (create, write, close, rename) that overlapping copies hide.
var backupWorkers = 8

// copyFile is copyAtomic; tests and benchmarks may wrap it.
var copyFile = copyAtomic

// copyToBackup copies the given messages into dir, several at once. It stops
// starting new copies once ctx is cancelled; a copy under way finishes, and
// one stopped half way never leaves a partial .eml (see copyAtomic).
func (e *Exporter) copyToBackup(ctx context.Context, shas []string, dir string, copyOne func(src, dst string) error) (added, failed int) {
	var mu sync.Mutex
	work := make(chan string)
	var wg sync.WaitGroup
	for w := 0; w < min(max(backupWorkers, 1), max(len(shas), 1)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for sha := range work {
				err := copyOne(e.Paths.BlobFor(sha), filepath.Join(dir, s3ObjectName(sha)))
				mu.Lock()
				if err != nil {
					failed++
				} else {
					added++
				}
				mu.Unlock()
				if err != nil {
					slog.Warn("backup copy failed", slog.String("sha256", sha), slog.String("err", err.Error()))
				}
			}
		}()
	}
	for _, sha := range shas {
		if ctx.Err() != nil {
			break
		}
		work <- sha
	}
	close(work)
	wg.Wait()
	return added, failed
}

// copyAtomic copies src to dst through a temp file, so a crash mid-copy leaves
// no truncated .eml that a later run would mistake for a finished one.
func copyAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if st, err := in.Stat(); err == nil {
		_ = os.Chtimes(tmp, st.ModTime(), st.ModTime())
	}
	return os.Rename(tmp, dst)
}
