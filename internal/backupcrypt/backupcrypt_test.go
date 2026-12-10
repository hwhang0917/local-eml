package backupcrypt

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pass = "correct horse battery staple"

func TestKeyRoundTrip(t *testing.T) {
	k, err := NewKey(pass)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(k.Recipient, "age1") || !strings.HasPrefix(k.RecoveryKey, "AGE-SECRET-KEY-1") {
		t.Fatalf("key = %+v", k)
	}
	if strings.Contains(string(k.Wrapped), k.RecoveryKey) {
		t.Fatal("key.age holds the secret in the clear")
	}
	id, err := Unwrap(k.Wrapped, pass)
	if err != nil {
		t.Fatal(err)
	}
	if !Matches(id, k.Recipient) {
		t.Fatal("unwrapped key does not match the recipient")
	}
	if _, err := Unwrap(k.Wrapped, "not the passphrase at all"); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("wrong passphrase: %v", err)
	}
	rid, err := ParseRecoveryKey("  " + k.RecoveryKey + "\n")
	if err != nil || !Matches(rid, k.Recipient) {
		t.Fatalf("recovery key: %v", err)
	}
	if _, err := ParseRecoveryKey("hello"); !errors.Is(err, ErrBadRecoveryKey) {
		t.Fatalf("bad recovery key: %v", err)
	}
	if _, err := NewKey("short"); !errors.Is(err, ErrShortPassphrase) {
		t.Fatalf("short passphrase: %v", err)
	}
}

func TestEncryptFileAndOpen(t *testing.T) {
	k, err := NewKey(pass)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := ParseRecipient(k.Recipient)
	dir := t.TempDir()
	src := filepath.Join(dir, "a.eml")
	body := "Subject: hi\r\n\r\nsecret body\r\n"
	if err := os.WriteFile(src, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "a.eml.age")
	if err := EncryptFile(src, dst, r); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(dst)
	if strings.Contains(string(raw), "secret body") {
		t.Fatal("ciphertext holds the plaintext")
	}
	id, _ := ParseRecoveryKey(k.RecoveryKey)
	rc, err := Open(dst, id)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if string(got) != body {
		t.Fatalf("got %q", got)
	}
	other, _ := NewKey(pass)
	oid, _ := ParseRecoveryKey(other.RecoveryKey)
	if _, err := Open(dst, oid); err == nil {
		t.Fatal("opened with another key")
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 2 {
		t.Fatalf("temp file left behind: %d entries", len(ents))
	}
}
