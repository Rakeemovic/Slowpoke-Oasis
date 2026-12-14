package tasks

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/rewards"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for confirming household quests.
var (
	ErrNotReported    = errors.New("this quest is not reported done")
	ErrQuestConfirmed = errors.New("a confirmed quest stays done")
	ErrOwnQuest       = errors.New("another member has to confirm this quest")
	ErrNoConfirmRight = errors.New("the owner took away your right to confirm quests")
	ErrMemberNotFound = errors.New("member not found")
)

// ConfirmWindow is how long a reported quest waits for confirmation before
// it goes back to the backlog (rule H5).
const ConfirmWindow = 48 * time.Hour

// reportQuest reports a household quest done (rule H5). Without another
// member who may confirm, it counts as confirmed at once (rule H6).
func reportQuest(ctx context.Context, tx *sql.Tx, userID, id string, st taskState, now time.Time) (Completion, error) {
	if st.done {
		return Completion{}, ErrAlreadyDone
	}
	if st.reported {
		return Completion{}, ErrQuestReported
	}
	var others bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM household_member
		WHERE household_id = ? AND user_id <> ? AND can_confirm)`, st.household, userID).Scan(&others)
	if err != nil {
		return Completion{}, err
	}
	if !others {
		paid, err := confirmQuest(ctx, tx, id, userID, "", now)
		return Completion{Paid: paid}, err
	}
	ts := store.Timestamp(now)
	_, err = tx.ExecContext(ctx, `UPDATE task SET reported_at = ?, updated_at = ? WHERE id = ?`, ts, ts, id)
	return Completion{AwaitingConfirmation: true}, err
}

// withdrawReport lets the holder take back a report while it waits; a
// confirmed quest stays done (rule H5). The quest is open again, so a main
// quest on Today needs room there (rule Q13).
func withdrawReport(ctx context.Context, tx *sql.Tx, userID, id, today string, st taskState, now time.Time) error {
	switch {
	case st.done:
		return ErrQuestConfirmed
	case !st.reported:
		return ErrNotDone
	}
	if st.focusDate == today && st.points != QuickPoints {
		if err := checkTodayRoom(ctx, tx, userID, id, today); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE task SET reported_at = NULL, updated_at = ? WHERE id = ?`,
		store.Timestamp(now), id)
	return err
}

// confirmQuest marks a household quest done for good and pays its holder.
// confirmer is empty when nobody else could confirm (rule H6).
func confirmQuest(ctx context.Context, tx *sql.Tx, id, holder, confirmer string, now time.Time) (rewards.Paid, error) {
	ts := store.Timestamp(now)
	_, err := tx.ExecContext(ctx, `UPDATE task SET done_at = ?, reported_at = COALESCE(reported_at, ?),
		confirmed_by = ?, updated_at = ? WHERE id = ?`, ts, ts, store.NullIfEmpty(confirmer), ts, id)
	if err != nil {
		return rewards.Paid{}, err
	}
	return rewardQuest(ctx, tx, holder, id, now)
}

// rewardQuest pays the holder of a confirmed household quest its size, once,
// and books 20 % on top for the household (rule H7). The holder's coins
// raise no XP, so no level can be reached.
func rewardQuest(ctx context.Context, tx *sql.Tx, holder, id string, now time.Time) (rewards.Paid, error) {
	var points int
	var householdID string
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(points, 0), household_id FROM task WHERE id = ?`, id).
		Scan(&points, &householdID)
	if err != nil {
		return rewards.Paid{}, err
	}
	coins, err := rewards.CreditOnce(ctx, tx, rewards.Credit{
		UserID: holder, Amount: coinsFor(points), Reason: rewards.ReasonHouseholdQuest, TaskID: id,
	}, now)
	if err != nil || coins == 0 {
		return rewards.Paid{}, err
	}
	err = rewards.CreditHousehold(ctx, tx, householdID, id, rewards.HouseholdShareTenths(coins), now)
	return rewards.Paid{Coins: coins}, err
}

// ConfirmQuest lets a member confirm a quest that another member reported
// done. The confirmation is final; the app asks before sending it (rule H5).
func (s *Store) ConfirmQuest(ctx context.Context, a Actor, householdID, id string, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q, err := loadQuest(ctx, tx, householdID, id)
		if err != nil {
			return err
		}
		switch {
		case q.done:
			return ErrQuestConfirmed
		case !q.reported:
			return ErrNotReported
		case q.assignee == a.UserID:
			return ErrOwnQuest
		}
		var allowed bool
		err = tx.QueryRowContext(ctx, `SELECT can_confirm FROM household_member
			WHERE household_id = ? AND user_id = ?`, householdID, a.UserID).Scan(&allowed)
		if err != nil {
			return err
		}
		if !allowed {
			return ErrNoConfirmRight
		}
		_, err = confirmQuest(ctx, tx, id, q.assignee, a.UserID, now)
		return err
	})
}

// SetConfirmRight lets the owner take away or give back a member's right to
// confirm quests (rule H6).
func (s *Store) SetConfirmRight(ctx context.Context, a Actor, householdID, userID string, allowed bool) error {
	if !a.IsOwner {
		return ErrNotQuestOwner
	}
	res, err := s.db.ExecContext(ctx, `UPDATE household_member SET can_confirm = ?
		WHERE household_id = ? AND user_id = ?`, allowed, householdID, userID)
	if err != nil {
		return err
	}
	return requireAffected(res, ErrMemberNotFound)
}

// ReturnUnconfirmedQuests sends quests that waited longer than ConfirmWindow
// back to the household backlog (rule H5). The cleanup job runs it.
func (s *Store) ReturnUnconfirmedQuests(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE task SET assignee_id = NULL, reported_at = NULL, focus_date = NULL, updated_at = ?
		WHERE household_id IS NOT NULL AND done_at IS NULL AND reported_at < ?`,
		store.Timestamp(now), store.Timestamp(now.Add(-ConfirmWindow)))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
