package store

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strings"
)

// CategoryColors is the built-in palette, in display order: one row per
// colour, seeded once and thereafter only renamed, the way Finder's colour
// tags work. Mirrored in web/src/lib/categories.ts — this is the authority;
// keep the two in step.
//
// Users can add their own categories beside these (CreateCategory). Theirs
// carry a "#rrggbb" colour instead of a palette word, and can be deleted. The
// colour stays the identity for both kinds: it is UNIQUE, it is what restore
// matches on, and it is what `category:` in a search writes.
var CategoryColors = []string{"red", "orange", "yellow", "green", "blue", "purple", "grey"}

// MaxCategories bounds the whole list, built-in rows included. It only keeps
// the menus usable; nothing else depends on it.
const MaxCategories = 64

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// NormalizeCustomColor lowercases a "#rrggbb" colour and reports whether it is
// one. Palette words are not custom colours: they already exist.
func NormalizeCustomColor(c string) (string, bool) {
	c = strings.ToLower(strings.TrimSpace(c))
	return c, hexColor.MatchString(c)
}

// IsBuiltinCategory reports whether a colour belongs to the seeded palette.
func IsBuiltinCategory(color string) bool {
	return slices.Contains(CategoryColors, color)
}

// Category is a coloured label, at most one of which can be assigned to an
// email. Name is empty until the user picks one, which lets the front end show
// the colour's own name in the current language as the default.
type Category struct {
	ID       int64  `json:"id"`
	Color    string `json:"color"`
	Name     string `json:"name"`
	Position int    `json:"position"`
}

var (
	ErrCategoryNotFound = errors.New("category not found")
	// ErrCategoryColorTaken: another category already has this colour.
	ErrCategoryColorTaken = errors.New("a category with this colour already exists")
	// ErrCategoryBuiltin: the palette's own rows are renamed, never deleted.
	ErrCategoryBuiltin = errors.New("built-in categories cannot be deleted")
	// ErrCategoryLimit: the list already holds MaxCategories.
	ErrCategoryLimit = errors.New("too many categories")
	// ErrCategoryNameRequired: a custom colour has no translatable default
	// name, so it must keep one of its own.
	ErrCategoryNameRequired = errors.New("custom categories need a name")
)

