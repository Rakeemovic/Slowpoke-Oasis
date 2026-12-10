package tasks

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for routines.
var (
	ErrRoutineNotFound   = errors.New("routine not found")
	ErrInvalidWeekdays   = errors.New("weekdays must name at least one day from 1 (Monday) to 7 (Sunday)")
	ErrRoutineLimit      = errors.New("a user can have at most 50 active routines")
	ErrRoutineOccurrence = errors.New("a routine's quest has its own place on Today and cannot be put on a door")
)

// maxActiveRoutines keeps the generated quests manageable (rule Q23).
const maxActiveRoutines = 50

// Routine is a quest that comes back on fixed weekdays (rule Q23).
type Routine struct {
	ID         string
	Title      string
	Points     int
	CategoryID string
	IsCourage  bool
	// Weekdays are 1 (Monday) to 7 (Sunday), in order.
	Weekdays       []int
	EveryOtherWeek bool
	StartsOn       string
	Archived       bool
	CreatedAt      string
	UpdatedAt      string
}

// NewRoutine is the input for creating a routine. StartsOn is the app's
// current date: the routine brings no quests for earlier days (rule Q24).
type NewRoutine struct {
	UserID         string
	Title          string
	Points         int
	CategoryID     string
	IsCourage      bool
	Weekdays       []int
	EveryOtherWeek bool
	StartsOn       string
}

// RoutinePatch changes a routine. Nil fields stay unchanged. Changes only
// affect occurrences generated later (rule Q24). Today is the app's current
// date; archiving removes the open occurrences of its week (rule Q27).
type RoutinePatch struct {
	Today          string
	Title          *string
	Points         *int
	CategoryID     *string
	IsCourage      *bool
	Weekdays       *[]int
	EveryOtherWeek *bool
	Archived       *bool
}

// weekdayMask turns weekdays 1-7 into the stored bits, bit 0 for Monday.
func weekdayMask(days []int) (int, error) {
	mask := 0
	for _, d := range days {
		if d < 1 || d > 7 {
			return 0, ErrInvalidWeekdays
		}
		mask |= 1 << (d - 1)
	}
	if mask == 0 {
		return 0, ErrInvalidWeekdays
	}
	return mask, nil
}

// weekdaysOf turns stored bits back into weekdays 1-7.
func weekdaysOf(mask int) []int {
	days := []int{}
	for d := 1; d <= 7; d++ {
		if mask&(1<<(d-1)) != 0 {
			days = append(days, d)
		}
	}
	return days
}

// mondayOf returns the Monday of the week of day; weeks start on Monday.
func mondayOf(day time.Time) time.Time {
	return day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
}

// isoWeekday is 1 for Monday to 7 for Sunday.
func isoWeekday(day time.Time) int {
	return (int(day.Weekday())+6)%7 + 1
}

