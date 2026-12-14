package tasks

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for carrying quests over to Today.
var (
	ErrCarryOverChanged = errors.New("the quests still open from an earlier day have changed; load Today again")
	ErrNotCarriedOver   = errors.New("only quests still open from the offered day can be picked up again")
)

// CarryOver is what Today offers to pick up again (rule Q15): the open
// quests of the most recent earlier day that still has open quests on it.
// Date is empty when there is nothing to offer.
type CarryOver struct {
	Date  string
	Tasks []Task
}

// carryOverDay returns the most recent day before today with open quests on
// it, or "" if there is none. A reported household quest is not open for
// its holder any more (rule H5).
func carryOverDay(ctx context.Context, q queryRower, userID, today string) (string, error) {
	var day sql.NullString
	err := q.QueryRowContext(ctx, `
		SELECT MAX(focus_date) FROM task
		WHERE holder_id = ? AND focus_date < ? AND done_at IS NULL AND reported_at IS NULL AND deleted_at IS NULL`,
		userID, today,
	).Scan(&day)
	return day.String, err
}

// CarryOverFor returns what Today offers to pick up again (rule Q15).
func (s *Store) CarryOverFor(ctx context.Context, userID, today string) (CarryOver, error) {
	if !store.ValidDate(today) {
		return CarryOver{}, ErrInvalidToday
	}
	day, err := carryOverDay(ctx, s.db, userID, today)
	if err != nil || day == "" {
		return CarryOver{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+taskColumns+` FROM task t
		WHERE t.holder_id = ? AND t.focus_date = ? AND t.done_at IS NULL AND t.reported_at IS NULL AND t.deleted_at IS NULL
		ORDER BY t.created_at, t.id`, userID, day)
	if err != nil {
		return CarryOver{}, err
	}
	defer rows.Close()

	offer := CarryOver{Date: day, Tasks: []Task{}}
	for rows.Next() {
		var t Task
		if err := rows.Scan(t.scanTargets()...); err != nil {
			return CarryOver{}, err
		}
		offer.Tasks = append(offer.Tasks, t)
	}
	return offer, rows.Err()
}

// AnswerCarryOver answers the offer of rule Q15: the picked quests of day
// `from` go on Today, all other open quests of earlier days back to the
// backlog.
// It is all or nothing: if the picked main quests do not fit into Today
// (rule Q13), nothing changes. `from` must still be the offered day, so an
// answer to an outdated offer changes nothing either.
func (s *Store) AnswerCarryOver(ctx context.Context, userID, from, today string, picked []string, now time.Time) error {
	if !store.ValidDate(today) {
		return ErrInvalidToday
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		day, err := carryOverDay(ctx, tx, userID, today)
		if err != nil {
			return err
		}
		if day == "" || day != from {
			return ErrCarryOverChanged
		}
		offered, err := offeredSizes(ctx, tx, userID, day)
		if err != nil {
			return err
		}
		chosen := map[string]bool{}
		main := 0
		for _, id := range picked {
			points, ok := offered[id]
			if !ok {
				return ErrNotCarriedOver
			}
			if !chosen[id] && points != QuickPoints {
				main++
			}
			chosen[id] = true
		}
		if main > 0 {
			if err := checkRoomFor(ctx, tx, userID, today, main); err != nil {
				return err
			}
		}
		// Everything still open from earlier days goes back to the backlog,
		// older days included, so only one day is ever offered.
		ts := store.Timestamp(now)
		if _, err := tx.ExecContext(ctx, `
			UPDATE task SET focus_date = NULL, updated_at = ?
			WHERE holder_id = ? AND focus_date < ? AND done_at IS NULL AND deleted_at IS NULL`,
			ts, userID, today); err != nil {
			return err
		}
		for id := range chosen {
			if _, err := tx.ExecContext(ctx, `UPDATE task SET focus_date = ? WHERE id = ? AND holder_id = ?`,
				today, id, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

// offeredSizes returns the open quests of a day with their size.
func offeredSizes(ctx context.Context, tx *sql.Tx, userID, day string) (map[string]int, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, COALESCE(points, 0) FROM task
		WHERE holder_id = ? AND focus_date = ? AND done_at IS NULL AND reported_at IS NULL AND deleted_at IS NULL`, userID, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]int{}
	for rows.Next() {
		var id string
		var points int
		if err := rows.Scan(&id, &points); err != nil {
			return nil, err
		}
		out[id] = points
	}
	return out, rows.Err()
}
