package tasks

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for household quests.
var (
	ErrHouseholdCategory = errors.New("household quests have no category")
	ErrNotQuestCreator   = errors.New("only the quest's creator or the household owner may change it")
	ErrNotQuestOwner     = errors.New("only the household owner may do this")
)

// Actor is the household member acting on the board. IsOwner is true for the
// household's owner.
type Actor struct {
	UserID  string
	IsOwner bool
}

// mayChange reports whether the actor may edit or delete a quest created by
// createdBy: its creator and the owner may (rule H1).
func (a Actor) mayChange(createdBy string) bool {
	return a.IsOwner || a.UserID == createdBy
}

// questState is what changes to a household quest need to know.
type questState struct {
	taskState
	createdBy string
	assignee  string
}

// loadQuest reads a household quest that is not deleted; quests of other
// households are not found.
func loadQuest(ctx context.Context, tx *sql.Tx, householdID, id string) (questState, error) {
	var q questState
	err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(points, 0), COALESCE(focus_date, ''), done_at IS NOT NULL, user_id, COALESCE(assignee_id, ''),
		       reported_at IS NOT NULL
		FROM task WHERE id = ? AND household_id = ? AND deleted_at IS NULL`, id, householdID,
	).Scan(&q.points, &q.focusDate, &q.done, &q.createdBy, &q.assignee, &q.reported)
	q.household = householdID
	return q, orNotFound(err, ErrTaskNotFound)
}

// GetHouseholdQuest returns a quest of the household that is not deleted.
func (s *Store) GetHouseholdQuest(ctx context.Context, householdID, id string) (Task, error) {
	var t Task
	err := s.db.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM task t
		WHERE t.id = ? AND t.household_id = ? AND t.deleted_at IS NULL`, id, householdID,
	).Scan(t.scanTargets()...)
	return t, orNotFound(err, ErrTaskNotFound)
}

// UpdateHouseholdQuest changes a quest of the household. Only its creator
// and the owner may (rule H1); a household quest gets no category. A quest
// on its holder's Today must still fit into the limit there (rule Q13).
func (s *Store) UpdateHouseholdQuest(ctx context.Context, a Actor, householdID, id string, p TaskPatch, now time.Time) error {
	if p.CategoryID != nil && *p.CategoryID != "" {
		return ErrHouseholdCategory
	}
	sets, args, err := taskChanges(p)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q, err := loadQuest(ctx, tx, householdID, id)
		if err != nil {
			return err
		}
		if !a.mayChange(q.createdBy) {
			return ErrNotQuestCreator
		}
		if q.reported {
			return ErrQuestReported
		}
		if p.Points != nil {
			if err := q.checkSizeChange(ctx, tx, q.assignee, id, *p.Points, p.Today); err != nil {
				return err
			}
		}
		if len(sets) == 0 {
			return nil
		}
		sets, args = append(sets, "updated_at = ?"), append(args, store.Timestamp(now))
		_, err = tx.ExecContext(ctx,
			`UPDATE task SET `+strings.Join(sets, ", ")+` WHERE id = ?`, append(args, id)...)
		return err
	})
}

// DeleteHouseholdQuest soft-deletes a quest of the household (rule Q7); only
// its creator and the owner may (rule H1). It leaves its holder's Today.
func (s *Store) DeleteHouseholdQuest(ctx context.Context, a Actor, householdID, id string, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q, err := loadQuest(ctx, tx, householdID, id)
		if err != nil {
			return err
		}
		if !a.mayChange(q.createdBy) {
			return ErrNotQuestCreator
		}
		if q.reported {
			return ErrQuestReported
		}
		ts := store.Timestamp(now)
		_, err = tx.ExecContext(ctx,
			`UPDATE task SET deleted_at = ?, focus_date = NULL, updated_at = ? WHERE id = ?`, ts, ts, id)
		return err
	})
}

// Errors for taking and assigning household quests.
var (
	ErrQuestTaken       = errors.New("another member holds this quest")
	ErrQuestReported    = errors.New("this quest is waiting for confirmation")
	ErrNotQuestHolder   = errors.New("only the member who holds this quest may give it back")
	ErrAssigneeNotFound = errors.New("the assignee is not a member of this household")
)

// openQuest loads a household quest that may change hands: open and not
// reported done yet (rule H2).
func openQuest(ctx context.Context, tx *sql.Tx, householdID, id string) (questState, error) {
	q, err := loadQuest(ctx, tx, householdID, id)
	if err != nil {
		return q, err
	}
	if q.done {
		return q, ErrAlreadyDone
	}
	if q.reported {
		return q, ErrQuestReported
	}
	return q, nil
}

// setHolder stores the new holder of a quest, or none for the backlog. The
// quest leaves the old holder's Today (rule H2).
func setHolder(ctx context.Context, tx *sql.Tx, id, holder string, now time.Time) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE task SET assignee_id = ?, focus_date = NULL, updated_at = ? WHERE id = ?`,
		store.NullIfEmpty(holder), store.Timestamp(now), id)
	return err
}

// TakeQuest lets a member pull a quest from the household backlog; there is
// no limit on how many a member holds (rule H2).
func (s *Store) TakeQuest(ctx context.Context, a Actor, householdID, id string, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q, err := openQuest(ctx, tx, householdID, id)
		if err != nil {
			return err
		}
		if q.assignee == a.UserID {
			return nil
		}
		if q.assignee != "" {
			return ErrQuestTaken
		}
		return setHolder(ctx, tx, id, a.UserID, now)
	})
}

// AssignQuest lets the owner push an open quest to a member, also one that
// another member holds (rule H2).
func (s *Store) AssignQuest(ctx context.Context, a Actor, householdID, id, assignee string, now time.Time) error {
	if !a.IsOwner {
		return ErrNotQuestOwner
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q, err := openQuest(ctx, tx, householdID, id)
		if err != nil {
			return err
		}
		var member bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (
			SELECT 1 FROM household_member WHERE household_id = ? AND user_id = ?)`, householdID, assignee).Scan(&member)
		if err != nil {
			return err
		}
		if !member {
			return ErrAssigneeNotFound
		}
		if q.assignee == assignee {
			return nil
		}
		return setHolder(ctx, tx, id, assignee, now)
	})
}

// GiveBackQuest lets the holder reject an assigned quest or give back a
// pulled one: it returns to the household backlog (rule H2).
func (s *Store) GiveBackQuest(ctx context.Context, a Actor, householdID, id string, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q, err := openQuest(ctx, tx, householdID, id)
		if err != nil {
			return err
		}
		if q.assignee != a.UserID {
			return ErrNotQuestHolder
		}
		return setHolder(ctx, tx, id, "", now)
	})
}
