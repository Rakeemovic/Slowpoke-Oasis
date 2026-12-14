package tasks

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// todayTitles returns the titles of the main and quick quests on the day.
func todayTitles(t *testing.T, s *Store, userID, day string) (main, quick []string) {
	t.Helper()
	list, err := s.Today(context.Background(), userID, day, now)
	if err != nil {
		t.Fatal(err)
	}
	main, quick = []string{}, []string{}
	for _, task := range list.Main {
		main = append(main, task.Title)
	}
	for _, task := range list.Quick {
		quick = append(quick, task.Title)
	}
	return main, quick
}

// Today holds at most 3 open main quests; quick quests (XS) are not limited,
// and a done quest frees its place (rules Q12, Q13).
func TestTodayLimit(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	// Created one minute apart, so Today's order (by creation) is clear.
	ids := map[string]string{}
	for i, in := range []NewTask{
		{Title: "a", Points: 3}, {Title: "b", Points: 3}, {Title: "c", Points: 3}, {Title: "d", Points: 3},
		{Title: "quick1", Points: QuickPoints}, {Title: "quick2", Points: QuickPoints}, {Title: "unsized"},
	} {
		in.UserID = "u1"
		ids[in.Title] = create(t, s, in, now.Add(time.Duration(i)*time.Minute))
	}

	for _, title := range []string{"a", "b", "c", "quick1", "quick2"} {
		if err := s.PutOnToday(ctx, "u1", ids[title], today, now); err != nil {
			t.Fatalf("put %s: %v", title, err)
		}
	}
	// Putting a task on Today twice changes nothing.
	if err := s.PutOnToday(ctx, "u1", ids["a"], today, now); err != nil {
		t.Errorf("put a again: %v", err)
	}
	for _, title := range []string{"d", "unsized"} {
		if err := s.PutOnToday(ctx, "u1", ids[title], today, now); !errors.Is(err, ErrTodayFull) {
			t.Errorf("put %s as 4th main quest: err = %v, want ErrTodayFull", title, err)
		}
	}
	main, quick := todayTitles(t, s, "u1", today)
	if !slices.Equal(main, []string{"a", "b", "c"}) || !slices.Equal(quick, []string{"quick1", "quick2"}) {
		t.Errorf("today = %v / %v", main, quick)
	}

	// Done quests stay on Today, after the open ones, and free their place.
	if _, err := s.CompleteTask(ctx, "u1", ids["a"], now); err != nil {
		t.Fatal(err)
	}
	if err := s.PutOnToday(ctx, "u1", ids["d"], today, now); err != nil {
		t.Fatalf("put d after a is done: %v", err)
	}
	if main, _ := todayTitles(t, s, "u1", today); !slices.Equal(main, []string{"b", "c", "d", "a"}) {
		t.Errorf("main = %v, want open b, c, d then done a", main)
	}

	// Reopening a or turning a quick quest into a main quest would make a 4th.
	if err := s.ReopenTask(ctx, "u1", ids["a"], today, now); !errors.Is(err, ErrTodayFull) {
		t.Errorf("reopen a: err = %v, want ErrTodayFull", err)
	}
	if err := s.UpdateTask(ctx, "u1", ids["quick1"], TaskPatch{Today: today, Points: ptr(2)}, now); !errors.Is(err, ErrTodayFull) {
		t.Errorf("quick1 to S: err = %v, want ErrTodayFull", err)
	}
	if err := s.UpdateTask(ctx, "u1", ids["quick1"], TaskPatch{Today: today, Points: ptr(0)}, now); !errors.Is(err, ErrTodayFull) {
		t.Errorf("quick1 without size: err = %v, want ErrTodayFull", err)
	}
	// Changing the size of a main quest, or making it a quick quest, is fine.
	if err := s.UpdateTask(ctx, "u1", ids["b"], TaskPatch{Today: today, Points: ptr(13)}, now); err != nil {
		t.Errorf("b to XXL: %v", err)
	}
	if err := s.UpdateTask(ctx, "u1", ids["c"], TaskPatch{Today: today, Points: ptr(QuickPoints)}, now); err != nil {
		t.Errorf("c to XS: %v", err)
	}
	// c is a quick quest now, so there is room again.
	if err := s.ReopenTask(ctx, "u1", ids["a"], today, now); err != nil {
		t.Errorf("reopen a with room: %v", err)
	}
	if err := s.UpdateTask(ctx, "u1", ids["quick1"], TaskPatch{Points: ptr(2)}, now); !errors.Is(err, ErrInvalidToday) {
		t.Errorf("size change without date: err = %v, want ErrInvalidToday", err)
	}
}

// Only open tasks go on Today; taking one off, deleting it or a new day put it
// back into the backlog (rule Q12).
func TestTodayBacklog(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	id := create(t, s, NewTask{UserID: "u1", Title: "Laundry"}, now)
	done := create(t, s, NewTask{UserID: "u1", Title: "Done"}, now)
	_, _ = s.CompleteTask(ctx, "u1", done, now)

	if err := s.PutOnToday(ctx, "u1", done, today, now); !errors.Is(err, ErrAlreadyDone) {
		t.Errorf("put done task: err = %v, want ErrAlreadyDone", err)
	}
	if err := s.PutOnToday(ctx, "u2", id, today, now); !errors.Is(err, ErrTaskNotFound) {
		t.Errorf("put other user's task: err = %v, want ErrTaskNotFound", err)
	}
	if err := s.PutOnToday(ctx, "u1", id, "5.12.2026", now); !errors.Is(err, ErrInvalidToday) {
		t.Errorf("invalid date: err = %v, want ErrInvalidToday", err)
	}
	if err := s.PutOnToday(ctx, "u1", id, today, now); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetTask(ctx, "u1", id); got.FocusDate != today {
		t.Errorf("focus date = %q, want %s", got.FocusDate, today)
	}
	// The next day the open task is no longer on Today.
	if main, _ := todayTitles(t, s, "u1", "2026-12-06"); len(main) != 0 {
		t.Errorf("tomorrow = %v, want nothing", main)
	}

	if err := s.TakeOffToday(ctx, "u1", id, now); err != nil {
		t.Fatal(err)
	}
	if err := s.TakeOffToday(ctx, "u1", id, now); err != nil {
		t.Errorf("take off twice: %v", err)
	}
	if main, _ := todayTitles(t, s, "u1", today); len(main) != 0 {
		t.Errorf("today after taking off = %v, want nothing", main)
	}

	_ = s.PutOnToday(ctx, "u1", id, today, now)
	_ = s.DeleteTask(ctx, "u1", id, now)
	_ = s.RestoreTask(ctx, "u1", id, now)
	if got, _ := s.GetTask(ctx, "u1", id); got.FocusDate != "" {
		t.Errorf("restored task focus date = %q, want back in the backlog", got.FocusDate)
	}
	if err := s.TakeOffToday(ctx, "u2", id, now); !errors.Is(err, ErrTaskNotFound) {
		t.Errorf("take off other user's task: err = %v, want ErrTaskNotFound", err)
	}
}

func TestCheckDay(t *testing.T) {
	now := time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC)
	for day, want := range map[string]error{
		"2026-12-13": nil,
		"2026-12-14": nil,
		"2026-12-15": nil,
		"2026-12-12": ErrDayOutOfRange,
		"2026-12-16": ErrDayOutOfRange,
		"2026-12-21": ErrDayOutOfRange,
	} {
		if err := CheckDay(day, now); !errors.Is(err, want) {
			t.Errorf("CheckDay(%s) = %v, want %v", day, err, want)
		}
	}
}
