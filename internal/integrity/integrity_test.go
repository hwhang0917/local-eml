package integrity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/hwhang0917/local-eml/internal/store"
)

func put(t *testing.T, dir, body string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(body))
	sha := hex.EncodeToString(sum[:])
	if err := os.WriteFile(filepath.Join(dir, sha+".eml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return sha
}

func TestVerifySortsEveryMessage(t *testing.T) {
	dir := t.TempDir()
	blobFor := func(sha string) string { return filepath.Join(dir, sha+".eml") }

	var rows []store.IntegrityRow
	for _, b := range []string{"one", "two", "three", "four"} {
		rows = append(rows, store.IntegrityRow{SHA256: put(t, dir, b), Subject: b})
	}
	// "two" is edited by one byte, "three" deleted.
	if err := os.WriteFile(blobFor(rows[1].SHA256), []byte("twO"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(blobFor(rows[2].SHA256)); err != nil {
		t.Fatal(err)
	}

	calls := 0
	rep := Verify(context.Background(), rows, blobFor, func(int) { calls++ })
	if rep.Total != 4 || rep.Unchanged != 2 || rep.Changed != 1 || rep.Missing != 1 || rep.Unreadable != 0 {
		t.Fatalf("report = %+v", rep)
	}
	if rep.OK() {
		t.Error("OK() = true with a changed and a missing message")
	}
	if calls != 4 {
		t.Errorf("progress called %d times, want 4", calls)
	}
	byStatus := map[string]Problem{}
	for _, p := range rep.Problems {
		byStatus[p.Status] = p
	}
	sum := sha256.Sum256([]byte("twO"))
	if p := byStatus[Changed]; p.Subject != "two" || p.Actual != hex.EncodeToString(sum[:]) {
		t.Errorf("changed problem = %+v", p)
	}
	if p := byStatus[Missing]; p.Subject != "three" {
		t.Errorf("missing problem = %+v", p)
	}
}

func TestVerifyCleanLibrary(t *testing.T) {
	dir := t.TempDir()
	rows := []store.IntegrityRow{{SHA256: put(t, dir, "a")}, {SHA256: put(t, dir, "b")}}
	rep := Verify(context.Background(), rows, func(sha string) string { return filepath.Join(dir, sha+".eml") }, nil)
	if !rep.OK() || rep.Unchanged != 2 || len(rep.Problems) != 0 {
		t.Errorf("report = %+v", rep)
	}
}

func TestVerifyCancelled(t *testing.T) {
	dir := t.TempDir()
	rows := []store.IntegrityRow{{SHA256: put(t, dir, "a")}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rep := Verify(ctx, rows, func(sha string) string { return filepath.Join(dir, sha+".eml") }, nil)
	// A cancelled context may still let the first message through; either
	// way the report must not claim a full check it didn't make.
	if rep.Unchanged+rep.Changed+rep.Missing+rep.Unreadable == rep.Total && rep.Cancelled {
		t.Errorf("cancelled report counts every message: %+v", rep)
	}
}
