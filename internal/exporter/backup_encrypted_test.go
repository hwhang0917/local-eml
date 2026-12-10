package exporter

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/hwhang0917/local-eml/internal/backupcrypt"
	"github.com/hwhang0917/local-eml/internal/store"
)

func TestBackupToFolderEncrypted(t *testing.T) {
	rows := []store.EmailRow{entry("aa", "a.eml"), entry("bb", "b.eml")}
	exp, _, _ := newExporterFixture(t, rows)
	dir := filepath.Join(t.TempDir(), "Encrypted")
	ctx := context.Background()
	k, err := backupcrypt.NewKey("a long enough passphrase")
	if err != nil {
		t.Fatal(err)
	}
	enc := &BackupEncryption{Recipient: k.Recipient, Wrapped: k.Wrapped}

	res, err := exp.BackupToFolder(ctx, dir, enc)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 2 {
		t.Fatalf("first run %+v", res)
	}
	id, _ := backupcrypt.ParseRecoveryKey(k.RecoveryKey)
	for _, r := range rows {
		p := filepath.Join(dir, BackupEmailsDir, r.SHA256+".eml.age")
		rc, err := backupcrypt.Open(p, id)
		if err != nil {
			t.Fatalf("%s: %v", r.SHA256, err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		if string(b) != "dummy" {
			t.Errorf("decrypted %q", b)
		}
		if _, err := os.Stat(filepath.Join(dir, BackupEmailsDir, r.SHA256+".eml")); err == nil {
			t.Error("a plaintext copy reached the backup")
		}
	}
	if _, err := os.Stat(filepath.Join(dir, DBObjectName)); err == nil {
		t.Error("a plaintext database reached the backup")
	}
	if _, err := backupcrypt.Open(filepath.Join(dir, DBObjectName+".age"), id); err != nil {
		t.Errorf("db snapshot: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, backupcrypt.KeyFile)); string(b) != string(k.Wrapped) {
		t.Error("key.age not written")
	}
	// No plaintext snapshot left next to the library either.
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(exp.Paths.DBFile()), ".backup-snapshot-*")); len(left) > 0 {
		t.Errorf("snapshot left behind: %v", left)
	}

	res, err = exp.BackupToFolder(ctx, dir, enc)
	if err != nil || res.Added != 0 {
		t.Fatalf("second run %+v %v, want nothing added", res, err)
	}

	// The two kinds never mix, and another key is refused.
	if _, err := exp.BackupToFolder(ctx, dir, nil); !errors.Is(err, ErrBackupFolderEncrypted) {
		t.Errorf("plain into encrypted: %v", err)
	}
	other, _ := backupcrypt.NewKey("another long passphrase")
	if _, err := exp.BackupToFolder(ctx, dir, &BackupEncryption{Recipient: other.Recipient, Wrapped: other.Wrapped}); !errors.Is(err, ErrBackupFolderOtherKey) {
		t.Errorf("other key: %v", err)
	}
	plain := filepath.Join(t.TempDir(), "Plain")
	if _, err := exp.BackupToFolder(ctx, plain, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := exp.BackupToFolder(ctx, plain, enc); !errors.Is(err, ErrBackupFolderPlain) {
		t.Errorf("encrypted into plain: %v", err)
	}
}
