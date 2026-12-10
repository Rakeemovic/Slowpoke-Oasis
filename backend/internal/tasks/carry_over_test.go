package tasks

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// putOn creates a task and puts it on the given day.
func putOn(t *testing.T, s *Store, title string, points int, day string, created time.Time) string {
	t.Helper()
	id := create(t, s, NewTask{UserID: "u1", Title: title, Points: points}, created)
	if err := s.PutOnToday(context.Background(), "u1", id, day, created); err != nil {
		t.Fatalf("put %s on %s: %v", title, day, err)
	}
	return id
}

func offerTitles(t *testing.T, s *Store, today string) (string, []string) {
	t.Helper()
	offer, err := s.CarryOverFor(context.Background(), "u1", today)
	if err != nil {
		t.Fatal(err)
	}
	titles := []string{}
	for _, task := range offer.Tasks {
		titles = append(titles, task.Title)
	}
	return offer.Date, titles
}

// Today offers the open quests of the most recent earlier day that still has
// some; answering puts the picked ones on Today and every other open quest of
// earlier days into the backlog, so the offer is gone (rule Q15).
func TestCarryOver(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	at := func(i int) time.Time { return now.Add(time.Duration(i) * time.Minute) }
	putOn(t, s, "thursday", 3, "2026-12-03", at(0))
	a := putOn(t, s, "a", 3, "2026-12-04", at(1))
	b := putOn(t, s, "b", 5, "2026-12-04", at(2))
	q := putOn(t, s, "q", QuickPoints, "2026-12-04", at(3))
	done := putOn(t, s, "done", 2, "2026-12-04", at(4))
	_, _ = s.CompleteTask(ctx, "u1", done, now)
	// Today already holds two open main quests, so one more fits.
	putOn(t, s, "today1", 2, today, at(5))
	putOn(t, s, "today2", 2, today, at(6))

	// After the weekend (Saturday and Sunday without quests) Friday is offered.
	day, titles := offerTitles(t, s, today)
	if day != "2026-12-04" || !slices.Equal(titles, []string{"a", "b", "q"}) {
		t.Fatalf("offer = %s %v, want Friday's open a, b, q", day, titles)
	}

	tests := []struct {
		name   string
		from   string
		picked []string
		want   error
	}{
		{"two main quests do not fit", "2026-12-04", []string{a, b, q}, ErrTodayFull},
		{"outdated day", "2026-12-03", []string{a}, ErrCarryOverChanged},
		{"done task", "2026-12-04", []string{done}, ErrNotCarriedOver},
		{"other day's task", "2026-12-04", []string{"nope"}, ErrNotCarriedOver},
		{"invalid date", "2026-12-04", nil, ErrInvalidToday},
	}
	for _, tt := range tests {
		day := today
		if tt.want == ErrInvalidToday {
			day = "5.12.2026"
		}
		if err := s.AnswerCarryOver(ctx, "u1", tt.from, day, tt.picked, now); !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
	}
	// Nothing changed by the refused answers.
	if day, titles := offerTitles(t, s, today); day != "2026-12-04" || len(titles) != 3 {
		t.Errorf("offer after refused answers = %s %v", day, titles)
	}

	// a and q (picked twice) go on Today, b back into the backlog.
	if err := s.AnswerCarryOver(ctx, "u1", "2026-12-04", today, []string{a, q, q}, now); err != nil {
		t.Fatal(err)
	}
	main, quick := todayTitles(t, s, "u1", today)
	if !slices.Equal(main, []string{"a", "today1", "today2"}) || !slices.Equal(quick, []string{"q"}) {
		t.Errorf("today = %v / %v", main, quick)
	}
	if got, _ := s.GetTask(ctx, "u1", b); got.FocusDate != "" {
		t.Errorf("b focus date = %q, want back in the backlog", got.FocusDate)
	}
	// Thursday's open quest went back to the backlog with the answer: only
	// one day is ever offered.
	if day, _ := offerTitles(t, s, today); day != "" {
		t.Errorf("offer after answering = %s, want none", day)
	}
	if main, _ := todayTitles(t, s, "u1", "2026-12-03"); len(main) != 0 {
		t.Errorf("Thursday still holds %v, want nothing open", main)
	}
	if err := s.AnswerCarryOver(ctx, "u1", "2026-12-03", today, nil, now); !errors.Is(err, ErrCarryOverChanged) {
		t.Errorf("answer without offer: err = %v, want ErrCarryOverChanged", err)
	}
}
