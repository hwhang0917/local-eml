package store

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

// fileIn files sha in kind/key's folder path, creating both.
func fileIn(t *testing.T, s *Store, kind, key, path, sha string) int64 {
	t.Helper()
	ctx := context.Background()
	src, err := s.EnsureMailSource(ctx, kind, key, key)
	if err != nil {
		t.Fatal(err)
	}
	fid, err := s.EnsureFolder(ctx, src, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.LinkEmailFolder(ctx, sha, fid); err != nil {
		t.Fatal(err)
	}
	return fid
}

func listSHAs(t *testing.T, s *Store, q string) []string {
	t.Helper()
	got, _, err := s.ListEmails(context.Background(), ListOptions{Query: q, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range got {
		out = append(out, e.SHA256)
	}
	slices.Sort(out)
	return out
}

func TestFolderSearchAndTree(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	for _, sha := range []string{"in", "proj", "sent", "pst", "old"} {
		if _, err := s.InsertEmail(ctx, EmailRow{Email: Email{SHA256: sha, Subject: sha}}); err != nil {
			t.Fatal(err)
		}
	}
	inbox := fileIn(t, s, SourceIMAP, "a@example.com", "INBOX", "in")
	fileIn(t, s, SourceIMAP, "a@example.com", "INBOX/Projects", "proj")
	fileIn(t, s, SourceIMAP, "a@example.com", "Sent", "sent")
	fileIn(t, s, SourcePST, "backup.pst", "보낸 편지함", "pst")
	// "in" is also in the PST: one message, two folders.
	fileIn(t, s, SourcePST, "backup.pst", "Inbox", "in")
	root, err := s.EnsureFolder(ctx, mustSource(t, s, SourceIMAP, "a@example.com"), "")
	if err != nil {
		t.Fatal(err)
	}

	for q, want := range map[string][]string{
		"folder:" + itoa(inbox): {"in"}, // its own mail, not its subfolders'.
		"folder:" + itoa(root):  {"in", "proj", "sent"},
		"folder:inbox":          {"in"},
		"folder:sent":           {"pst", "sent"},
		"folder:none":           {"old"},
		"-folder:none":          {"in", "proj", "pst", "sent"},
		"folder:999":            nil,
		"folder:bogus":          nil,
	} {
		if got := listSHAs(t, s, q); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", q, got, want)
		}
	}

	tree, err := s.FolderTree(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Unsorted != 1 || tree.UnsortedUnread != 1 || len(tree.Sources) != 2 {
		t.Fatalf("tree %+v", tree)
	}
	var paths []string
	for _, f := range tree.Sources[0].Folders {
		paths = append(paths, f.Path)
	}
	if !slices.Equal(paths, []string{"", "INBOX", "INBOX/Projects", "Sent"}) {
		t.Fatalf("imap folders %v", paths)
	}
	if f := tree.Sources[0].Folders[1]; f.Role != RoleInbox || f.Total != 1 {
		t.Fatalf("INBOX %+v", f)
	}

	// Quarantined mail leaves the counts, as it leaves the library.
	if err := s.SetEmailFlag(ctx, "old", "spam"); err != nil {
		t.Fatal(err)
	}
	if tree, _ = s.FolderTree(ctx); tree.Unsorted != 0 {
		t.Fatalf("unsorted counts spam: %+v", tree)
	}

	// Deleting a message unfiles it; wiping the library forgets the sources.
	if err := s.DeleteEmailBySHA(ctx, "proj"); err != nil {
		t.Fatal(err)
	}
	if got := listSHAs(t, s, "folder:"+itoa(root)); !slices.Equal(got, []string{"in", "sent"}) {
		t.Fatalf("after delete %v", got)
	}
	if _, err := s.WipeLibrary(ctx); err != nil {
		t.Fatal(err)
	}
	if tree, _ = s.FolderTree(ctx); len(tree.Sources) != 0 {
		t.Fatalf("after wipe %+v", tree)
	}
}

func mustSource(t *testing.T, s *Store, kind, key string) int64 {
	t.Helper()
	id, err := s.EnsureMailSource(context.Background(), kind, key, "")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestEnsureMailSourceKeepsIdentityAndName(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	a, _ := s.EnsureMailSource(ctx, SourcePST, "x.pst", "X.pst")
	b, _ := s.EnsureMailSource(ctx, SourcePST, "x.pst", "")
	c, _ := s.EnsureMailSource(ctx, SourceMbox, "x.pst", "x.pst")
	if a != b || a == c {
		t.Fatalf("ids %d %d %d", a, b, c)
	}
	tree, _ := s.FolderTree(ctx)
	if tree.Sources[0].Name != "X.pst" {
		t.Fatalf("empty name replaced the stored one: %+v", tree.Sources[0])
	}
	// Parents are created with the folder, so the tree has no gaps.
	if _, err := s.EnsureFolder(ctx, a, "/Archive//2019/ "); err != nil {
		t.Fatal(err)
	}
	tree, _ = s.FolderTree(ctx)
	var paths []string
	for _, f := range tree.Sources[0].Folders {
		paths = append(paths, f.Path)
	}
	if !slices.Equal(paths, []string{"", "Archive", "Archive/2019"}) {
		t.Fatalf("paths %v", paths)
	}
}

func TestFolderRole(t *testing.T) {
	for path, want := range map[string]string{
		"INBOX": RoleInbox, "[Gmail]/Sent Mail": RoleSent, "받은편지함": RoleInbox,
		"Inbox/Projects": "", "Archive": "", "": "",
	} {
		if got := FolderRole(path); got != want {
			t.Errorf("FolderRole(%q) = %q, want %q", path, got, want)
		}
	}
}

// a@ sends to b@: two different files of one email. Each copy is in its own
// account's folder, each points at the other, and merging the duplicates
// keeps a message filed in both.
func TestCopiesAcrossAccountsAndMerge(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	day := time.Date(2026, 11, 18, 10, 2, 0, 0, time.UTC)
	for _, sha := range []string{"a-sent", "b-inbox"} {
		if _, err := s.InsertEmail(ctx, EmailRow{Email: Email{SHA256: sha, MessageID: "<k@example.com>", SentAt: day}}); err != nil {
			t.Fatal(err)
		}
	}
	sent := fileIn(t, s, SourceIMAP, "a@example.com", "Sent", "a-sent")
	inbox := fileIn(t, s, SourceIMAP, "b@example.com", "INBOX", "b-inbox")

	copies, err := s.OtherCopies(ctx, "a-sent")
	if err != nil {
		t.Fatal(err)
	}
	if len(copies) != 1 || copies[0].SHA256 != "b-inbox" || len(copies[0].Folders) != 1 ||
		copies[0].Folders[0].FolderID != inbox {
		t.Fatalf("copies %+v", copies)
	}

	groups, _ := s.AllDuplicateGroups(ctx)
	removed, err := s.MergeDuplicates(ctx, []MergeRequest{{Group: groups[0], Keep: "a-sent"}})
	if err != nil || len(removed) != 1 {
		t.Fatalf("merge %v %v", removed, err)
	}
	fs, _ := s.EmailFolders(ctx, "a-sent")
	var ids []int64
	for _, f := range fs {
		ids = append(ids, f.FolderID)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []int64{sent, inbox}) {
		t.Fatalf("kept copy in %v, want both folders", fs)
	}
}

func TestRestoreCarriesFolders(t *testing.T) {
	ctx := context.Background()
	src := openTestStore(t)
	dst := openTestStore(t)
	for _, st := range []*Store{dst, src} {
		// Different insert order, so row ids differ between the two.
		for _, sha := range []string{"x", "y"} {
			if st == src {
				sha = map[string]string{"x": "y", "y": "x"}[sha]
			}
			if _, err := st.InsertEmail(ctx, EmailRow{Email: Email{SHA256: sha}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	fileIn(t, src, SourcePST, "b.pst", "Inbox/Deep", "x")
	snap := filepath.Join(t.TempDir(), "snap.db")
	if err := src.SnapshotTo(ctx, snap); err != nil {
		t.Fatal(err)
	}
	sum, err := dst.RestoreMetadata(ctx, snap)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Folders == 0 {
		t.Fatalf("summary %+v", sum)
	}
	fs, _ := dst.EmailFolders(ctx, "x")
	if len(fs) != 1 || fs[0].Path != "Inbox/Deep" || fs[0].SourceName != "b.pst" {
		t.Fatalf("restored %+v", fs)
	}
	if fs, _ := dst.EmailFolders(ctx, "y"); len(fs) != 0 {
		t.Fatalf("y filed %+v", fs)
	}
}
