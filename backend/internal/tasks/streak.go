package tasks

import (
	"context"
	"database/sql"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/rewards"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Streak is the weekly streak of a user in the week of a given day (rules
// Q28-Q30): Weeks done in a row, whether the user rests this week and
// whether this week is done already.
type Streak struct {
	Weeks    int
	Resting  bool
	WeekDone bool
}

// schedule says on which days a routine has a quest (rules Q23, Q24).
type schedule struct {
	id         string
	mask       int
	everyOther bool
	start      time.Time
	// until is the first day without quests, the day the routine was
	// archived; zero while it is active.
	until time.Time
}

// scheduleOf is the schedule of an active routine.
func scheduleOf(r Routine) (schedule, error) {
	start, err := time.Parse(time.DateOnly, r.StartsOn)
	if err != nil {
		return schedule{}, err
	}
	mask, err := weekdayMask(r.Weekdays)
	return schedule{id: r.ID, mask: mask, everyOther: r.EveryOtherWeek, start: start}, err
}

// dueOn reports whether the routine has a quest on day.
func (s schedule) dueOn(day time.Time) bool {
	if day.Before(s.start) || (!s.until.IsZero() && !day.Before(s.until)) || s.mask&(1<<(isoWeekday(day)-1)) == 0 {
		return false
	}
	if !s.everyOther {
		return true
	}
	// Whole weeks between both Mondays; odd ones are skipped every other week.
	weeks := int(mondayOf(day).Sub(mondayOf(s.start)).Hours()/24) / 7
	return weeks%2 == 0
}

// weekResult is how a week counts for the streak.
type weekResult int

const (
	// weekPaused neither counts nor breaks the streak: a rest week that is
	// not done, or a week without any routine quest (rule Q29).
	weekPaused weekResult = iota
	weekDone
	weekMissed
)

// streakHistory is what the streak is computed from: all routines of the
// user, their done quests and the rest weeks.
type streakHistory struct {
	schedules []schedule
	// done holds "<routine id>|<day>" of every done quest that is not deleted.
	done map[string]bool
	// resting holds the Mondays of the rest weeks.
	resting map[string]bool
	// first is the Monday of the earliest routine start.
	first time.Time
}

// queryer is the part of *sql.DB and *sql.Tx that reads rows.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// loadStreakHistory reads the streak history of a user.
// shortcut: reads every routine quest of the user ever done; fine for years
// of daily routines, page by week if it ever gets slow.
func loadStreakHistory(ctx context.Context, q queryer, userID string) (streakHistory, error) {
	h := streakHistory{done: map[string]bool{}, resting: map[string]bool{}}
	err := eachRow(ctx, q, func(rows *sql.Rows) error {
		var s schedule
		var start, until string
		if err := rows.Scan(&s.id, &s.mask, &s.everyOther, &start, &until); err != nil {
			return err
		}
		var err error
		if s.start, err = time.Parse(time.DateOnly, start); err != nil {
			return err
		}
		if until != "" {
			// The UTC day of archiving; at most the archiving day itself is off.
			if s.until, err = time.Parse(time.DateOnly, until); err != nil {
				return err
			}
		}
		if monday := mondayOf(s.start); h.first.IsZero() || monday.Before(h.first) {
			h.first = monday
		}
		h.schedules = append(h.schedules, s)
		return nil
	}, `SELECT id, weekdays, every_other_week, starts_on, COALESCE(substr(archived_at, 1, 10), '')
		FROM routine WHERE user_id = ?`, userID)
	if err != nil {
		return h, err
	}
	err = eachRow(ctx, q, func(rows *sql.Rows) error {
		var id, day string
		err := rows.Scan(&id, &day)
		h.done[id+"|"+day] = true
		return err
	}, `SELECT routine_id, routine_on FROM task
		WHERE user_id = ? AND routine_id IS NOT NULL AND done_at IS NOT NULL AND deleted_at IS NULL`, userID)
	if err != nil {
		return h, err
	}
	err = eachRow(ctx, q, func(rows *sql.Rows) error {
		var monday string
		err := rows.Scan(&monday)
		h.resting[monday] = true
		return err
	}, `SELECT week_of FROM rest_week WHERE user_id = ?`, userID)
	return h, err
}

// eachRow runs query and calls scan for each row.
func eachRow(ctx context.Context, q queryer, scan func(*sql.Rows) error, query string, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// week tells how the week starting on monday counts (rules Q28, Q29): done
// when every routine quest of the whole week is done.
func (h streakHistory) week(monday time.Time) weekResult {
	expected := false
	for _, s := range h.schedules {
		for d := monday; d.Before(monday.AddDate(0, 0, 7)); d = d.AddDate(0, 0, 1) {
			if !s.dueOn(d) {
				continue
			}
			expected = true
			if !h.done[s.id+"|"+d.Format(time.DateOnly)] {
				if h.resting[monday.Format(time.DateOnly)] {
					return weekPaused
				}
				return weekMissed
			}
		}
	}
	if !expected {
		return weekPaused
	}
	return weekDone
}

// weeks is the streak in the week starting on monday: the done weeks before
// it back to the last missed one, paused weeks skipped, plus this week once
// it is done. This week never breaks the streak while it runs.
func (h streakHistory) weeks(monday time.Time) int {
	if len(h.schedules) == 0 {
		return 0
	}
	n := 0
	if h.week(monday) == weekDone {
		n++
	}
	for w := monday.AddDate(0, 0, -7); !w.Before(h.first); w = w.AddDate(0, 0, -7) {
		switch h.week(w) {
		case weekDone:
			n++
		case weekMissed:
			return n
		}
	}
	return n
}

// Streak computes the user's streak in the week of today (rule Q28).
func (s *Store) Streak(ctx context.Context, userID, today string) (Streak, error) {
	day, err := time.Parse(time.DateOnly, today)
	if err != nil || !store.ValidDate(today) {
		return Streak{}, ErrInvalidToday
	}
	h, err := loadStreakHistory(ctx, s.db, userID)
	if err != nil {
		return Streak{}, err
	}
	monday := mondayOf(day)
	return Streak{
		Weeks:    h.weeks(monday),
		Resting:  h.resting[monday.Format(time.DateOnly)],
		WeekDone: h.week(monday) == weekDone,
	}, nil
}

// SetResting marks the week of today as a rest week or takes the mark off
// (rule Q29).
func (s *Store) SetResting(ctx context.Context, userID, today string, resting bool) error {
	day, err := time.Parse(time.DateOnly, today)
	if err != nil || !store.ValidDate(today) {
		return ErrInvalidToday
	}
	query := `DELETE FROM rest_week WHERE user_id = ? AND week_of = ?`
	if resting {
		query = `INSERT INTO rest_week (user_id, week_of) VALUES (?, ?) ON CONFLICT DO NOTHING`
	}
	_, err = s.db.ExecContext(ctx, query, userID, mondayOf(day).Format(time.DateOnly))
	return err
}

// rewardStreak pays the streak bonus once the quest of a routine on day was
// the last open one of its week (rule Q30): streak weeks in coins, at most
// rewards.MaxStreakBonus, once per week. day is empty for other tasks.
func rewardStreak(ctx context.Context, tx *sql.Tx, userID, day string, now time.Time) (int, error) {
	if day == "" {
		return 0, nil
	}
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return 0, err
	}
	h, err := loadStreakHistory(ctx, tx, userID)
	if err != nil {
		return 0, err
	}
	monday := mondayOf(d)
	if h.week(monday) != weekDone {
		return 0, nil
	}
	return rewards.CreditOnce(ctx, tx, rewards.Credit{
		UserID: userID, Amount: min(h.weeks(monday), rewards.MaxStreakBonus),
		Reason: rewards.ReasonStreakBonus, WeekOf: monday.Format(time.DateOnly),
	}, now)
}
