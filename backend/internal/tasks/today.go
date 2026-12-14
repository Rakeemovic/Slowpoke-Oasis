package tasks

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for the Today view.
var (
	ErrInvalidToday = errors.New("date must be the app's current date as YYYY-MM-DD")
	ErrTodayFull    = errors.New("today already has 3 open main quests; move one back to the backlog first")
)

// MaxOpenMainQuests is how many open main quests (tasks that are not quick
// quests) Today holds at once (rule Q13). Quick quests are not limited.
const MaxOpenMainQuests = 3

// TodayList is what Today shows: the main quests and the quick quests put on
// the day, open and done, and the quests of routines (rule Q25).
type TodayList struct {
	Date     string
	Main     []Task
	Quick    []Task
	Routines []Task
	// Streak is the weekly streak in the week of Date (rule Q28).
	Streak Streak
	// WeeklyRest is the weekly rest of Date, without its report (rule Q31).
	WeeklyRest WeeklyRest
}

// taskState is what the rules for Today need to know about a stored task.
type taskState struct {
	categoryID string
	points     int
	focusDate  string
	// routineOn is the day of a routine's quest, empty for other tasks.
	routineOn string
	done      bool
	warden    bool
	// firstStep and firstStepDoneAt are empty when not set (rules Q21, Q22).
	firstStep       string
	firstStepDoneAt string
	// household is the household of a household quest, empty for a personal
	// task; reported is true while such a quest waits for confirmation (H5).
	household string
	reported  bool
}

// loadState reads a task the user holds that is not deleted (rule H3).
func loadState(ctx context.Context, tx *sql.Tx, userID, id string) (taskState, error) {
	var st taskState
	err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(category_id, ''), COALESCE(points, 0), COALESCE(focus_date, ''), COALESCE(routine_on, ''),
		       done_at IS NOT NULL, is_warden, COALESCE(first_step, ''), COALESCE(first_step_done_at, ''),
		       COALESCE(household_id, ''), reported_at IS NOT NULL
		FROM task WHERE id = ? AND holder_id = ? AND deleted_at IS NULL`, id, userID,
	).Scan(&st.categoryID, &st.points, &st.focusDate, &st.routineOn, &st.done, &st.warden, &st.firstStep, &st.firstStepDoneAt, &st.household, &st.reported)
	return st, orNotFound(err, ErrTaskNotFound)
}

// loadPersonal reads like loadState, but refuses a household quest: its
// holder may put it on Today, but changes it only on the household board
// (rule H3).
func loadPersonal(ctx context.Context, tx *sql.Tx, userID, id string) (taskState, error) {
	st, err := loadState(ctx, tx, userID, id)
	if err == nil && st.household != "" {
		return st, ErrHouseholdQuest
	}
	return st, err
}

// checkSizeChange makes sure that an open quick quest on Today only stops
// being one while there is room for another main quest (rule Q13).
func (st taskState) checkSizeChange(ctx context.Context, tx *sql.Tx, userID, id string, points int, today string) error {
	if !store.ValidDate(today) {
		return ErrInvalidToday
	}
	if st.focusDate != today || st.done || st.points != QuickPoints || points == QuickPoints {
		return nil
	}
	return checkTodayRoom(ctx, tx, userID, id, today)
}

// checkTodayRoom fails with ErrTodayFull if Today already holds the most
// open main quests, not counting the task id itself (rule Q13). It runs in
// the transaction that makes the change, so two requests cannot both take
// the last place.
func checkTodayRoom(ctx context.Context, tx *sql.Tx, userID, id, today string) error {
	return checkRoom(ctx, tx, userID, id, today, 1)
}

// checkRoomFor is checkTodayRoom for adding several main quests at once.
func checkRoomFor(ctx context.Context, tx *sql.Tx, userID, today string, adding int) error {
	return checkRoom(ctx, tx, userID, "", today, adding)
}

// checkRoom fails with ErrTodayFull if adding more main quests to the open
// ones on Today, apart from the task except, would pass the limit (rule Q13).
// A reported household quest frees its place like a done one (rule H5).
func checkRoom(ctx context.Context, tx *sql.Tx, userID, except, today string, adding int) error {
	var open int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM task
		WHERE holder_id = ? AND focus_date = ? AND id <> ?
		  AND done_at IS NULL AND reported_at IS NULL AND deleted_at IS NULL AND COALESCE(points, 0) <> ?`,
		userID, today, except, QuickPoints,
	).Scan(&open); err != nil {
		return err
	}
	if open+adding > MaxOpenMainQuests {
		return ErrTodayFull
	}
	return nil
}

