package tasks

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/rewards"
)

// 2026-12-05, the tests' today, is a Saturday; its week starts on 2026-11-30.

func createRoutine(t *testing.T, s *Store, in NewRoutine) string {
	t.Helper()
	if in.UserID == "" {
		in.UserID = "u1"
	}
	id, err := s.CreateRoutine(context.Background(), in, now)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// routineDays returns the days of the routine quests Today lists, open ones
// marked with a trailing "o".
func routineDays(t *testing.T, s *Store, day string) []string {
	t.Helper()
	list, err := s.Today(context.Background(), "u1", day, now)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, task := range list.Routines {
		mark := ""
		if task.DoneAt == "" {
			mark = "o"
		}
		out = append(out, task.RoutineOn+mark)
	}
	return out
}

func sameDays(t *testing.T, got []string, want ...string) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("routine quests = %v, want %v", got, want)
	}
}

func TestRoutineQuestsAreGeneratedOnceUpToToday(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	// Monday, Wednesday and Saturday, starting on Wednesday: no quest for the
	// Monday before the start, none for Sunday ahead (rule Q24).
	id := createRoutine(t, s, NewRoutine{Title: "Water plants", Points: 2, Weekdays: []int{1, 3, 6}, StartsOn: "2026-12-02"})
	sameDays(t, routineDays(t, s, today), "2026-12-02o", "2026-12-05o")
	// Loading Today again adds nothing.
	sameDays(t, routineDays(t, s, today), "2026-12-02o", "2026-12-05o")

	list, _ := s.Today(ctx, "u1", today, now)
	wednesday, saturday := list.Routines[0], list.Routines[1]
	if wednesday.RoutineID != id || wednesday.Title != "Water plants" || wednesday.Points != 2 {
		t.Errorf("quest = %+v, want a copy of the routine", wednesday)
	}
	// Q25: a quest of an earlier day can still be checked off this week and
	// pays like any quest; then only today's stays listed.
	if got := completeTask(t, s, wednesday.ID); got != 2 {
		t.Errorf("paid %d, want 2", got)
	}
	completeTask(t, s, saturday.ID)
	sameDays(t, routineDays(t, s, today), "2026-12-05")
	// 2 + 2, and 1 streak bonus: both quests of the week are done (rule Q30).
	if sum, _ := rewards.New(s.db).Summary(ctx, "u1"); sum.XP != 5 {
		t.Errorf("XP = %d, want 5", sum.XP)
	}

	// Next week: last week's quests are gone from Today, Monday's is new.
	sameDays(t, routineDays(t, s, "2026-12-07"), "2026-12-07o")
}

func TestMissedRoutineQuestsHideAfterTheirWeek(t *testing.T) {
	_, s := setup(t)
	createRoutine(t, s, NewRoutine{Title: "Stretch", Weekdays: []int{1, 2, 3, 4, 5, 6, 7}, StartsOn: "2026-12-04"})
	sameDays(t, routineDays(t, s, today), "2026-12-04o", "2026-12-05o")
	// Sunday of the same week: both missed ones are still there.
	sameDays(t, routineDays(t, s, "2026-12-06"), "2026-12-04o", "2026-12-05o", "2026-12-06o")
	// Monday: quietly gone, only the new day (rule Q25).
	sameDays(t, routineDays(t, s, "2026-12-07"), "2026-12-07o")
}

func TestRoutineEveryOtherWeek(t *testing.T) {
	_, s := setup(t)
	createRoutine(t, s, NewRoutine{Title: "Clean windows", Weekdays: []int{1}, EveryOtherWeek: true, StartsOn: "2026-11-30"})
	sameDays(t, routineDays(t, s, "2026-11-30"), "2026-11-30o")
	sameDays(t, routineDays(t, s, "2026-12-07"))
	sameDays(t, routineDays(t, s, "2026-12-14"), "2026-12-14o")
}

