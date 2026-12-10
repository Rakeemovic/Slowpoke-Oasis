package rewards

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// The teahouse (issue #65, decided 2026-12-10): each user prices their own
// rewards and redeems them with their coins, without anyone confirming it.

// ReasonReward marks a redemption: a negative entry (rule G10).
const ReasonReward = "reward"

// MaxRewards is how many rewards a user can have (rule G8).
const MaxRewards = 50

// redemptionHistory is how many redemptions the history shows (rule G11).
const redemptionHistory = 10

var (
	ErrRewardNotFound     = errors.New("reward not found")
	ErrRedemptionNotFound = errors.New("redemption not found")
	ErrInvalidRewardName  = errors.New("the name must be 1 to 100 characters")
	ErrInvalidCourse      = errors.New("the course must be tea, meal or sweets")
	ErrInvalidPrice       = errors.New("the price must be 1 to 9999 coins")
	ErrRewardLimit        = errors.New("at most 50 rewards")
	ErrNotEnoughCoins     = errors.New("not enough coins")
	ErrUndoTooLate        = errors.New("a redemption can only be undone on its own day")
)

// Reward is one entry of the teahouse menu.
type Reward struct {
	ID     string
	Name   string
	Course string
	Price  int
}

// RewardPatch changes a reward; nil fields stay as they are.
type RewardPatch struct {
	Name   *string
	Course *string
	Price  *int
}

// Redemption is one redeemed reward in the history. CanUndo is true on the
// day it was redeemed (rule G11).
type Redemption struct {
	ID         string
	Name       string
	Price      int
	RedeemedOn string
	CanUndo    bool
}

// starterRewards are what every new account starts with (rule G9); the same
// list as in migration 0031.
var starterRewards = []Reward{
	{Name: "A fancy tea or coffee", Course: "tea", Price: 5},
	{Name: "An episode of a series", Course: "tea", Price: 8},
	{Name: "A long bath", Course: "meal", Price: 20},
	{Name: "Order takeaway", Course: "meal", Price: 25},
	{Name: "A cinema evening", Course: "sweets", Price: 60},
	{Name: "Something from my wish list", Course: "sweets", Price: 100},
}

// CreateStarterRewards gives a new account the starter rewards inside the
// registration transaction tx (rule G9).
func CreateStarterRewards(ctx context.Context, tx *sql.Tx, userID string, now time.Time) error {
	for _, r := range starterRewards {
		if err := insertReward(ctx, tx, userID, r, now); err != nil {
			return err
		}
	}
	return nil
}

// ListRewards returns the user's rewards by course (tea, meal, sweets),
// then by price.
func (s *Store) ListRewards(ctx context.Context, userID string) ([]Reward, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, course, price FROM reward WHERE user_id = ?
		ORDER BY CASE course WHEN 'tea' THEN 1 WHEN 'meal' THEN 2 ELSE 3 END, price, lower(name)`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Reward{}
	for rows.Next() {
		var r Reward
		if err := rows.Scan(&r.ID, &r.Name, &r.Course, &r.Price); err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

// CreateReward adds a reward to the user's menu (rule G8).
func (s *Store) CreateReward(ctx context.Context, userID string, r Reward, now time.Time) (string, error) {
	r.Name = strings.TrimSpace(r.Name)
	if err := validateReward(r); err != nil {
		return "", err
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM reward WHERE user_id = ?`, userID).
			Scan(&count); err != nil {
			return err
		}
		if count >= MaxRewards {
			return ErrRewardLimit
		}
		r.ID = store.NewID()
		return insertReward(ctx, tx, userID, r, now)
	})
	return r.ID, err
}

