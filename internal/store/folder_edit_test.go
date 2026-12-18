package store

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func seedFolderEdit(t *testing.T) (*Store, map[string]int64) {
	t.Helper()
	ctx := context.Background()
	s := newTestStore(t)
	for _, sha := range []string{"star1", "star2", "inbox", "sub", "both", "imap"} {
		if _, err := s.InsertEmail(ctx, EmailRow{Email: Email{SHA256: sha, Subject: sha}}); err != nil {
			t.Fatal(err)
		}
	}
	ids := map[string]int64{
		"star":  fileIn(t, s, SourceZip, "takeout.zip", "Takeout/메일/별표", "star1"),
		"inbox": fileIn(t, s, SourceZip, "takeout.zip", "Takeout/메일/Inbox", "inbox"),
		"sub":   fileIn(t, s, SourceZip, "takeout.zip", "Takeout/메일/Inbox/Old", "sub"),
		"imap":  fileIn(t, s, SourceIMAP, "a@example.com", "INBOX", "imap"),
	}
	fileIn(t, s, SourceZip, "takeout.zip", "Takeout/메일/별표", "star2")
	fileIn(t, s, SourceZip, "takeout.zip", "Takeout/메일/Inbox", "both")
	fileIn(t, s, SourceIMAP, "a@example.com", "INBOX", "both")
	root, err := s.EnsureFolder(ctx, mustSource(t, s, SourceZip, "takeout.zip"), "")
	if err != nil {
		t.Fatal(err)
	}
	ids["root"] = root
	return s, ids
}

func TestFolderNameSearch(t *testing.T) {
	s, ids := seedFolderEdit(t)
	ctx := context.Background()
	for q, want := range map[string][]string{
		"folder:별표":                     {"star1", "star2"},
		"folder:INBOX":                  {"both", "imap", "inbox"}, // a role still wins.
		"folder:old":                    {"sub"},
		"folder:takeout/메일/inbox":       {"both", "inbox"},
		"folder:takeout.zip":            {"both", "inbox", "star1", "star2", "sub"},
		"-folder:별표 folder:takeout.zip": {"both", "inbox", "sub"},
		"folder:nope":                   nil,
		"folder:%":                      nil,
	} {
		if got := listSHAs(t, s, q); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", q, got, want)
		}
	}

	// A renamed folder is found by its new name, and still by its path.
	if err := s.RenameFolder(ctx, ids["star"], "Starred"); err != nil {
		t.Fatal(err)
	}
	if err := s.RenameFolder(ctx, ids["root"], "Gmail 2025"); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string][]string{
		"folder:starred":       {"star1", "star2"},
		`folder:"gmail 2025"`:  {"both", "inbox", "star1", "star2", "sub"},
		"folder:takeout/메일/별표": {"star1", "star2"},
		"folder:takeout.zip":   nil, // the old file name is replaced.
	} {
		if got := listSHAs(t, s, q); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", q, got, want)
		}
	}
}

func TestRenameFolderShowsEverywhere(t *testing.T) {
	s, ids := seedFolderEdit(t)
	ctx := context.Background()
	if err := s.RenameFolder(ctx, ids["root"], "  Gmail 2025  "); err != nil {
		t.Fatal(err)
	}
	if err := s.RenameFolder(ctx, ids["inbox"], "Received"); err != nil {
		t.Fatal(err)
	}
	tree, err := s.FolderTree(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var zip MailSource
	for _, m := range tree.Sources {
		if m.Kind == SourceZip {
			zip = m
		}
	}
	if zip.Label != "Gmail 2025" || zip.Name != "takeout.zip" {
		t.Fatalf("source: %+v", zip)
	}
	labels := map[string]string{}
	for _, f := range zip.Folders {
		labels[f.Path] = f.Label
	}
	if labels["Takeout/메일/Inbox"] != "Received" {
		t.Fatalf("folder labels: %v", labels)
	}

	got, err := s.EmailFolders(ctx, "sub")
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	if got[0].SourceName != "Gmail 2025" || got[0].Path != "Takeout/메일/Received/Old" {
		t.Fatalf("email folders: %+v", got[0])
	}

	// A re-import renames the source; the label stays.
	if _, err := s.EnsureMailSource(ctx, SourceZip, "takeout.zip", "takeout (1).zip"); err != nil {
		t.Fatal(err)
	}
	tree, _ = s.FolderTree(ctx)
	for _, m := range tree.Sources {
		if m.Kind == SourceZip && m.Label != "Gmail 2025" {
			t.Fatalf("label lost on re-import: %+v", m)
		}
	}

	// Empty goes back to the original.
	if err := s.RenameFolder(ctx, ids["root"], ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.EmailFolders(ctx, "sub"); got[0].SourceName != "takeout (1).zip" {
		t.Fatalf("after reset: %+v", got[0])
	}
	if err := s.RenameFolder(ctx, 9999, "x"); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}

func TestFolderSHAs(t *testing.T) {
	s, ids := seedFolderEdit(t)
	ctx := context.Background()
	got, err := s.FolderSHAs(ctx, ids["inbox"])
	slices.Sort(got)
	if err != nil || !slices.Equal(got, []string{"both", "inbox"}) {
		t.Fatalf("inbox: %v %v", got, err)
	}
	got, _ = s.FolderSHAs(ctx, ids["root"])
	if len(got) != 5 {
		t.Fatalf("root: %v", got)
	}
	if _, err := s.FolderSHAs(ctx, 9999); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("unknown: %v", err)
	}
}

func TestDeleteFolder(t *testing.T) {
	s, ids := seedFolderEdit(t)
	ctx := context.Background()

	// A saved account with background sync on would download the mail
	// again, so its folders stay until sync is off.
	port := 993
	acct, err := s.UpsertIMAPProfile(ctx, IMAPProfile{Name: "A", Host: "Example.com", Port: &port, Username: "a", SyncEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteFolder(ctx, ids["imap"]); !errors.Is(err, ErrFolderIsAccount) {
		t.Fatalf("imap: %v", err)
	}
	t.Cleanup(func() {
		acct.SyncEnabled = false
		if _, err := s.UpsertIMAPProfile(ctx, acct); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DeleteFolder(ctx, ids["imap"]); err != nil {
			t.Fatalf("imap with sync off: %v", err)
		}
	})

	// Inbox takes its subfolder along. "both" is also in the IMAP inbox, so
	// it only leaves the zip.
	res, err := s.DeleteFolder(ctx, ids["inbox"])
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(res.Deleted)
	if !slices.Equal(res.Deleted, []string{"inbox", "sub"}) || res.Kept != 1 || res.Folders != 2 {
		t.Fatalf("inbox delete: %+v", res)
	}
	if got := listSHAs(t, s, ""); !slices.Equal(got, []string{"both", "imap", "star1", "star2"}) {
		t.Fatalf("left: %v", got)
	}
	if got := listSHAs(t, s, "folder:none"); got != nil {
		t.Fatalf("both should stay filed in IMAP, unsorted: %v", got)
	}

	// The whole file goes, source and all.
	res, err = s.DeleteFolder(ctx, ids["root"])
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Deleted) != 2 || res.Kept != 0 {
		t.Fatalf("root delete: %+v", res)
	}
	tree, _ := s.FolderTree(ctx)
	if len(tree.Sources) != 1 || tree.Sources[0].Kind != SourceIMAP {
		t.Fatalf("sources left: %+v", tree.Sources)
	}
	if _, err := s.DeleteFolder(ctx, ids["root"]); !errors.Is(err, ErrFolderNotFound) {
		t.Fatalf("again: %v", err)
	}
}
