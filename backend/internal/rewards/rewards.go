// Package rewards keeps the coin ledger (rules G1-G7) and the teahouse (G8-G11): every coin a user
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
	// ReasonStreakBonus is paid when all routine quests of a week are done.
	ReasonStreakBonus = "streak_bonus"
	// ReasonWeeklyRest is paid when the weekly rest is completed (rule Q32).
	ReasonWeeklyRest = "weekly_rest"
	// ReasonHouseholdQuest is paid to the holder of a confirmed household
	// quest. These coins are spendable but count for no XP and no attribute
	// until households have task categories (rule H7, issue #197).
	ReasonHouseholdQuest = "household_quest"
	// ReasonHouseholdShare is the household's share of a confirmed quest,
	// booked on the household in tenths of a coin (rule H7).
	ReasonHouseholdShare = "household_share"
)

// HouseholdShareTenths is the household's share of coins a member earned
// on its board: 20 % (decided in #71), in tenths of a coin so that it stays
// exact (rule H7).
func HouseholdShareTenths(coins int) int {
	return coins * 2
}

// CreditHousehold books the household's share of a task in tx, once per
// task (rule H7).
func CreditHousehold(ctx context.Context, tx *sql.Tx, householdID, taskID string, tenths int, now time.Time) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO coin_entry (id, household_id, amount, reason, task_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT DO NOTHING`,
		store.NewID(), householdID, tenths, ReasonHouseholdShare, taskID, store.Timestamp(now))
	return err
}

// WardenBonus is what a warden pays once all its subtasks are done: the
// next step of the Fibonacci scale after XXL (decided 2026-12-10, rule G2).
const WardenBonus = 21

// MaxStreakBonus caps the streak bonus: streak weeks in coins, at most 5
// (decided 2026-12-04, rule Q30).
const MaxStreakBonus = 5

// Credit is one reward for a user. TaskID, SubtaskID and WeekOf (a Monday,
// for the streak bonus) name its cause; they make sure the same cause pays
// only once (rule G4).
type Credit struct {
	UserID    string
	Amount    int
	Reason    string
	TaskID    string
	SubtaskID string
	WeekOf    string
}

// CreditOnce books c in tx unless its cause has already paid. It returns
// the coins credited now: c.Amount, or 0 if they were paid before. The entry
// keeps the attribute and courage mark of c's task as they are now (rule G7).
func CreditOnce(ctx context.Context, tx *sql.Tx, c Credit, now time.Time) (int, error) {
	res, err := tx.ExecContext(ctx, `
		INSERT INTO coin_entry (id, user_id, amount, reason, task_id, subtask_id, week_of, attribute, is_courage,
		                        created_at)
		VALUES (?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''),
			(SELECT c.attribute FROM task t JOIN task_category c ON c.id = t.category_id WHERE t.id = ?),
			COALESCE((SELECT is_courage FROM task WHERE id = ?), 0), ?)
		ON CONFLICT DO NOTHING`,
		store.NewID(), c.UserID, c.Amount, c.Reason, c.TaskID, c.SubtaskID, c.WeekOf, c.TaskID, c.TaskID,
		store.Timestamp(now))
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
// earned and never drops (rule G5). Level, its layer and the XP at which the
// level starts and the next one begins follow from XP (rule G6).
type Summary struct {
	Balance     int
	XP          int
	Level       int
	Layer       int
	LevelXP     int
	NextLevelXP int
	// Attributes holds the six attributes (rule G7), each with its points.
	Attributes map[string]int
}

// attributes are the six character attributes (decided in issue #61).
var attributes = []string{"strength", "dexterity", "constitution", "intelligence", "wisdom", "charisma"}

// Paid is what a completion paid: the coins, and the level they reached if
// it is a new one (0 otherwise). StreakBonus is the part of Coins that is
// the weekly streak bonus (rule Q30).
type Paid struct {
	Coins        int
	LevelReached int
	StreakBonus  int
}

// Settle turns the coins just credited in tx into a Paid, with the new
// level if those coins crossed into one.
func Settle(ctx context.Context, tx *sql.Tx, userID string, coins int) (Paid, error) {
	if coins <= 0 {
		return Paid{}, nil
	}
	_, xp, err := totals(ctx, tx, userID)
	if err != nil {
		return Paid{}, err
	}
	paid := Paid{Coins: coins}
	if level := LevelFor(xp); level > LevelFor(xp-coins) {
		paid.LevelReached = level
	}
	return paid, nil
}

// queryer is a database or a transaction.
type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// totals sums a user's entries: the balance and the XP.
func totals(ctx context.Context, q queryer, userID string) (balance, xp int, err error) {
	err = q.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(amount), 0),
		       COALESCE(SUM(CASE WHEN amount > 0 AND reason <> ? THEN amount END), 0)
		FROM coin_entry WHERE user_id = ?`, ReasonHouseholdQuest, userID).Scan(&balance, &xp)
	return balance, xp, err
}

// Store reads the coin ledger.
type Store struct {
	db *sql.DB
}

// New returns a Store backed by db.
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

// Summary computes a user's balance, XP and level from their entries.
func (s *Store) Summary(ctx context.Context, userID string) (Summary, error) {
	balance, xp, err := totals(ctx, s.db, userID)
	if err != nil {
		return Summary{}, err
	}
	attrs, err := s.attributePoints(ctx, userID)
	if err != nil {
		return Summary{}, err
	}
	level := LevelFor(xp)
	return Summary{
		Balance: balance, XP: xp, Level: level, Layer: LayerFor(level),
		LevelXP: LevelStart(level), NextLevelXP: LevelStart(level + 1),
		Attributes: attrs,
	}, nil
}

// attributePoints sums the earned coins per attribute (rule G7). Coins of a
// quest that takes courage also count for Wisdom, once.
func (s *Store) attributePoints(ctx context.Context, userID string) (map[string]int, error) {
	points := make(map[string]int, len(attributes))
	for _, a := range attributes {
		points[a] = 0
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT COALESCE(attribute, ''), is_courage, SUM(amount) FROM coin_entry
		WHERE user_id = ? AND amount > 0 AND reason <> ? GROUP BY 1, 2`, userID, ReasonHouseholdQuest)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var attr string
		var courage bool
		var sum int
		if err := rows.Scan(&attr, &courage, &sum); err != nil {
			return nil, err
		}
		if attr != "" {
			points[attr] += sum
		}
		if courage && attr != "wisdom" {
			points["wisdom"] += sum
		}
	}
	return points, rows.Err()
}

// RemoveUserData removes a user's coins and rewards as part of deleting the
// account in tx (rules G1, G8).
func RemoveUserData(ctx context.Context, tx *sql.Tx, userID string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM coin_entry WHERE user_id = ?`, userID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM reward WHERE user_id = ?`, userID)
	return err
}
