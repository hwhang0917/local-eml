package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	dsn := "file:" + filepath.Join(dir, "test.db") + "?_pragma=journal_mode(WAL)"
	s, err := Open(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func ptrInt(v int) *int       { return &v }
func ptrStr(v string) *string { return &v }

func TestIMAPProfiles_UpsertCreatesAndList(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	p, err := s.UpsertIMAPProfile(ctx, IMAPProfile{
		Name: "Work", Host: "imap.example.com", Port: ptrInt(993),
		Username: "user@example.com", Folders: []string{"INBOX", "Sent"},
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if p.ID == 0 || p.CreatedAt == 0 || p.UpdatedAt == 0 {
		t.Fatalf("expected id and timestamps set, got %+v", p)
	}

	list, err := s.ListIMAPProfiles(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 || list[0].Name != "Work" || list[0].Host != "imap.example.com" {
		t.Fatalf("unexpected list: %+v", list)
	}
	if list[0].Port == nil || *list[0].Port != 993 {
		t.Fatalf("port not round-tripped: %+v", list[0].Port)
	}
	if len(list[0].Folders) != 2 || list[0].Folders[0] != "INBOX" || list[0].Folders[1] != "Sent" {
		t.Fatalf("folders not round-tripped: %+v", list[0].Folders)
	}
}

func TestIMAPProfiles_UpsertUpdatesByName(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	first, err := s.UpsertIMAPProfile(ctx, IMAPProfile{
		Name: "Work", Host: "old.example.com", Username: "u",
	})
	if err != nil {
		t.Fatal(err)
	}

	updated, err := s.UpsertIMAPProfile(ctx, IMAPProfile{
		Name: "Work", Host: "new.example.com", Username: "u2", Folders: []string{"Archive"},
	})
	if err != nil {
		t.Fatalf("upsert update: %v", err)
	}
	if updated.ID != first.ID {
		t.Fatalf("id changed: was %d now %d", first.ID, updated.ID)
	}
	if updated.CreatedAt != first.CreatedAt {
		t.Fatalf("created_at changed: was %d now %d", first.CreatedAt, updated.CreatedAt)
	}
	if updated.UpdatedAt < first.UpdatedAt {
		t.Fatalf("updated_at regressed")
	}
	if updated.Host != "new.example.com" || updated.Username != "u2" {
		t.Fatalf("update fields not applied: %+v", updated)
	}

	list, _ := s.ListIMAPProfiles(ctx)
	if len(list) != 1 {
		t.Fatalf("expected 1 row after update, got %d", len(list))
	}
}

func TestIMAPProfiles_Delete(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	p, _ := s.UpsertIMAPProfile(ctx, IMAPProfile{Name: "X", Host: "h", Username: "u"})
	if err := s.DeleteIMAPProfile(ctx, p.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := s.DeleteIMAPProfile(ctx, p.ID); !errors.Is(err, ErrIMAPProfileNotFound) {
		t.Fatalf("expected ErrIMAPProfileNotFound, got %v", err)
	}
	list, _ := s.ListIMAPProfiles(ctx)
	if len(list) != 0 {
		t.Fatalf("expected empty list, got %d", len(list))
	}
}

func TestIMAPProfiles_NullablePortAndFolder(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	_, err := s.UpsertIMAPProfile(ctx, IMAPProfile{Name: "Y", Host: "h", Username: "u"})
	if err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListIMAPProfiles(ctx)
	if list[0].Port != nil {
		t.Fatalf("expected nil port, got %v", list[0].Port)
	}
	if len(list[0].Folders) != 0 {
		t.Fatalf("expected no folders, got %v", list[0].Folders)
	}
}

// The sync cursor is stored as integers and read back as *uint32; a value
// above MaxInt32 must survive the round trip.
func TestIMAPProfiles_SyncStateRoundTrip(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	p, err := s.UpsertIMAPProfile(ctx, IMAPProfile{
		Name: "Sync", Host: "imap.example.com", Username: "u", SyncEnabled: true,
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if err := s.UpdateIMAPProfileSyncState(ctx, p.ID, map[string]FolderCursor{
		"INBOX": {UIDValidity: 4_000_000_000, LastUID: 42},
	}, 1_699_999_999); err != nil {
		t.Fatalf("sync state: %v", err)
	}
	// A later run that read only Sent keeps INBOX's cursor.
	if err := s.UpdateIMAPProfileSyncState(ctx, p.ID, map[string]FolderCursor{
		"Sent": {UIDValidity: 5, LastUID: 9},
	}, 1_700_000_000); err != nil {
		t.Fatalf("sync state: %v", err)
	}
	got, err := s.GetIMAPProfile(ctx, p.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !got.SyncEnabled {
		t.Errorf("sync_enabled lost")
	}
	if c := got.Cursors["INBOX"]; c.UIDValidity != 4_000_000_000 || c.LastUID != 42 {
		t.Errorf("INBOX cursor = %+v, want {4000000000 42}", c)
	}
	if c := got.Cursors["Sent"]; c.UIDValidity != 5 || c.LastUID != 9 {
		t.Errorf("Sent cursor = %+v, want {5 9}", c)
	}
	if got.LastSyncedAt == nil || *got.LastSyncedAt != 1_700_000_000 {
		t.Errorf("last_synced_at = %v, want 1700000000", got.LastSyncedAt)
	}
}

func TestIMAPProfiles_KnownFolders(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	p, err := s.UpsertIMAPProfile(ctx, IMAPProfile{Name: "K", Host: "h", Username: "u"})
	if err != nil {
		t.Fatal(err)
	}
	want := []IMAPFolder{{Name: "INBOX"}, {Name: "Trash", Delim: "/", Special: "trash"}}
	if err := s.SetIMAPKnownFolders(ctx, p.ID, want, 123); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetIMAPProfile(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.KnownFolders) != 2 || got.KnownFolders[1] != want[1] {
		t.Errorf("known folders = %+v", got.KnownFolders)
	}
	if got.FoldersScannedAt == nil || *got.FoldersScannedAt != 123 {
		t.Errorf("scanned at = %v", got.FoldersScannedAt)
	}
	// Saving the profile again leaves the scan alone.
	if _, err := s.UpsertIMAPProfile(ctx, IMAPProfile{Name: "K", Host: "h", Username: "u", Folders: []string{"Trash"}}); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetIMAPProfile(ctx, p.ID)
	if len(got.KnownFolders) != 2 {
		t.Errorf("upsert dropped the folder list: %+v", got.KnownFolders)
	}
}

// A profile saved by an older build has one folder in the folder column and
// one cursor on the profile; after the migration it reads as that folder,
// with the cursor moved onto it.
func TestIMAPProfiles_MigratesLegacyCursor(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	if _, err := s.DB.ExecContext(ctx, `
		INSERT INTO imap_profiles (name, host, username, folder, sync_enabled, uid_validity, last_uid, created_at, updated_at)
		VALUES ('old', 'h', 'u', 'Archive', 1, 77, 500, 1, 1),
		       ('noFolder', 'h', 'u2', NULL, 1, 8, 9, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	if err := s.migrateIMAPFolders(ctx); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListIMAPProfiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]IMAPProfile{}
	for _, p := range list {
		byName[p.Name] = p
	}
	old := byName["old"]
	if len(old.Folders) != 1 || old.Folders[0] != "Archive" {
		t.Errorf("folders = %v, want [Archive]", old.Folders)
	}
	if c := old.Cursors["Archive"]; c.UIDValidity != 77 || c.LastUID != 500 {
		t.Errorf("Archive cursor = %+v", old.Cursors)
	}
	nf := byName["noFolder"]
	if len(nf.Folders) != 0 {
		t.Errorf("folders = %v, want none (INBOX)", nf.Folders)
	}
	if c := nf.Cursors["INBOX"]; c.UIDValidity != 8 || c.LastUID != 9 {
		t.Errorf("INBOX cursor = %+v", nf.Cursors)
	}
}
