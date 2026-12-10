// Package rewards keeps the coin ledger (rules G1-G5): every coin a user
// earns or spends is one entry, and balance and XP are computed from the
// entries, never stored. Other packages credit coins inside their own
// database transaction, so a reward is paid exactly when its cause happens.
package rewards

import (
	"context"
	"database/sql"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Reasons for coins (rule G3).
const (
	// ReasonTask is paid when a normal task is done.
	ReasonTask = "task"
	// ReasonSubtask is paid when a subtask of a warden is done.
	ReasonSubtask = "subtask"
	// ReasonWardenBonus is paid when all subtasks of a warden are done.
	ReasonWardenBonus = "warden_bonus"
)

// WardenBonus is what a warden pays once all its subtasks are done: the
// next step of the Fibonacci scale after XXL (decided 2026-12-10, rule G2).
const WardenBonus = 21

// Credit is one reward for a user. TaskID and SubtaskID name its cause; they
// make sure the same cause pays only once (rule G4).
type Credit struct {
	UserID    string
	Amount    int
	Reason    string
	TaskID    string
	SubtaskID string
}

// CreditOnce books c in tx unless its cause has already paid. It returns
// the coins credited now: c.Amount, or 0 if they were paid before.
func CreditOnce(ctx context.Context, tx *sql.Tx, c Credit, now time.Time) (int, error) {
	res, err := tx.ExecContext(ctx, `
		INSERT INTO coin_entry (id, user_id, amount, reason, task_id, subtask_id, created_at)
		VALUES (?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?)
		ON CONFLICT DO NOTHING`,
		store.NewID(), c.UserID, c.Amount, c.Reason, c.TaskID, c.SubtaskID, store.Timestamp(now))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return 0, err
	}
	return c.Amount, nil
}

// Summary is what a user has: Balance is spendable, XP is everything ever
// earned and never drops (rule G5).
type Summary struct {
	Balance int
	XP      int
}

// Store reads the coin ledger.
type Store struct {
	db *sql.DB
}

// New returns a Store backed by db.
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

// Summary computes a user's balance and XP from their entries.
func (s *Store) Summary(ctx context.Context, userID string) (Summary, error) {
	var sum Summary
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(amount), 0), COALESCE(SUM(CASE WHEN amount > 0 THEN amount END), 0)
		FROM coin_entry WHERE user_id = ?`, userID).Scan(&sum.Balance, &sum.XP)
	return sum, err
}

// RemoveUserData removes a user's coins as part of deleting the account in
// tx (rule G1).
func RemoveUserData(ctx context.Context, tx *sql.Tx, userID string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM coin_entry WHERE user_id = ?`, userID)
	return err
}