// CreateRoutine adds a routine for a user and returns its ID (rule Q23).
func (s *Store) CreateRoutine(ctx context.Context, in NewRoutine, now time.Time) (string, error) {
	title, err := cleanTitle(in.Title)
	if err != nil {
		return "", err
	}
	if !validPoints(in.Points) {
		return "", ErrInvalidPoints
	}
	mask, err := weekdayMask(in.Weekdays)
	if err != nil {
		return "", err
	}
	if !store.ValidDate(in.StartsOn) {
		return "", ErrInvalidToday
	}
	id, ts := store.NewID(), store.Timestamp(now)
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if in.CategoryID != "" {
			if err := s.ensureCategory(ctx, tx, in.UserID, in.CategoryID, true); err != nil {
				return err
			}
		}
		if err := checkRoutineRoom(ctx, tx, in.UserID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO routine (id, user_id, title, points, category_id, is_courage, weekdays, every_other_week,
			                     starts_on, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, in.UserID, title, nullIfZero(in.Points), store.NullIfEmpty(in.CategoryID), in.IsCourage,
			mask, in.EveryOtherWeek, in.StartsOn, ts, ts)
		return err
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// checkRoutineRoom fails with ErrRoutineLimit when the user already has the
// most active routines (rule Q23).
func checkRoutineRoom(ctx context.Context, tx *sql.Tx, userID string) error {
	var active int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM routine WHERE user_id = ? AND archived_at IS NULL`, userID,
	).Scan(&active); err != nil {
		return err
	}
	if active >= maxActiveRoutines {
		return ErrRoutineLimit
	}
	return nil
}

const routineColumns = `id, title, COALESCE(points, 0), COALESCE(category_id, ''), is_courage, weekdays,
	every_other_week, starts_on, archived_at IS NOT NULL, created_at, updated_at`

func scanRoutine(row interface{ Scan(...any) error }) (Routine, error) {
	var r Routine
	var mask int
	err := row.Scan(&r.ID, &r.Title, &r.Points, &r.CategoryID, &r.IsCourage, &mask,
		&r.EveryOtherWeek, &r.StartsOn, &r.Archived, &r.CreatedAt, &r.UpdatedAt)
	r.Weekdays = weekdaysOf(mask)
	return r, err
}

// ListRoutines returns the user's routines: active ones first, then archived
// ones, each oldest first.
func (s *Store) ListRoutines(ctx context.Context, userID string) ([]Routine, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+routineColumns+` FROM routine
		WHERE user_id = ? ORDER BY archived_at IS NOT NULL, created_at, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Routine{}
	for rows.Next() {
		r, err := scanRoutine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRoutine returns one of the user's routines; others are not found.
func (s *Store) GetRoutine(ctx context.Context, userID, id string) (Routine, error) {
	r, err := scanRoutine(s.db.QueryRowContext(ctx,
		`SELECT `+routineColumns+` FROM routine WHERE id = ? AND user_id = ?`, id, userID))
	return r, orNotFound(err, ErrRoutineNotFound)
}

// UpdateRoutine changes a routine of the user (rules Q23, Q27).
func (s *Store) UpdateRoutine(ctx context.Context, userID, id string, p RoutinePatch, now time.Time) error {
	sets, args, err := routineChanges(p)
	if err != nil {
		return err
	}
	if p.Archived != nil && *p.Archived && !store.ValidDate(p.Today) {
		return ErrInvalidToday
	}
	ts := store.Timestamp(now)
	return s.inTx(ctx, func(tx *sql.Tx) error {
		current, err := scanRoutine(tx.QueryRowContext(ctx,
			`SELECT `+routineColumns+` FROM routine WHERE id = ? AND user_id = ?`, id, userID))
		if err != nil {
			return orNotFound(err, ErrRoutineNotFound)
		}
		if p.CategoryID != nil && *p.CategoryID != "" && *p.CategoryID != current.CategoryID {
			if err := s.ensureCategory(ctx, tx, userID, *p.CategoryID, true); err != nil {
				return err
			}
		}
		if p.Archived != nil && *p.Archived != current.Archived {
			if *p.Archived {
				sets, args = append(sets, "archived_at = ?"), append(args, ts)
				if err := removeOpenOccurrences(ctx, tx, userID, id, p.Today, ts); err != nil {
					return err
				}
			} else {
				if err := checkRoutineRoom(ctx, tx, userID); err != nil {
					return err
				}
				sets = append(sets, "archived_at = NULL")
			}
		}
		if len(sets) == 0 {
			return nil
		}
		query := `UPDATE routine SET updated_at = ?`
		for _, set := range sets {
			query += ", " + set
		}
		_, err = tx.ExecContext(ctx, query+` WHERE id = ? AND user_id = ?`,
			append(append([]any{ts}, args...), id, userID)...)
		return err
	})
}

// routineChanges validates a patch and turns it into SET clauses, apart from
// archiving, which needs the current state.
func routineChanges(p RoutinePatch) ([]string, []any, error) {
	var sets []string
	var args []any
	if p.Title != nil {
		title, err := cleanTitle(*p.Title)
		if err != nil {
			return nil, nil, err
		}
		sets, args = append(sets, "title = ?"), append(args, title)
	}
	if p.Points != nil {
		if !validPoints(*p.Points) {
			return nil, nil, ErrInvalidPoints
		}
		sets, args = append(sets, "points = ?"), append(args, nullIfZero(*p.Points))
	}
	if p.CategoryID != nil {
		sets, args = append(sets, "category_id = ?"), append(args, store.NullIfEmpty(*p.CategoryID))
	}
	if p.IsCourage != nil {
		sets, args = append(sets, "is_courage = ?"), append(args, *p.IsCourage)
	}
	if p.Weekdays != nil {
		mask, err := weekdayMask(*p.Weekdays)
		if err != nil {
			return nil, nil, err
		}
		sets, args = append(sets, "weekdays = ?"), append(args, mask)
	}
	if p.EveryOtherWeek != nil {
		sets, args = append(sets, "every_other_week = ?"), append(args, *p.EveryOtherWeek)
	}
	return sets, args, nil
}

// removeOpenOccurrences moves the open occurrences of a routine in the week
// of today to the recycle bin (rule Q27). Older ones are hidden already.
func removeOpenOccurrences(ctx context.Context, tx *sql.Tx, userID, routineID, today, ts string) error {
	day, _ := time.Parse(time.DateOnly, today)
	_, err := tx.ExecContext(ctx, `
		UPDATE task SET deleted_at = ?, updated_at = ?
		WHERE user_id = ? AND routine_id = ? AND routine_on >= ?
		  AND done_at IS NULL AND deleted_at IS NULL`,
		ts, ts, userID, routineID, mondayOf(day).Format(time.DateOnly))
	return err
}

// generateOccurrences creates the quests of the user's active routines for
// the days from Monday up to today of the current week (rule Q24): never for
// future days and never before a routine starts. Existing occurrences, also
// deleted ones, are left alone, so calling it again adds nothing.
func generateOccurrences(ctx context.Context, tx *sql.Tx, userID, today string, now time.Time) error {
	day, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return ErrInvalidToday
	}
	monday := mondayOf(day)
	rows, err := tx.QueryContext(ctx, `SELECT `+routineColumns+` FROM routine
		WHERE user_id = ? AND archived_at IS NULL AND starts_on <= ?`, userID, today)
	if err != nil {
		return err
	}
	routines := []Routine{}
	for rows.Next() {
		r, err := scanRoutine(rows)
		if err != nil {
			rows.Close()
			return err
		}
		routines = append(routines, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	ts := store.Timestamp(now)
	for _, r := range routines {
		start, err := time.Parse(time.DateOnly, r.StartsOn)
		if err != nil {
			return err
		}
		// Whole weeks between both Mondays; odd ones are skipped every other week.
		weeks := int(monday.Sub(mondayOf(start)).Hours()/24) / 7
		if r.EveryOtherWeek && weeks%2 != 0 {
			continue
		}
		mask, _ := weekdayMask(r.Weekdays)
		for d := monday; !d.After(day); d = d.AddDate(0, 0, 1) {
			if d.Before(start) || mask&(1<<(isoWeekday(d)-1)) == 0 {
				continue
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO task (id, user_id, title, points, category_id, is_courage, routine_id, routine_on,
				                  created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT DO NOTHING`,
				store.NewID(), userID, r.Title, nullIfZero(r.Points), store.NullIfEmpty(r.CategoryID),
				r.IsCourage, r.ID, d.Format(time.DateOnly), ts, ts); err != nil {
				return err
			}
		}
	}
	return nil
}
