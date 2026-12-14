package tasks

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/rewards"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for subtasks.
var (
	ErrSubtaskNotFound      = errors.New("subtask not found")
	ErrInvalidSubtaskPoints = errors.New("points of a subtask must be 1, 2 or 3 (XS to M), or 0 for no size")
	ErrSubtaskSizeNotWarden = errors.New("only subtasks of a warden have a size")
	ErrSubtaskLimit         = errors.New("a task can have at most 30 subtasks")
	ErrTaskIsDone           = errors.New("the task is done; reopen it to change its subtasks")
	ErrSubtaskAlreadyDone   = errors.New("this subtask is already done")
	ErrSubtaskNotDone       = errors.New("this subtask is not done")
	ErrInvalidSubtaskOrder  = errors.New("the order must list every subtask of the task exactly once")
)

// MaxSubtasksPerTask limits the subtasks of one task, done ones included
// (rule Q17).
const MaxSubtasksPerTask = 30

// Subtask is a step of a task. Points is 0 when no size is set; on a warden
// such a subtask counts as XS (rule Q18).
type Subtask struct {
	ID        string
	Title     string
	Points    int
	Position  int
	DoneAt    string
	CreatedAt string
	UpdatedAt string
}

// SubtaskPatch changes a subtask. Nil fields stay unchanged; 0 removes the
// size.
type SubtaskPatch struct {
	Title  *string
	Points *int
}

// validSubtaskPoints reports whether points is XS (1), S (2), M (3) or 0 for
// no size (rule Q18).
func validSubtaskPoints(points int) bool {
	return points >= 0 && points <= 3
}

// checkSubtaskPoints checks a size for a subtask of the task st: only a
// warden's subtasks may get one (rule Q18). Removing a size is always fine.
func (st taskState) checkSubtaskPoints(points int) error {
	if !validSubtaskPoints(points) {
		return ErrInvalidSubtaskPoints
	}
	if points != 0 && !st.warden {
		return ErrSubtaskSizeNotWarden
	}
	return nil
}

// loadOpenTask reads a task of the user that is not deleted and fails with
// ErrTaskIsDone if it is done: the subtasks of a done task stay as they are
// (rule Q20).
func loadOpenTask(ctx context.Context, tx *sql.Tx, userID, taskID string) (taskState, error) {
	st, err := loadPersonal(ctx, tx, userID, taskID)
	if err != nil {
		return st, err
	}
	if st.done {
		return st, ErrTaskIsDone
	}
	return st, nil
}

// ListSubtasks returns the subtasks of one of the user's tasks in their order.
// Subtasks of deleted tasks or of other users' tasks are not found (rule Q17).
func (s *Store) ListSubtasks(ctx context.Context, userID, taskID string) ([]Subtask, error) {
	var out []Subtask
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := loadState(ctx, tx, userID, taskID); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT id, title, COALESCE(points, 0), position, COALESCE(done_at, ''), created_at, updated_at
			FROM subtask WHERE task_id = ? ORDER BY position, created_at, id`, taskID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var st Subtask
			if err := rows.Scan(&st.ID, &st.Title, &st.Points, &st.Position, &st.DoneAt,
				&st.CreatedAt, &st.UpdatedAt); err != nil {
				return err
			}
			out = append(out, st)
		}
		return rows.Err()
	})
	return out, err
}

// CreateSubtask appends a subtask to an open task of the user and returns its
// ID (rules Q17-Q19).
func (s *Store) CreateSubtask(ctx context.Context, userID, taskID, title string, points int, now time.Time) (string, error) {
	title, err := cleanTitle(title)
	if err != nil {
		return "", err
	}
	id := store.NewID()
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		st, err := loadOpenTask(ctx, tx, userID, taskID)
		if err != nil {
			return err
		}
		if err := st.checkSubtaskPoints(points); err != nil {
			return err
		}
		var count, last int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*), COALESCE(MAX(position), 0) FROM subtask WHERE task_id = ?`, taskID,
		).Scan(&count, &last); err != nil {
			return err
		}
		if count >= MaxSubtasksPerTask {
			return ErrSubtaskLimit
		}
		ts := store.Timestamp(now)
		_, err = tx.ExecContext(ctx, `
			INSERT INTO subtask (id, task_id, title, points, position, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, id, taskID, title, nullIfZero(points), last+1, ts, ts)
		return err
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// UpdateSubtask changes the title or size of a subtask of an open task of the
// user (rules Q18, Q20).
func (s *Store) UpdateSubtask(ctx context.Context, userID, taskID, id string, p SubtaskPatch, now time.Time) error {
	var sets []string
	var args []any
	if p.Title != nil {
		title, err := cleanTitle(*p.Title)
		if err != nil {
			return err
		}
		sets, args = append(sets, "title = ?"), append(args, title)
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		st, err := loadOpenTask(ctx, tx, userID, taskID)
		if err != nil {
			return err
		}
		if p.Points != nil {
			if err := st.checkSubtaskPoints(*p.Points); err != nil {
				return err
			}
			sets, args = append(sets, "points = ?"), append(args, nullIfZero(*p.Points))
		}
		if _, err := subtaskDone(ctx, tx, taskID, id); err != nil {
			return err
		}
		if len(sets) == 0 {
			return nil
		}
		sets, args = append(sets, "updated_at = ?"), append(args, store.Timestamp(now))
		_, err = tx.ExecContext(ctx, `UPDATE subtask SET `+strings.Join(sets, ", ")+` WHERE id = ? AND task_id = ?`,
			append(args, id, taskID)...)
		return err
	})
}

// DeleteSubtask removes a subtask of an open task of the user for good; there
// is no trash for subtasks (rule Q17).
func (s *Store) DeleteSubtask(ctx context.Context, userID, taskID, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := loadOpenTask(ctx, tx, userID, taskID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM subtask WHERE id = ? AND task_id = ?`, id, taskID)
		if err != nil {
			return err
		}
		return requireAffected(res, ErrSubtaskNotFound)
	})
}

