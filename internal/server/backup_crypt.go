package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"

	"github.com/hwhang0917/local-eml/internal/backupcrypt"
	"github.com/hwhang0917/local-eml/internal/exporter"
	"github.com/hwhang0917/local-eml/internal/importer"
)

// BackupKeySettingKey holds the encrypted backup's public key and key.age.
// It is kept apart from "backup" because the backup settings save that one
// whole, and it is never restored from a file: a crafted snapshot must not
// be able to swap in a key someone else holds.
const BackupKeySettingKey = "backup_key"

// backupKey is the encryption of folder backups. The private key is never
// stored in the library, only inside Wrapped (key.age), which the passphrase
// locks.
type backupKey struct {
	Recipient string `json:"recipient"`
	Wrapped   []byte `json:"wrapped"`
}

func (s *Server) backupEncryption(ctx context.Context) *exporter.BackupEncryption {
	k, _ := readSettingJSON[backupKey](ctx, s, BackupKeySettingKey)
	if k.Recipient == "" {
		return nil
	}
	return &exporter.BackupEncryption{Recipient: k.Recipient, Wrapped: k.Wrapped}
}

// POST /api/backup/encryption  {"passphrase": "..."}
//
// Turns encryption on for the backup folder. A folder that already has
// key.age (this library's earlier backups, or a reinstall pointed at the old
// drive) is opened with the passphrase and its key is reused. Otherwise a new
// key is made, key.age is written to the folder, and the recovery key comes
// back once, for the user to keep.
func (s *Server) handleEnableBackupEncryption(w http.ResponseWriter, r *http.Request) {
	if s.TemporarySession {
		http.Error(w, "backups are off in a temporary session", http.StatusConflict)
		return
	}
	var body struct {
		Passphrase string `json:"passphrase"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	ctx := r.Context()
	cfg, err := s.backupConfig(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if cfg.Dir == "" {
		http.Error(w, "choose a backup folder first", http.StatusBadRequest)
		return
	}
	if s.backup.isRunning() {
		http.Error(w, "a backup is running; try again when it finishes", http.StatusConflict)
		return
	}
	if err := checkBackupDir(cfg.Dir); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	keyPath := filepath.Join(cfg.Dir, backupcrypt.KeyFile)
	var key backupKey
	recovery := ""
	if wrapped, err := os.ReadFile(keyPath); err == nil {
		id, err := backupcrypt.Unwrap(wrapped, body.Passphrase)
		if err != nil {
			http.Error(w, "this folder already has an encrypted backup, and "+err.Error()+" for it", http.StatusBadRequest)
			return
		}
		key = backupKey{Recipient: id.Recipient().String(), Wrapped: wrapped}
	} else {
		if err := exporter.CheckBackupFolderKind(cfg.Dir, &exporter.BackupEncryption{}); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		k, err := backupcrypt.NewKey(body.Passphrase)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := os.WriteFile(keyPath, k.Wrapped, 0o600); err != nil {
			http.Error(w, "save "+backupcrypt.KeyFile+": "+err.Error(), http.StatusInternalServerError)
			return
		}
		key = backupKey{Recipient: k.Recipient, Wrapped: k.Wrapped}
		recovery = k.RecoveryKey
	}
	if err := writeSettingJSON(ctx, s, BackupKeySettingKey, key); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	slog.Info("backup encryption on", "dir", cfg.Dir, "new_key", recovery != "")
	writeJSON(w, http.StatusOK, map[string]any{"recovery_key": recovery, "recipient": key.Recipient})
}

// DELETE /api/backup/encryption
//
// Turns encryption off. The folder keeps its encrypted files; backups into it
// stop until encryption is back on or another folder is chosen, so the two
// kinds never mix.
func (s *Server) handleDisableBackupEncryption(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.SetSetting(r.Context(), BackupKeySettingKey, ""); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	slog.Info("backup encryption off")
	w.WriteHeader(http.StatusNoContent)
}

// kindBackupRestore is restoring a backup folder. It shows on the Import page
// like any import.
const kindBackupRestore = "backup-restore"

// Backup folder kinds, as POST /api/restore/folder/inspect reports them.
const (
	backupFolderEncrypted = "encrypted" // has key.age
	backupFolderPlain     = "plain"     // emails/*.eml and/or local-eml.db
	backupFolderNone      = "none"      // exists, but holds no Local Eml backup
	backupFolderMissing   = "missing"   // no such folder
)

// inspectBackupFolder says what kind of backup dir holds, so the restore form
// asks for a passphrase only when one is needed.
func inspectBackupFolder(dir string) (kind string, messages int) {
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return backupFolderMissing, 0
	}
	_, keyErr := os.Stat(filepath.Join(dir, backupcrypt.KeyFile))
	encrypted := keyErr == nil
	ents, _ := os.ReadDir(filepath.Join(dir, exporter.BackupEmailsDir))
	for _, de := range ents {
		name := de.Name()
		if de.IsDir() {
			continue
		}
		if (encrypted && strings.HasSuffix(name, ".eml"+backupcrypt.Suffix)) || (!encrypted && strings.HasSuffix(name, ".eml")) {
			messages++
		}
	}
	if encrypted {
		return backupFolderEncrypted, messages
	}
	if _, err := os.Stat(filepath.Join(dir, exporter.DBObjectName)); err == nil || messages > 0 {
		return backupFolderPlain, messages
	}
	return backupFolderNone, 0
}

// cleanBackupDir trims a typed folder path and insists on a full one.
func cleanBackupDir(w http.ResponseWriter, raw string) (string, bool) {
	dir := filepath.Clean(strings.TrimSpace(raw))
	if !filepath.IsAbs(dir) {
		http.Error(w, "give the backup folder's full path", http.StatusBadRequest)
		return "", false
	}
	return dir, true
}

// POST /api/restore/folder/inspect  {"dir"}
//
// Reports whether dir holds an encrypted backup, a plain one, or none.
func (s *Server) handleInspectBackupFolder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Dir string `json:"dir"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	dir, ok := cleanBackupDir(w, body.Dir)
	if !ok {
		return
	}
	kind, n := inspectBackupFolder(dir)
	writeJSON(w, http.StatusOK, map[string]any{"kind": kind, "messages": n})
}

// POST /api/restore/folder  {"dir", "passphrase" | "recovery_key"}
// (also mounted at /api/restore/encrypted, its name before plain folders
// could be restored too)
//
// Imports every message of a backup folder, then merges its database the way
// a restore from an export file does. An encrypted folder needs the
// passphrase or the recovery key; a plain one needs neither. Runs as a job.
func (s *Server) handleRestoreFolder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Dir         string `json:"dir"`
		Passphrase  string `json:"passphrase"`
		RecoveryKey string `json:"recovery_key"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	dir, ok := cleanBackupDir(w, body.Dir)
	if !ok {
		return
	}
	emailsDir := filepath.Join(dir, exporter.BackupEmailsDir)
	var (
		src       importer.Source
		mergeDB   func() error
		recovered = strings.TrimSpace(body.RecoveryKey) != ""
	)
	switch kind, _ := inspectBackupFolder(dir); {
	case kind == backupFolderEncrypted || recovered:
		id, err := openBackupKey(dir, body.Passphrase, body.RecoveryKey)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		src = importer.NewEncryptedBackupSource(emailsDir, id)
		mergeDB = func() error { return s.restoreEncryptedDB(dir, id) }
	case kind == backupFolderPlain:
		paths, names := plainBackupEmails(emailsDir)
		src = importer.NewLocalEMLSource("backup folder", paths, names)
		mergeDB = func() error { return s.restorePlainDB(dir) }
	case kind == backupFolderMissing:
		http.Error(w, "there is no folder at "+dir, http.StatusBadRequest)
		return
	default:
		http.Error(w, "this folder doesn't hold a Local Eml backup (no emails folder, local-eml.db or key.age)", http.StatusBadRequest)
		return
	}
	jobID, err := s.queueJob(r.Context(), kindBackupRestore, "backup "+dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	slog.Info("backup folder restore requested", "dir", dir, "import_id", jobID)
	go s.runJob(jobID, kindBackupRestore, src, nil, func() {
		if err := mergeDB(); err != nil {
			slog.Error("backup restore: database not merged", "err", err.Error())
			_ = s.Store.RecordImportError(context.Background(), jobID, exporter.DBObjectName, err.Error())
		}
	})
	writeJobAccepted(w, "import_id", jobID, kindBackupRestore, nil)
}

// plainBackupEmails lists the .eml files of an unencrypted backup.
func plainBackupEmails(emailsDir string) (paths, names []string) {
	ents, _ := os.ReadDir(emailsDir)
	for _, de := range ents {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".eml") {
			continue
		}
		paths = append(paths, filepath.Join(emailsDir, de.Name()))
		names = append(names, de.Name())
	}
	return paths, names
}

// restorePlainDB merges an unencrypted backup's local-eml.db. It works on a
// copy, so the backup folder is only ever read.
func (s *Server) restorePlainDB(dir string) error {
	f, err := os.Open(filepath.Join(dir, exporter.DBObjectName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	return s.mergeSnapshot(f)
}

// openBackupKey gets the folder's private key from the recovery key, or from
// key.age and the passphrase.
func openBackupKey(dir, passphrase, recovery string) (*age.X25519Identity, error) {
	wrapped, keyErr := os.ReadFile(filepath.Join(dir, backupcrypt.KeyFile))
	if strings.TrimSpace(recovery) != "" {
		id, err := backupcrypt.ParseRecoveryKey(recovery)
		if err != nil {
			return nil, err
		}
		// Try it on the database copy, which only reads the file's header,
		// so a wrong recovery key fails now rather than on every message.
		if rc, err := backupcrypt.Open(filepath.Join(dir, exporter.DBObjectName+backupcrypt.Suffix), id); err == nil {
			rc.Close()
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("this recovery key doesn't open the backup in this folder")
		}
		return id, nil
	}
	if keyErr != nil {
		if errors.Is(keyErr, os.ErrNotExist) {
			return nil, errors.New("this folder has no key.age, so it isn't an encrypted Local Eml backup (or give the recovery key)")
		}
		return nil, keyErr
	}
	return backupcrypt.Unwrap(wrapped, passphrase)
}

// restoreEncryptedDB decrypts the backup's database next to the library's
// own and merges it, then deletes the plaintext copy.
func (s *Server) restoreEncryptedDB(dir string, id age.Identity) error {
	enc := filepath.Join(dir, exporter.DBObjectName+backupcrypt.Suffix)
	rc, err := backupcrypt.Open(enc, id)
	if errors.Is(err, os.ErrNotExist) {
		return nil // a backup interrupted before its first snapshot
	}
	if err != nil {
		return err
	}
	defer rc.Close()
	return s.mergeSnapshot(rc)
}

// mergeSnapshot copies a database snapshot next to the library's own and
// merges its metadata, then deletes the copy.
func (s *Server) mergeSnapshot(r io.Reader) error {
	tmp, err := os.CreateTemp(filepath.Dir(s.Importer.Paths.DBFile()), ".restore-*.db")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	limited := &io.LimitedReader{R: r, N: maxSnapshotBytes + 1}
	_, err = io.Copy(tmp, limited)
	tmp.Close()
	if err != nil {
		return err
	}
	if limited.N <= 0 {
		return errSnapshotTooLarge
	}
	sum, err := s.Store.RestoreMetadata(context.Background(), tmp.Name())
	if err != nil {
		return err
	}
	slog.Info("backup restore: metadata merged",
		slog.Int64("emails", sum.Emails), slog.Int64("categories", sum.Categories),
		slog.Int64("settings", sum.Settings))
	return nil
}
