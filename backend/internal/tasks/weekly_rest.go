package tasks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/rewards"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for the weekly rest.
var (
	ErrNoWeeklyRest = errors.New("there is no open weekly rest")
	ErrInvalidPath  = errors.New("the weekly path takes at most 3 intentions of at most 200 characters each")
)

// Limits and reward of the weekly rest (decided 2026-12-10 in #80, coins in #86).
const (
	MaxPathIntentions = 3
	maxIntentionLen   = 200
	WeeklyRestCoins   = 2
)

// WeeklyRest is the weekly rest of a user (rules Q31-Q33): the latest rest
// day up to today, whether it is open, and the campfire report of the seven
// days before it. Path holds the intentions chosen when it was completed.
type WeeklyRest struct {
	RestOn string
	From   string
	Until  string
	Due    bool
	// Quests are the quests completed between From and Until, oldest first.
	Quests []Task
	// Coins are the coins earned between From and Until.
	Coins int
	Path  []string
}

// restDay returns the latest day on the user's review weekday (1 Monday to 7
// Sunday) that is not after today.
func restDay(today time.Time, weekday int) time.Time {
	return today.AddDate(0, 0, -((isoWeekday(today) - weekday + 7) % 7))
}

// loadWeeklyRest reads the state of the weekly rest of today (rules Q31, Q33).
// A weekly rest is open from the rest day on until it is completed or the
// next rest day comes; only accounts created before the rest day get one.
func loadWeeklyRest(ctx context.Context, q queryer, userID, today string) (WeeklyRest, error) {
	day, err := time.Parse(time.DateOnly, today)
	if err != nil || !store.ValidDate(today) {
		return WeeklyRest{}, ErrInvalidToday
	}
	var weekday int
	var createdAt string
	var path string
	if err := q.QueryRowContext(ctx, `SELECT review_weekday, created_at FROM user WHERE id = ?`, userID).Scan(&weekday, &createdAt); err != nil {
		return WeeklyRest{}, err
	}
	rest := restDay(day, weekday)
	wr := WeeklyRest{
		RestOn: rest.Format(time.DateOnly),
		From:   rest.AddDate(0, 0, -7).Format(time.DateOnly),
		Until:  rest.AddDate(0, 0, -1).Format(time.DateOnly),
		Path:   []string{},
	}
	err = q.QueryRowContext(ctx, `SELECT path FROM weekly_rest WHERE user_id = ? AND rest_on = ?`,
		userID, wr.RestOn).Scan(&path)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// shortcut: created_at is UTC, so the first rest day may come a day early or late; fine for a nudge.
		wr.Due, err = createdAt[:len(time.DateOnly)] < wr.RestOn, nil
	case err != nil:
		return WeeklyRest{}, err
	default:
		err = json.Unmarshal([]byte(path), &wr.Path)
	}
	return wr, err
}

// WeeklyRest returns the weekly rest of today with its campfire report
// (rules Q31, Q32).
func (s *Store) WeeklyRest(ctx context.Context, userID, today string) (WeeklyRest, error) {
	wr, err := loadWeeklyRest(ctx, s.db, userID, today)
	if err != nil {
		return WeeklyRest{}, err
	}
	// shortcut: done_at and created_at are UTC, so a quest done near midnight may count for the next day.
	wr.Quests, err = s.queryTasks(ctx, `SELECT `+taskColumns+` FROM task t
		WHERE t.holder_id = ? AND t.deleted_at IS NULL AND substr(t.done_at, 1, 10) BETWEEN ? AND ?
		ORDER BY t.done_at, t.id`, userID, wr.From, wr.Until)
	if err != nil {
		return WeeklyRest{}, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount), 0) FROM coin_entry
		WHERE user_id = ? AND amount > 0 AND substr(created_at, 1, 10) BETWEEN ? AND ?`,
		userID, wr.From, wr.Until).Scan(&wr.Coins)
	return wr, err
}

// CompleteWeeklyRest completes the open weekly rest of today with the
// intentions for the week and pays WeeklyRestCoins (rules Q32, Q33).
func (s *Store) CompleteWeeklyRest(ctx context.Context, userID, today string, path []string, now time.Time) (rewards.Paid, error) {
	path, err := cleanPath(path)
	if err != nil {
		return rewards.Paid{}, err
	}
	encoded, err := json.Marshal(path)
	if err != nil {
		return rewards.Paid{}, err
	}
	var paid rewards.Paid
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		wr, err := loadWeeklyRest(ctx, tx, userID, today)
		if err != nil {
			return err
		}
		if !wr.Due {
			return ErrNoWeeklyRest
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO weekly_rest (user_id, rest_on, path, completed_at)
			VALUES (?, ?, ?, ?)`, userID, wr.RestOn, string(encoded), store.Timestamp(now)); err != nil {
			return err
		}
		coins, err := rewards.CreditOnce(ctx, tx, rewards.Credit{
			UserID: userID, Amount: WeeklyRestCoins, Reason: rewards.ReasonWeeklyRest,
		}, now)
		if err != nil {
			return err
		}
		paid, err = rewards.Settle(ctx, tx, userID, coins)
		return err
	})
	return paid, err
}

// cleanPath trims the intentions and drops empty ones (rule Q33).
func cleanPath(path []string) ([]string, error) {
	out := []string{}
	for _, p := range path {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if utf8.RuneCountInString(p) > maxIntentionLen {
			return nil, ErrInvalidPath
		}
		out = append(out, p)
	}
	if len(out) > MaxPathIntentions {
		return nil, ErrInvalidPath
	}
	return out, nil
}