func TestRoutineQuestsStayOutOfBacklogAndDoors(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	createRoutine(t, s, NewRoutine{Title: "Journal", Weekdays: []int{6}, StartsOn: today})
	list, _ := s.Today(ctx, "u1", today, now)
	quest := list.Routines[0].ID

	// Q26: not in the backlog, not on a door.
	backlog, err := s.ListTasks(ctx, ListFilter{UserID: "u1"})
	if err != nil || len(backlog) != 0 {
		t.Errorf("backlog = %v (%v), want empty", backlog, err)
	}
	if err := s.PutOnToday(ctx, "u1", quest, today, now); !errors.Is(err, ErrRoutineOccurrence) {
		t.Errorf("put on a door: %v, want ErrRoutineOccurrence", err)
	}
	// A deleted quest does not come back (rule Q24).
	if err := s.DeleteTask(ctx, "u1", quest, now); err != nil {
		t.Fatal(err)
	}
	sameDays(t, routineDays(t, s, today))
}

func TestChangingAndArchivingARoutine(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	id := createRoutine(t, s, NewRoutine{Title: "Tidy up", Weekdays: []int{5, 6}, StartsOn: "2026-12-04"})
	sameDays(t, routineDays(t, s, today), "2026-12-04o", "2026-12-05o")

	// Q24: a change only affects quests generated later.
	title := "Tidy the desk"
	if err := s.UpdateRoutine(ctx, "u1", id, RoutinePatch{Title: &title, Today: today}, now); err != nil {
		t.Fatal(err)
	}
	list, _ := s.Today(ctx, "u1", today, now)
	if list.Routines[0].Title != "Tidy up" {
		t.Errorf("existing quest renamed to %q", list.Routines[0].Title)
	}

	// Q27: archiving removes this week's open quests and stops new ones.
	archived := true
	if err := s.UpdateRoutine(ctx, "u1", id, RoutinePatch{Archived: &archived, Today: today}, now); err != nil {
		t.Fatal(err)
	}
	sameDays(t, routineDays(t, s, today))
	sameDays(t, routineDays(t, s, "2026-12-11"))
	r, err := s.GetRoutine(ctx, "u1", id)
	if err != nil || !r.Archived || r.Title != title {
		t.Errorf("routine = %+v (%v), want archived and renamed", r, err)
	}
	if _, err := s.GetRoutine(ctx, "u2", id); !errors.Is(err, ErrRoutineNotFound) {
		t.Errorf("other user: %v, want ErrRoutineNotFound", err)
	}
}

func TestRoutineRules(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	for _, days := range [][]int{nil, {0}, {8}} {
		if _, err := s.CreateRoutine(ctx, NewRoutine{UserID: "u1", Title: "x", Weekdays: days, StartsOn: today}, now); !errors.Is(err, ErrInvalidWeekdays) {
			t.Errorf("weekdays %v: %v, want ErrInvalidWeekdays", days, err)
		}
	}
	if _, err := s.CreateRoutine(ctx, NewRoutine{UserID: "u1", Title: " ", Weekdays: []int{1}, StartsOn: today}, now); !errors.Is(err, ErrInvalidTitle) {
		t.Errorf("empty title: %v, want ErrInvalidTitle", err)
	}
	// Q23: at most 50 active routines; archived ones do not count.
	var last string
	for i := range maxActiveRoutines {
		last = createRoutine(t, s, NewRoutine{Title: fmt.Sprint("R", i), Weekdays: []int{1}, StartsOn: today})
	}
	if _, err := s.CreateRoutine(ctx, NewRoutine{UserID: "u1", Title: "One more", Weekdays: []int{1}, StartsOn: today}, now); !errors.Is(err, ErrRoutineLimit) {
		t.Errorf("51st routine: %v, want ErrRoutineLimit", err)
	}
	archived := true
	if err := s.UpdateRoutine(ctx, "u1", last, RoutinePatch{Archived: &archived, Today: today}, now); err != nil {
		t.Fatal(err)
	}
	createRoutine(t, s, NewRoutine{Title: "One more", Weekdays: []int{1}, StartsOn: today})
	archived = false
	if err := s.UpdateRoutine(ctx, "u1", last, RoutinePatch{Archived: &archived, Today: today}, now); !errors.Is(err, ErrRoutineLimit) {
		t.Errorf("unarchive at the limit: %v, want ErrRoutineLimit", err)
	}
}