// UpdateReward changes the user's reward; redemptions keep the old name.
func (s *Store) UpdateReward(ctx context.Context, userID, rewardID string, p RewardPatch) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		r, err := getReward(ctx, tx, userID, rewardID)
		if err != nil {
			return err
		}
		if p.Name != nil {
			r.Name = strings.TrimSpace(*p.Name)
		}
		if p.Course != nil {
			r.Course = *p.Course
		}
		if p.Price != nil {
			r.Price = *p.Price
		}
		if err := validateReward(r); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE reward SET name = ?, course = ?, price = ? WHERE id = ?`,
			r.Name, r.Course, r.Price, r.ID)
		return err
	})
}

// DeleteReward removes the reward for good; its redemptions stay in the
// history under their name (rule G10).
func (s *Store) DeleteReward(ctx context.Context, userID, rewardID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM reward WHERE id = ? AND user_id = ?`, rewardID, userID)
	if err != nil {
		return err
	}
	return requireAffected(res, ErrRewardNotFound)
}

// Redeem spends the reward's price if the balance covers it (rule G10). It
// returns the redemption's ID and the balance left. today is the app's date.
func (s *Store) Redeem(ctx context.Context, userID, rewardID, today string, now time.Time) (string, int, error) {
	id := store.NewID()
	var left int
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		r, err := getReward(ctx, tx, userID, rewardID)
		if err != nil {
			return err
		}
		balance, _, err := totals(ctx, tx, userID)
		if err != nil {
			return err
		}
		if balance < r.Price {
			return ErrNotEnoughCoins
		}
		left = balance - r.Price
		_, err = tx.ExecContext(ctx, `
			INSERT INTO coin_entry (id, user_id, amount, reason, reward_id, reward_name, redeemed_on, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, userID, -r.Price, ReasonReward, r.ID, r.Name, today, store.Timestamp(now))
		return err
	})
	return id, left, err
}

// Redemptions returns the user's latest redemptions, newest first (rule G11).
func (s *Store) Redemptions(ctx context.Context, userID, today string) ([]Redemption, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, reward_name, -amount, redeemed_on FROM coin_entry
		WHERE user_id = ? AND reason = ? ORDER BY created_at DESC, rowid DESC LIMIT ?`,
		userID, ReasonReward, redemptionHistory)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Redemption{}
	for rows.Next() {
		var r Redemption
		if err := rows.Scan(&r.ID, &r.Name, &r.Price, &r.RedeemedOn); err != nil {
			return nil, err
		}
		r.CanUndo = r.RedeemedOn == today
		items = append(items, r)
	}
	return items, rows.Err()
}

// UndoRedemption gives the coins back, only on the day of the redemption
// (rule G11), so a mistaken tap costs nothing.
func (s *Store) UndoRedemption(ctx context.Context, userID, redemptionID, today string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var on string
		err := tx.QueryRowContext(ctx, `
			SELECT redeemed_on FROM coin_entry WHERE id = ? AND user_id = ? AND reason = ?`,
			redemptionID, userID, ReasonReward).Scan(&on)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrRedemptionNotFound
		}
		if err != nil {
			return err
		}
		if on != today {
			return ErrUndoTooLate
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM coin_entry WHERE id = ?`, redemptionID)
		return err
	})
}

func validateReward(r Reward) error {
	if n := utf8.RuneCountInString(r.Name); n < 1 || n > 100 {
		return ErrInvalidRewardName
	}
	if r.Course != "tea" && r.Course != "meal" && r.Course != "sweets" {
		return ErrInvalidCourse
	}
	if r.Price < 1 || r.Price > 9999 {
		return ErrInvalidPrice
	}
	return nil
}

func insertReward(ctx context.Context, tx *sql.Tx, userID string, r Reward, now time.Time) error {
	if r.ID == "" {
		r.ID = store.NewID()
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO reward (id, user_id, name, course, price, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		r.ID, userID, r.Name, r.Course, r.Price, store.Timestamp(now))
	return err
}

func getReward(ctx context.Context, tx *sql.Tx, userID, rewardID string) (Reward, error) {
	var r Reward
	err := tx.QueryRowContext(ctx, `SELECT id, name, course, price FROM reward WHERE id = ? AND user_id = ?`,
		rewardID, userID).Scan(&r.ID, &r.Name, &r.Course, &r.Price)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrRewardNotFound
	}
	return r, err
}

// inTx runs fn in a database transaction, committed if fn returns nil. The
// database has a single connection, so fn must only use tx, never s.db.
func (s *Store) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after a successful Commit
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func requireAffected(res sql.Result, notFound error) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return notFound
	}
	return nil
}
