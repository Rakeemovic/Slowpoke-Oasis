package tasks

import (
	"context"
	"testing"
)

// doRoutineDay loads Today on day and checks off every open routine quest of
// that day; it returns the streak bonus the last one paid.
func doRoutineDay(t *testing.T, s *Store, day string) int {
	t.Helper()
	ctx := context.Background()
	list, err := s.Today(ctx, "u1", day, now)
	if err != nil {
		t.Fatal(err)
	}
	bonus := 0
	for _, task := range list.Routines {
		if task.RoutineOn != day || task.DoneAt != "" {
			continue
		}
		paid, err := s.CompleteTask(ctx, "u1", task.ID, now)
		if err != nil {
			t.Fatal(err)
		}
		bonus = paid.StreakBonus
	}
	return bonus
}

func streakOn(t *testing.T, s *Store, day string) Streak {
	t.Helper()
	st, err := s.Streak(context.Background(), "u1", day)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// Saturdays from 2026-11-14 on: one quest per week.
const firstSaturday = "2026-11-14"

func TestStreakGrowsAndRestartsAfterAMissedWeek(t *testing.T) {
	_, s := setup(t)
	createRoutine(t, s, NewRoutine{Title: "Water plants", Weekdays: []int{6}, StartsOn: firstSaturday})
	if got := doRoutineDay(t, s, "2026-11-14"); got != 1 {
		t.Errorf("bonus in week 1 = %d, want 1", got)
	}
	if got := doRoutineDay(t, s, "2026-11-21"); got != 2 {
		t.Errorf("bonus in week 2 = %d, want 2", got)
	}
	// The week of 2026-11-28 is missed: the streak starts again (rule Q28).
	if got := doRoutineDay(t, s, "2026-12-05"); got != 1 {
		t.Errorf("bonus after a missed week = %d, want 1", got)
	}
	if st := streakOn(t, s, "2026-12-05"); st.Weeks != 1 || !st.WeekDone {
		t.Errorf("streak = %+v, want 1 week, this week done", st)
	}
}

func TestRestWeekPausesTheStreak(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	createRoutine(t, s, NewRoutine{Title: "Water plants", Weekdays: []int{6}, StartsOn: firstSaturday})
	doRoutineDay(t, s, "2026-11-14")
	doRoutineDay(t, s, "2026-11-21")
	// Resting in the week of 2026-11-28, set on its Wednesday (rule Q29).
	if err := s.SetResting(ctx, "u1", "2026-11-25", true); err != nil {
		t.Fatal(err)
	}
	if st := streakOn(t, s, "2026-11-28"); !st.Resting || st.Weeks != 2 {
		t.Errorf("streak = %+v, want resting with 2 weeks", st)
	}
	if got := doRoutineDay(t, s, "2026-12-05"); got != 3 {
		t.Errorf("bonus after a rest week = %d, want 3", got)
	}
	// Taking the rest week back makes it a missed week again.
	if err := s.SetResting(ctx, "u1", "2026-11-28", false); err != nil {
		t.Fatal(err)
	}
	if st := streakOn(t, s, "2026-12-05"); st.Weeks != 1 || st.Resting {
		t.Errorf("streak = %+v, want 1 week, not resting", st)
	}
}

func TestDoneRestWeekCounts(t *testing.T) {
	_, s := setup(t)
	createRoutine(t, s, NewRoutine{Title: "Water plants", Weekdays: []int{6}, StartsOn: firstSaturday})
	doRoutineDay(t, s, "2026-11-14")
	if err := s.SetResting(context.Background(), "u1", "2026-11-21", true); err != nil {
		t.Fatal(err)
	}
	if got := doRoutineDay(t, s, "2026-11-21"); got != 2 {
		t.Errorf("bonus of a done rest week = %d, want 2", got)
	}
}

func TestStreakBonusComesWithTheLastQuestOfTheWeekOnce(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	// Friday and Saturday of the week of 2026-11-30.
	createRoutine(t, s, NewRoutine{Title: "Stretch", Weekdays: []int{5, 6}, StartsOn: "2026-11-30"})
	if got := doRoutineDay(t, s, "2026-12-04"); got != 0 {
		t.Errorf("bonus on Friday = %d, want 0 (Saturday is still ahead)", got)
	}
	// A running week does not break the streak, nor count yet.
	if st := streakOn(t, s, "2026-12-04"); st.Weeks != 0 || st.WeekDone {
		t.Errorf("streak = %+v, want 0 weeks, not done", st)
	}
	if got := doRoutineDay(t, s, "2026-12-05"); got != 1 {
		t.Errorf("bonus on Saturday = %d, want 1", got)
	}
	// Opened and checked off again: no second bonus for the week (rule Q30).
	list, _ := s.Today(ctx, "u1", "2026-12-05", now)
	saturday := list.Routines[0]
	if err := s.ReopenTask(ctx, "u1", saturday.ID, "2026-12-05", now); err != nil {
		t.Fatal(err)
	}
	if paid, err := s.CompleteTask(ctx, "u1", saturday.ID, now); err != nil || paid.StreakBonus != 0 {
		t.Errorf("second completion paid %+v (%v), want no streak bonus", paid, err)
	}
}

func TestStreakBonusIsCappedAtFive(t *testing.T) {
	_, s := setup(t)
	createRoutine(t, s, NewRoutine{Title: "Water plants", Weekdays: []int{6}, StartsOn: "2026-10-03"})
	got := 0
	for _, day := range []string{"2026-10-03", "2026-10-10", "2026-10-17", "2026-10-24", "2026-10-31", "2026-11-07"} {
		got = doRoutineDay(t, s, day)
	}
	if got != 5 {
		t.Errorf("bonus in week 6 = %d, want 5", got)
	}
	if st := streakOn(t, s, "2026-11-07"); st.Weeks != 6 {
		t.Errorf("streak = %d weeks, want 6", st.Weeks)
	}
}

func TestWeekWithoutRoutineQuestsPausesTheStreak(t *testing.T) {
	_, s := setup(t)
	createRoutine(t, s, NewRoutine{Title: "Clean windows", Weekdays: []int{6}, EveryOtherWeek: true, StartsOn: firstSaturday})
	doRoutineDay(t, s, "2026-11-14")
	// The week of 2026-11-21 has no quest of it (rule Q29).
	if got := doRoutineDay(t, s, "2026-11-28"); got != 2 {
		t.Errorf("bonus after a week off = %d, want 2", got)
	}
}
