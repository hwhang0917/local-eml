package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestCreateAndDeleteCustomCategory(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	mustEmail(t, s, "a", "one")
	mustEmail(t, s, "b", "two")

	c, err := s.CreateCategory(ctx, "#14b8a6", "Clients")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if c.Position < len(CategoryColors) {
		t.Errorf("position = %d, want after the palette", c.Position)
	}
	list, _ := s.ListCategories(ctx)
	if last := list[len(list)-1]; last.ID != c.ID || last.Name != "Clients" {
		t.Errorf("new category not listed last: %+v", last)
	}

	if _, err := s.CreateCategory(ctx, "#14b8a6", "Again"); !errors.Is(err, ErrCategoryColorTaken) {
		t.Errorf("duplicate colour: err = %v, want ErrCategoryColorTaken", err)
	}
	if _, err := s.CreateCategory(ctx, "#000000", ""); !errors.Is(err, ErrCategoryNameRequired) {
		t.Errorf("empty name: err = %v, want ErrCategoryNameRequired", err)
	}
	if _, err := s.RenameCategory(ctx, c.ID, ""); !errors.Is(err, ErrCategoryNameRequired) {
		t.Errorf("clear custom name: err = %v, want ErrCategoryNameRequired", err)
	}

	n, _, err := s.SetEmailsCategory(ctx, []string{"a", "b", "missing"}, &c.ID)
	if err != nil || n != 2 {
		t.Fatalf("bulk set = %d, %v; want 2", n, err)
	}

	cleared, err := s.DeleteCategory(ctx, c.ID)
	if err != nil || cleared != 2 {
		t.Fatalf("delete = %d, %v; want 2 cleared", cleared, err)
	}
	e, _ := s.GetEmailBySHA(ctx, "a")
	if e.CategoryID != nil {
		t.Errorf("email still points at deleted category %d", *e.CategoryID)
	}
	if _, err := s.DeleteCategory(ctx, list[0].ID); !errors.Is(err, ErrCategoryBuiltin) {
		t.Errorf("delete built-in: err = %v, want ErrCategoryBuiltin", err)
	}
}

func TestSetEmailsCategoryClearsAndRejectsUnknown(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	mustEmail(t, s, "a", "one")
	list, _ := s.ListCategories(ctx)

	if _, _, err := s.SetEmailsCategory(ctx, []string{"a"}, &list[1].ID); err != nil {
		t.Fatal(err)
	}
	bogus := int64(9999)
	if _, _, err := s.SetEmailsCategory(ctx, []string{"a"}, &bogus); !errors.Is(err, ErrCategoryNotFound) {
		t.Errorf("unknown id: err = %v, want ErrCategoryNotFound", err)
	}
	if n, _, err := s.SetEmailsCategory(ctx, []string{"a"}, nil); err != nil || n != 1 {
		t.Fatalf("clear = %d, %v", n, err)
	}
	e, _ := s.GetEmailBySHA(ctx, "a")
	if e.CategoryID != nil {
		t.Error("category not cleared")
	}
}

func TestCategoryLimit(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	for i := len(CategoryColors); i < MaxCategories; i++ {
		if _, err := s.CreateCategory(ctx, "#0000"+string(rune('a'+i/16))+string("0123456789abcdef"[i%16]), "x"); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	if _, err := s.CreateCategory(ctx, "#ffffff", "one too many"); !errors.Is(err, ErrCategoryLimit) {
		t.Errorf("err = %v, want ErrCategoryLimit", err)
	}
}

func TestNormalizeCustomColor(t *testing.T) {
	for in, want := range map[string]bool{
		"#14B8A6": true, " #abcdef ": true, "red": false, "#fff": false, "#gggggg": false, "14b8a6": false,
	} {
		if _, ok := NormalizeCustomColor(in); ok != want {
			t.Errorf("NormalizeCustomColor(%q) ok = %v, want %v", in, ok, want)
		}
	}
}

// A custom category exists only in the library that made it, so a restore
// has to bring the row along or its assignments have nothing to point at.
func TestRestoreBringsCustomCategories(t *testing.T) {
	ctx := context.Background()
	src := openTestStore(t)
	sha := "2222222222222222222222222222222222222222222222222222222222222222"
	row := EmailRow{Email: Email{SHA256: sha, Subject: "s"}}
	if _, err := src.InsertEmail(ctx, row); err != nil {
		t.Fatal(err)
	}
	c, err := src.CreateCategory(ctx, "#6366f1", "Invoices")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := src.SetEmailsCategory(ctx, []string{sha}, &c.ID); err != nil {
		t.Fatal(err)
	}
	snap := filepath.Join(t.TempDir(), "snap.db")
	if err := src.SnapshotTo(ctx, snap); err != nil {
		t.Fatal(err)
	}

	dst := openTestStore(t)
	// A custom category of dst's own, so the ids differ between the two.
	if _, err := dst.CreateCategory(ctx, "#ec4899", "Mine"); err != nil {
		t.Fatal(err)
	}
	if _, err := dst.InsertEmail(ctx, row); err != nil {
		t.Fatal(err)
	}
	for range 2 { // idempotent
		if _, err := dst.RestoreMetadata(ctx, snap); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := dst.ListCategories(ctx)
	if len(list) != len(CategoryColors)+2 {
		t.Fatalf("got %d categories, want palette + 2", len(list))
	}
	e, _ := dst.GetEmailBySHA(ctx, sha)
	if e.CategoryID == nil {
		t.Fatal("assignment lost")
	}
	var color, name string
	if err := dst.DB.QueryRowContext(ctx, `SELECT color, name FROM categories WHERE id = ?`, *e.CategoryID).Scan(&color, &name); err != nil {
		t.Fatal(err)
	}
	if color != "#6366f1" || name != "Invoices" {
		t.Errorf("email points at %s %q, want #6366f1 Invoices", color, name)
	}
}

func TestSearchCustomCategoryByColour(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	mustEmail(t, s, "aa", "one")
	mustEmail(t, s, "bb", "two")
	c, err := s.CreateCategory(ctx, "#14b8a6", "Clients")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SetEmailsCategory(ctx, []string{"aa"}, &c.ID); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"category:#14b8a6", "category:#14B8A6", "category:clients"} {
		got, total, err := s.ListEmails(ctx, ListOptions{Query: q})
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		if total != 1 || got[0].SHA256 != "aa" {
			t.Errorf("%s: total=%d, want the one teal email", q, total)
		}
	}
}

// A crafted snapshot's category colour lands in a style attribute; anything
// but #rrggbb must stay out.
func TestRestoreSkipsCategoryColourThatIsNotHex(t *testing.T) {
	ctx := context.Background()
	src := openTestStore(t)
	if _, err := src.DB.ExecContext(ctx,
		`INSERT INTO categories (color, name, position) VALUES ('#fff url(https://tracker.example/p.gif)', 'Bad', 99), ('#123abc', 'Good', 98)`); err != nil {
		t.Fatal(err)
	}
	snap := filepath.Join(t.TempDir(), "snap.db")
	if err := src.SnapshotTo(ctx, snap); err != nil {
		t.Fatal(err)
	}
	dst := openTestStore(t)
	if _, err := dst.RestoreMetadata(ctx, snap); err != nil {
		t.Fatal(err)
	}
	var bad, good int
	_ = dst.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM categories WHERE name = 'Bad'`).Scan(&bad)
	_ = dst.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM categories WHERE color = '#123abc'`).Scan(&good)
	if bad != 0 || good != 1 {
		t.Fatalf("bad=%d good=%d, want 0 and 1", bad, good)
	}
}
