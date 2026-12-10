package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hwhang0917/local-eml/internal/backupcrypt"
	"github.com/hwhang0917/local-eml/internal/exporter"
	"github.com/hwhang0917/local-eml/internal/importer"
)

const backupPass = "a passphrase long enough"

func waitBackup(t *testing.T, s *Server) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for s.backup.isRunning() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
}

func TestEncryptedBackupAndRestore(t *testing.T) {
	ctx := context.Background()
	src, p := newDriftServer(t)
	src.Exporter = &exporter.Exporter{Store: src.Store, Paths: p}
	res, err := src.Importer.ImportReader(ctx, strings.NewReader(driftEML), "a.eml")
	if err != nil {
		t.Fatal(err)
	}
	sha := res.SHA256
	if err := src.Store.SetEmailStarred(ctx, sha, true); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(t.TempDir(), "Backup")
	if rec := doJSON(t, src, http.MethodPut, "/api/backup", `{"dir":`+jsonString(dir)+`,"every":"daily"}`); rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, src, http.MethodPost, "/api/backup/encryption", `{"passphrase":"short"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("short passphrase: %d", rec.Code)
	}
	rec := doJSON(t, src, http.MethodPost, "/api/backup/encryption", `{"passphrase":"`+backupPass+`"}`)
	var on struct{ RecoveryKey, Recipient string }
	_ = json.Unmarshal(rec.Body.Bytes(), &struct {
		RecoveryKey *string `json:"recovery_key"`
		Recipient   *string `json:"recipient"`
	}{&on.RecoveryKey, &on.Recipient})
	if rec.Code != http.StatusOK || !strings.HasPrefix(on.RecoveryKey, "AGE-SECRET-KEY-1") {
		t.Fatalf("enable: %d %s", rec.Code, rec.Body)
	}
	// The library keeps the public key only.
	if raw, _ := src.Store.GetSetting(ctx, BackupKeySettingKey); strings.Contains(raw, "AGE-SECRET-KEY") {
		t.Fatal("private key stored in the library")
	}
	// Turning it on again opens the folder's key.age, and shows no new key.
	if rec := doJSON(t, src, http.MethodPost, "/api/backup/encryption", `{"passphrase":"wrong but long enough"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("wrong passphrase: %d %s", rec.Code, rec.Body)
	}
	rec = doJSON(t, src, http.MethodPost, "/api/backup/encryption", `{"passphrase":"`+backupPass+`"}`)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "AGE-SECRET-KEY") {
		t.Fatalf("re-enable: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, src, http.MethodGet, "/api/backup", ""); !strings.Contains(rec.Body.String(), `"encrypted":true`) {
		t.Fatalf("state: %s", rec.Body)
	}
	if rec := doJSON(t, src, http.MethodPost, "/api/backup/run", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("run: %d", rec.Code)
	}
	waitBackup(t, src)
	if rec := doJSON(t, src, http.MethodGet, "/api/backup", ""); !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("after run: %s", rec.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, exporter.BackupEmailsDir, sha+".eml"+backupcrypt.Suffix)); err != nil {
		t.Fatal(err)
	}

	// A new computer: restore with the passphrase.
	dst, dp := newDriftServer(t)
	dst.Hub, dst.Canceller = importer.NewHub(), importer.NewCanceller()
	_ = dp
	if rec := doJSON(t, dst, http.MethodPost, "/api/restore/folder/inspect", `{"dir":`+jsonString(dir)+`}`); !strings.Contains(rec.Body.String(), `"kind":"encrypted","messages":1`) {
		t.Fatalf("inspect: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, dst, http.MethodPost, "/api/restore/encrypted",
		`{"dir":`+jsonString(dir)+`,"passphrase":"wrong but long enough"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("restore wrong passphrase: %d", rec.Code)
	}
	if rec := doJSON(t, dst, http.MethodPost, "/api/restore/encrypted",
		`{"dir":`+jsonString(dir)+`,"recovery_key":"AGE-SECRET-KEY-1QQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQ"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("restore with a bad recovery key: %d", rec.Code)
	}
	rec = doJSON(t, dst, http.MethodPost, "/api/restore/encrypted", `{"dir":`+jsonString(dir)+`,"passphrase":"`+backupPass+`"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if e, err := dst.Store.GetEmailBySHA(ctx, sha); err == nil && e.Starred {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("restored library lacks the starred message")
}

func TestPlainBackupFolderRestore(t *testing.T) {
	ctx := context.Background()
	src, p := newDriftServer(t)
	src.Exporter = &exporter.Exporter{Store: src.Store, Paths: p}
	res, err := src.Importer.ImportReader(ctx, strings.NewReader(driftEML), "a.eml")
	if err != nil {
		t.Fatal(err)
	}
	sha := res.SHA256
	if err := src.Store.SetEmailStarred(ctx, sha, true); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "Backup")
	if rec := doJSON(t, src, http.MethodPut, "/api/backup", `{"dir":`+jsonString(dir)+`,"every":"off"}`); rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, src, http.MethodPost, "/api/backup/run", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("run: %d", rec.Code)
	}
	waitBackup(t, src)

	dst, _ := newDriftServer(t)
	dst.Hub, dst.Canceller = importer.NewHub(), importer.NewCanceller()
	for _, c := range []struct{ dir, want string }{
		{dir, `"kind":"plain","messages":1`},
		{t.TempDir(), `"kind":"none"`},
		{filepath.Join(dir, "nope"), `"kind":"missing"`},
	} {
		rec := doJSON(t, dst, http.MethodPost, "/api/restore/folder/inspect", `{"dir":`+jsonString(c.dir)+`}`)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), c.want) {
			t.Fatalf("inspect %s: %d %s, want %s", c.dir, rec.Code, rec.Body, c.want)
		}
	}
	if rec := doJSON(t, dst, http.MethodPost, "/api/restore/folder", `{"dir":"relative/path"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("relative dir: %d", rec.Code)
	}
	if rec := doJSON(t, dst, http.MethodPost, "/api/restore/folder", `{"dir":`+jsonString(t.TempDir())+`}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty dir: %d", rec.Code)
	}
	rec := doJSON(t, dst, http.MethodPost, "/api/restore/folder", `{"dir":`+jsonString(dir)+`}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if e, err := dst.Store.GetEmailBySHA(ctx, sha); err == nil && e.Starred {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("restored library lacks the starred message")
}
