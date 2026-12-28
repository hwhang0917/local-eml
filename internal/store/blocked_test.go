package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func blockedCount(t *testing.T, s *Store) int64 {
	t.Helper()
	n, err := s.CountBlockedEmails(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestWipeForgetsBlockedEmails(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	insert(t, s, "aa", "gone", "body")
	if _, err := s.DeleteEmailsBySHA(ctx, []string{"aa"}, true); err != nil {
		t.Fatal(err)
	}
	if n := blockedCount(t, s); n != 1 {
		t.Fatalf("blocked %d, want 1", n)
	}
	if _, err := s.WipeLibrary(ctx); err != nil {
		t.Fatal(err)
	}
	if n := blockedCount(t, s); n != 0 {
		t.Fatalf("a wipe left %d hashes behind", n)
	}
}

// A restore carries the list to a new computer, but never blocks mail that is
// in the library there.
func TestRestoreCarriesBlockedEmails(t *testing.T) {
	ctx := context.Background()
	src, dst := openTestStore(t), openTestStore(t)
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	insert(t, src, a, "a", "a")
	insert(t, src, b, "b", "b")
	if _, err := src.DeleteEmailsBySHA(ctx, []string{a, b}, true); err != nil {
		t.Fatal(err)
	}
	snap := filepath.Join(t.TempDir(), "snap.db")
	if err := src.SnapshotTo(ctx, snap); err != nil {
		t.Fatal(err)
	}
	insert(t, dst, b, "b", "b")
	if _, err := dst.RestoreMetadata(ctx, snap); err != nil {
		t.Fatal(err)
	}
	for sha, want := range map[string]bool{a: true, b: false} {
		if got, err := dst.EmailBlocked(ctx, sha); err != nil || got != want {
			t.Errorf("%s blocked = %v (%v), want %v", sha[:4], got, err, want)
		}
	}
}
