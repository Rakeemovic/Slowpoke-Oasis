package tasks

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for managing task categories.
var (
	ErrCategoryNotFound = errors.New("task category not found")
	ErrCategoryArchived = errors.New("this task category is archived and cannot be chosen")
	ErrCategoryLimit    = errors.New("a user can have at most 50 task categories, archived ones included")
	ErrCategoryNameUsed = errors.New("another task category already has this name")
	ErrInvalidName      = errors.New("name must have between 1 and 50 characters")
	ErrInvalidAttribute = errors.New("attribute must be strength, dexterity, constitution, intelligence, wisdom, charisma or empty")
)

// maxCategoriesPerUser limits a user's task categories, archived ones
// included, so pickers stay manageable (rule Q8).
const maxCategoriesPerUser = 50

// Attribute is the character attribute the coins of a category's tasks feed
// (decided in issue #61). The empty Attribute means none.
type Attribute string

const (
	Strength     Attribute = "strength"
	Dexterity    Attribute = "dexterity"
	Constitution Attribute = "constitution"
	Intelligence Attribute = "intelligence"
	Wisdom       Attribute = "wisdom"
	Charisma     Attribute = "charisma"
)

// valid reports whether a is one of the six attributes or empty.
func (a Attribute) valid() bool {
	switch a {
	case "", Strength, Dexterity, Constitution, Intelligence, Wisdom, Charisma:
		return true
	}
	return false
}

// defaultCategory is a task category every new user starts with (rule Q9).
type defaultCategory struct {
	name      string
	attribute Attribute
}

// defaultCategories lets a new user sort tasks right away. Migration 0023
// holds a copy for users who existed before; a change here does not reach them.
var defaultCategories = []defaultCategory{
	{"Household", Strength},
	{"Heavy chores", Strength},
	{"Garden", Strength},
	{"Sport", Strength},
	{"Repairs", Dexterity},
	{"Cooking", Dexterity},
	{"Crafts", Dexterity},
	{"Health", Constitution},
	{"Self-care", Constitution},
	{"Rest", Constitution},
	{"Learning", Intelligence},
	{"Paperwork", Intelligence},
	{"Finance", Intelligence},
	{"Planning", Wisdom},
	{"Reflection", Wisdom},
	{"Family", Charisma},
	{"Friends", Charisma},
	{"Caring", Charisma},
	{"Shopping", ""},
}

// CreateStarterCategories gives a new user the default task categories (rule
// Q9). It runs in the registration transaction tx.
func CreateStarterCategories(ctx context.Context, tx *sql.Tx, userID string, now time.Time) error {
	for _, c := range defaultCategories {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO task_category (id, user_id, name, attribute, created_at) VALUES (?, ?, ?, ?, ?)`,
			store.NewID(), userID, c.name, store.NullIfEmpty(string(c.attribute)), store.Timestamp(now),
		); err != nil {
			return err
		}
	}
	return nil
}

// Category is a stored task category.
type Category struct {
	ID        string
	Name      string
	Attribute Attribute
	Archived  bool
	// TaskCount counts the category's tasks that are not deleted.
	TaskCount int
}

// NewCategory is the input for creating a task category.
type NewCategory struct {
	UserID    string
	Name      string
	Attribute Attribute
}

// CategoryPatch changes a task category. Nil fields stay unchanged; an empty
// Attribute removes the attribute.
type CategoryPatch struct {
	Name      *string
	Attribute *Attribute
	Archived  *bool
}

// cleanName trims a category name and checks its length.
func cleanName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if l := utf8.RuneCountInString(n); l < 1 || l > 50 {
		return "", ErrInvalidName
	}
	return n, nil
}

// nameError maps a clash with another category's name to ErrCategoryNameUsed.
func nameError(err error) error {
	if store.IsUniqueViolation(err) {
		return ErrCategoryNameUsed
	}
	return err
}

// ListCategories returns a user's task categories, active ones first, each
// group by name.
func (s *Store) ListCategories(ctx context.Context, userID string) ([]Category, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.name, COALESCE(c.attribute, ''), c.archived,
		       (SELECT COUNT(*) FROM task t WHERE t.category_id = c.id AND t.deleted_at IS NULL)
		FROM task_category c
		WHERE c.user_id = ?
		ORDER BY c.archived, lower(c.name)`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Attribute, &c.Archived, &c.TaskCount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateCategory adds a task category for a user and returns its ID (rule Q8).
func (s *Store) CreateCategory(ctx context.Context, in NewCategory, now time.Time) (string, error) {
	name, err := cleanName(in.Name)
	if err != nil {
		return "", err
	}
	if !in.Attribute.valid() {
		return "", ErrInvalidAttribute
	}
	id := store.NewID()
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		var count int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM task_category WHERE user_id = ?`, in.UserID,
		).Scan(&count); err != nil {
			return err
		}
		if count >= maxCategoriesPerUser {
			return ErrCategoryLimit
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO task_category (id, user_id, name, attribute, created_at) VALUES (?, ?, ?, ?, ?)`,
			id, in.UserID, name, store.NullIfEmpty(string(in.Attribute)), store.Timestamp(now))
		return nameError(err)
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// UpdateCategory renames a user's task category, changes its attribute or
// archives it (rule Q8). Categories are never deleted, so their tasks keep
// them; an archived category can no longer be chosen (rule Q5).
func (s *Store) UpdateCategory(ctx context.Context, userID, id string, p CategoryPatch) error {
	sets, args := []string{}, []any{}
	if p.Name != nil {
		name, err := cleanName(*p.Name)
		if err != nil {
			return err
		}
		sets, args = append(sets, "name = ?"), append(args, name)
	}
	if p.Attribute != nil {
		if !p.Attribute.valid() {
			return ErrInvalidAttribute
		}
		sets, args = append(sets, "attribute = ?"), append(args, store.NullIfEmpty(string(*p.Attribute)))
	}
	if p.Archived != nil {
		sets, args = append(sets, "archived = ?"), append(args, *p.Archived)
	}
	if len(sets) == 0 {
		// Nothing to change, but the category must still be the user's.
		return s.ensureCategory(ctx, s.db, userID, id, false)
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE task_category SET `+strings.Join(sets, ", ")+` WHERE id = ? AND user_id = ?`,
		append(args, id, userID)...)
	if err != nil {
		return nameError(err)
	}
	return requireAffected(res, ErrCategoryNotFound)
}

// queryRower is the part of *sql.DB and *sql.Tx that reads one row.
type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// ensureCategory checks that a category belongs to the user and, with
// active, that it is not archived (rule Q5).
func (s *Store) ensureCategory(ctx context.Context, q queryRower, userID, id string, active bool) error {
	var archived bool
	err := q.QueryRowContext(ctx,
		`SELECT archived FROM task_category WHERE id = ? AND user_id = ?`, id, userID,
	).Scan(&archived)
	if err != nil {
		return orNotFound(err, ErrCategoryNotFound)
	}
	if active && archived {
		return ErrCategoryArchived
	}
	return nil
}