// ReorderSubtasks puts the subtasks of an open task of the user into the given
// order. ids must name every subtask of the task exactly once (rule Q19).
func (s *Store) ReorderSubtasks(ctx context.Context, userID, taskID string, ids []string, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := loadOpenTask(ctx, tx, userID, taskID); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM subtask WHERE task_id = ?`, taskID).Scan(&count); err != nil {
			return err
		}
		if len(ids) != count {
			return ErrInvalidSubtaskOrder
		}
		seen := make(map[string]bool, len(ids))
		ts := store.Timestamp(now)
		for i, id := range ids {
			if seen[id] {
				return ErrInvalidSubtaskOrder
			}
			seen[id] = true
			res, err := tx.ExecContext(ctx,
				`UPDATE subtask SET position = ?, updated_at = ? WHERE id = ? AND task_id = ?`, i+1, ts, id, taskID)
			if err != nil {
				return err
			}
			if err := requireAffected(res, ErrInvalidSubtaskOrder); err != nil {
				return err
			}
		}
		return nil
	})
}

// CompleteSubtask checks off a subtask of an open task of the user. Checking
// off the last open subtask completes the task in the same transaction (rule
// Q20); the result reports whether that happened and what was paid now
// (rules G2, G4, G6).
func (s *Store) CompleteSubtask(ctx context.Context, userID, taskID, id string, now time.Time) (taskDone bool, paid rewards.Paid, err error) {
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		st, err := loadOpenTask(ctx, tx, userID, taskID)
		if err != nil {
			return err
		}
		done, err := subtaskDone(ctx, tx, taskID, id)
		if err != nil {
			return err
		}
		if done {
			return ErrSubtaskAlreadyDone
		}
		ts := store.Timestamp(now)
		if err := setSubtaskDone(ctx, tx, id, true, ts); err != nil {
			return err
		}
		coins, err := rewardSubtaskDone(ctx, tx, userID, taskID, id, st, now)
		if err != nil {
			return err
		}
		var open int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM subtask WHERE task_id = ? AND done_at IS NULL`, taskID).Scan(&open); err != nil {
			return err
		}
		var streakBonus int
		if open == 0 {
			taskDone = true
			if err := setTaskDone(ctx, tx, userID, taskID, st, true, "", ts); err != nil {
				return err
			}
			bonus, err := rewardTaskDone(ctx, tx, userID, taskID, st, now)
			if err != nil {
				return err
			}
			if streakBonus, err = rewardStreak(ctx, tx, userID, st.routineOn, now); err != nil {
				return err
			}
			coins += bonus + streakBonus
		}
		paid, err = rewards.Settle(ctx, tx, userID, coins)
		paid.StreakBonus = streakBonus
		return err
	})
	return taskDone, paid, err
}

// ReopenSubtask makes a done subtask of the user's task open again. If the
// task is done, it is reopened too; today is the app's current date, because
// a main quest on Today must fit into the limit again (rules Q13, Q20).
func (s *Store) ReopenSubtask(ctx context.Context, userID, taskID, id, today string, now time.Time) error {
	if !store.ValidDate(today) {
		return ErrInvalidToday
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		st, err := loadPersonal(ctx, tx, userID, taskID)
		if err != nil {
			return err
		}
		done, err := subtaskDone(ctx, tx, taskID, id)
		if err != nil {
			return err
		}
		if !done {
			return ErrSubtaskNotDone
		}
		ts := store.Timestamp(now)
		if st.done {
			if err := setTaskDone(ctx, tx, userID, taskID, st, false, today, ts); err != nil {
				return err
			}
		}
		return setSubtaskDone(ctx, tx, id, false, ts)
	})
}

// subtaskDone reports whether a subtask of the task is done, or fails with
// ErrSubtaskNotFound.
func subtaskDone(ctx context.Context, tx *sql.Tx, taskID, id string) (bool, error) {
	var done bool
	err := tx.QueryRowContext(ctx,
		`SELECT done_at IS NOT NULL FROM subtask WHERE id = ? AND task_id = ?`, id, taskID).Scan(&done)
	return done, orNotFound(err, ErrSubtaskNotFound)
}

// setSubtaskDone stores the new state of a subtask.
func setSubtaskDone(ctx context.Context, tx *sql.Tx, id string, done bool, ts string) error {
	var doneAt any
	if done {
		doneAt = ts
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE subtask SET done_at = ?, updated_at = ? WHERE id = ?`, doneAt, ts, id)
	return err
}