// PutOnToday puts an open task of the user on Today (rule Q12). Only the
// app's current date is possible; a main quest must fit into the limit
// (rule Q13). A task that is already on Today stays as it is.
func (s *Store) PutOnToday(ctx context.Context, userID, id, today string, now time.Time) error {
	if !store.ValidDate(today) {
		return ErrInvalidToday
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		st, err := loadState(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if st.done {
			return ErrAlreadyDone
		}
		if st.routineOn != "" {
			return ErrRoutineOccurrence
		}
		if st.focusDate == today {
			return nil
		}
		if st.points != QuickPoints {
			if err := checkTodayRoom(ctx, tx, userID, id, today); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE task SET focus_date = ?, updated_at = ? WHERE id = ? AND holder_id = ?`,
			today, store.Timestamp(now), id, userID)
		return err
	})
}

// TakeOffToday puts a task of the user back into the backlog (rule Q12). A
// task that is on no day stays as it is.
func (s *Store) TakeOffToday(ctx context.Context, userID, id string, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		st, err := loadState(ctx, tx, userID, id)
		if err != nil || st.focusDate == "" {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE task SET focus_date = NULL, updated_at = ? WHERE id = ? AND holder_id = ?`,
			store.Timestamp(now), id, userID)
		return err
	})
}

// Today returns the user's tasks on the given day, the app's current date
// (rule Q14): main quests and quick quests, each open ones first, then in the
// order they were created. It first generates the quests of the user's
// routines for this week (rule Q24) and lists them on their own (rule Q25):
// open ones of this week up to today, and today's, done or not.
func (s *Store) Today(ctx context.Context, userID, today string, now time.Time) (TodayList, error) {
	day, err := time.Parse(time.DateOnly, today)
	if err != nil || !store.ValidDate(today) {
		return TodayList{}, ErrInvalidToday
	}
	if err := s.inTx(ctx, func(tx *sql.Tx) error {
		return generateOccurrences(ctx, tx, userID, today, now)
	}); err != nil {
		return TodayList{}, err
	}
	list := TodayList{Date: today, Main: []Task{}, Quick: []Task{}}
	onToday, err := s.queryTasks(ctx, `SELECT `+taskColumns+` FROM task t
		WHERE t.holder_id = ? AND t.focus_date = ? AND t.deleted_at IS NULL
		ORDER BY t.done_at IS NOT NULL, t.created_at, t.id`, userID, today)
	if err != nil {
		return TodayList{}, err
	}
	for _, t := range onToday {
		if t.Points == QuickPoints {
			list.Quick = append(list.Quick, t)
		} else {
			list.Main = append(list.Main, t)
		}
	}
	list.Routines, err = s.queryTasks(ctx, `SELECT `+taskColumns+` FROM task t
		WHERE t.holder_id = ? AND t.routine_id IS NOT NULL AND t.deleted_at IS NULL
		  AND t.routine_on BETWEEN ? AND ? AND (t.done_at IS NULL OR t.routine_on = ?)
		ORDER BY t.done_at IS NOT NULL, t.routine_on, t.created_at, t.id`,
		userID, mondayOf(day).Format(time.DateOnly), today, today)
	if err != nil {
		return TodayList{}, err
	}
	list.Streak, err = s.Streak(ctx, userID, today)
	if err != nil {
		return TodayList{}, err
	}
	list.WeeklyRest, err = loadWeeklyRest(ctx, s.db, userID, today)
	return list, err
}

// queryTasks runs a query over taskColumns and returns the tasks, never nil.
func (s *Store) queryTasks(ctx context.Context, query string, args ...any) ([]Task, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		var t Task
		if err := rows.Scan(t.scanTargets()...); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// MaxDaySkew is how many days the app's date may be away from the server's:
// time zones span UTC−12 to UTC+14, so a real device is never further off.
const MaxDaySkew = 1

// ErrDayOutOfRange is returned for an app date further than MaxDaySkew from
// the server's date (rule Q34).
var ErrDayOutOfRange = errors.New("the date is more than a day away from the server's date; check the device's date and time")

// CheckDay rejects an app date (YYYY-MM-DD, already validated) that is more
// than MaxDaySkew days from now's date, so a client cannot move the day ahead
// to collect coins early (rule Q34).
func CheckDay(day string, now time.Time) error {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return err
	}
	server, _ := time.Parse(time.DateOnly, now.Format(time.DateOnly))
	if days := d.Sub(server).Hours() / 24; days > MaxDaySkew || days < -MaxDaySkew {
		return ErrDayOutOfRange
	}
	return nil
}