// seedCategories inserts any missing colour. It runs on every Open and is
// idempotent: existing rows keep their names, and a colour added to the palette
// later simply appears.
func (s *Store) seedCategories(ctx context.Context) error {
	for i, color := range CategoryColors {
		if _, err := s.DB.ExecContext(ctx, `
			INSERT INTO categories (color, name, position) VALUES (?, '', ?)
			ON CONFLICT(color) DO UPDATE SET position = excluded.position`,
			color, i); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ListCategories(ctx context.Context) ([]Category, error) {
	return queryAll(ctx, s.DB, func(rs rowScanner) (Category, error) {
		var c Category
		err := rs.Scan(&c.ID, &c.Color, &c.Name, &c.Position)
		return c, err
	}, `SELECT id, color, name, position FROM categories ORDER BY position`)
}

func (s *Store) getCategory(ctx context.Context, q queryRower, id int64) (Category, error) {
	var c Category
	err := q.QueryRowContext(ctx,
		`SELECT id, color, name, position FROM categories WHERE id = ?`, id).
		Scan(&c.ID, &c.Color, &c.Name, &c.Position)
	if errors.Is(err, sql.ErrNoRows) {
		return Category{}, ErrCategoryNotFound
	}
	return c, err
}

// queryRower is the part of *sql.DB and *sql.Tx that getCategory needs.
type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// RenameCategory sets a category's name. A built-in colour may go back to an
// empty name (its own colour's name); a custom one may not.
func (s *Store) RenameCategory(ctx context.Context, id int64, name string) (Category, error) {
	c, err := s.getCategory(ctx, s.DB, id)
	if err != nil {
		return Category{}, err
	}
	if name == "" && !IsBuiltinCategory(c.Color) {
		return Category{}, ErrCategoryNameRequired
	}
	if _, err := s.DB.ExecContext(ctx,
		`UPDATE categories SET name = ? WHERE id = ?`, name, id); err != nil {
		return Category{}, err
	}
	c.Name = name
	return c, nil
}

// CreateCategory adds a user category after every existing one. color must
// already be normalized by NormalizeCustomColor; name must not be empty.
func (s *Store) CreateCategory(ctx context.Context, color, name string) (Category, error) {
	if name == "" {
		return Category{}, ErrCategoryNameRequired
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Category{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var count, next int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*), IFNULL(MAX(position), -1) + 1 FROM categories`).Scan(&count, &next); err != nil {
		return Category{}, err
	}
	if count >= MaxCategories {
		return Category{}, ErrCategoryLimit
	}
	// The palette is re-seeded at positions 0..len-1 on every start, so a
	// custom row never sits among them.
	next = max(next, len(CategoryColors))

	res, err := tx.ExecContext(ctx,
		`INSERT INTO categories (color, name, position) VALUES (?, ?, ?)
		 ON CONFLICT(color) DO NOTHING`, color, name, next)
	if err != nil {
		return Category{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Category{}, ErrCategoryColorTaken
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Category{}, err
	}
	if err := tx.Commit(); err != nil {
		return Category{}, err
	}
	return Category{ID: id, Color: color, Name: name, Position: next}, nil
}

// DeleteCategory removes a custom category and uncategorizes its emails. It
// returns how many emails lost the category. The built-in palette cannot be
// deleted. The emails are cleared here rather than by ON DELETE SET NULL,
// for the reason given at SetEmailCategory.
func (s *Store) DeleteCategory(ctx context.Context, id int64) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	c, err := s.getCategory(ctx, tx, id)
	if err != nil {
		return 0, err
	}
	if IsBuiltinCategory(c.Color) {
		return 0, ErrCategoryBuiltin
	}
	res, err := tx.ExecContext(ctx, `UPDATE emails SET category_id = NULL WHERE category_id = ?`, id)
	if err != nil {
		return 0, err
	}
	cleared, _ := res.RowsAffected()
	if _, err := tx.ExecContext(ctx, `DELETE FROM categories WHERE id = ?`, id); err != nil {
		return 0, err
	}
	return cleared, tx.Commit()
}

// SetEmailsCategory assigns one category to every listed message, or clears
// it when categoryID is nil, in one transaction. It returns how many listed
// messages exist, and the messages it actually changed grouped by the
// category they had before, so an undo can put each one back. Unknown shas
// are skipped like the other bulk writes.
func (s *Store) SetEmailsCategory(ctx context.Context, shas []string, categoryID *int64) (int64, []PriorCategory, error) {
	var arg any
	if categoryID != nil {
		if _, err := s.getCategory(ctx, s.DB, *categoryID); err != nil {
			return 0, nil, err
		}
		arg = *categoryID
	}
	var n int64
	prior := []PriorCategory{}
	index := map[int64]int{} // category id (0 for none) -> position in prior
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		get, err := tx.PrepareContext(ctx, `SELECT category_id FROM emails WHERE sha256 = ?`)
		if err != nil {
			return err
		}
		defer get.Close()
		set, err := tx.PrepareContext(ctx, `UPDATE emails SET category_id = ? WHERE sha256 = ?`)
		if err != nil {
			return err
		}
		defer set.Close()
		for _, sha := range shas {
			var was sql.NullInt64
			if err := get.QueryRowContext(ctx, sha).Scan(&was); errors.Is(err, sql.ErrNoRows) {
				continue
			} else if err != nil {
				return err
			}
			n++
			if was.Valid == (categoryID != nil) && (!was.Valid || was.Int64 == *categoryID) {
				continue
			}
			if _, err := set.ExecContext(ctx, arg, sha); err != nil {
				return err
			}
			key := int64(0)
			if was.Valid {
				key = was.Int64
			}
			i, ok := index[key]
			if !ok {
				var id *int64
				if was.Valid {
					v := was.Int64
					id = &v
				}
				i = len(prior)
				index[key] = i
				prior = append(prior, PriorCategory{CategoryID: id})
			}
			prior[i].SHA256s = append(prior[i].SHA256s, sha)
		}
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	return n, prior, nil
}

// SetEmailCategory assigns a category, or clears it when categoryID is nil.
//
// The category is checked to exist rather than trusting the foreign key: Open
// runs `PRAGMA foreign_keys = ON` once against the pool, which binds to
// whichever single connection served it, and database/sql opens more on demand
// with the pragma off. Holding eight connections at once reports
// [1 0 0 0 0 0 0 0], so nothing here may depend on the constraint firing.
func (s *Store) SetEmailCategory(ctx context.Context, sha string, categoryID *int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var arg any
	if categoryID != nil {
		var exists int
		err := tx.QueryRowContext(ctx,
			`SELECT 1 FROM categories WHERE id = ?`, *categoryID).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrCategoryNotFound
		}
		if err != nil {
			return err
		}
		arg = *categoryID
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE emails SET category_id = ? WHERE sha256 = ?`, arg, sha)
	if err != nil {
		return err
	}
	if err := requireRow(res, ErrEmailNotFound); err != nil {
		return err
	}
	return tx.Commit()
}
