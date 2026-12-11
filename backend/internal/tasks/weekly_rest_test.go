package tasks

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

// The rest day of u1 is Monday (the default), so on Saturday 2026-12-05 the
// weekly rest is the one of Monday 2026-11-30 and reports 2026-11-23 to -29.
func TestWeeklyRest(t *testing.T) {
	ctx := context.Background()
	db, s := setup(t)
	inWeek := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)
	afterWeek := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	for title, at := range map[string]time.Time{"Inside": inWeek, "Outside": afterWeek} {
		id := create(t, s, NewTask{UserID: "u1", Title: title}, at)
		if _, err := s.CompleteTask(ctx, "u1", id, at); err != nil {
			t.Fatal(err)
		}
	}

	wr, err := s.WeeklyRest(ctx, "u1", today)
	if err != nil {
		t.Fatal(err)
	}
	if !wr.Due || wr.RestOn != "2026-11-30" || wr.From != "2026-11-23" || wr.Until != "2026-11-29" {
		t.Fatalf("weekly rest = %+v", wr)
	}
	if len(wr.Quests) != 1 || wr.Quests[0].Title != "Inside" || wr.Coins != 1 {
		t.Fatalf("report: %d quests, %d coins", len(wr.Quests), wr.Coins)
	}

	if _, err := s.CompleteWeeklyRest(ctx, "u1", today, []string{"a", "b", "c", "d"}, now); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("four intentions: %v", err)
	}
	paid, err := s.CompleteWeeklyRest(ctx, "u1", today, []string{"  Walk ", "", "Read"}, now)
	if err != nil || paid.Coins != WeeklyRestCoins {
		t.Fatalf("complete: %+v, %v", paid, err)
	}
	if _, err := s.CompleteWeeklyRest(ctx, "u1", today, nil, now); !errors.Is(err, ErrNoWeeklyRest) {
		t.Fatalf("twice: %v", err)
	}
	list, err := s.Today(ctx, "u1", today, now)
	if err != nil {
		t.Fatal(err)
	}
	if list.WeeklyRest.Due || !reflect.DeepEqual(list.WeeklyRest.Path, []string{"Walk", "Read"}) {
		t.Fatalf("today after completing: %+v", list.WeeklyRest)
	}
	// The next rest day opens a new one without a path.
	next, err := s.WeeklyRest(ctx, "u1", "2026-12-07")
	if err != nil || !next.Due || len(next.Path) != 0 {
		t.Fatalf("next week: %+v, %v", next, err)
	}

	// A rest day that is today counts; an account newer than it gets none.
	if _, err := db.Exec(`UPDATE user SET review_weekday = 6, created_at = '2026-12-05T08:00:00Z' WHERE id = 'u2'`); err != nil {
		t.Fatal(err)
	}
	wr, err = s.WeeklyRest(ctx, "u2", today)
	if err != nil || wr.RestOn != today || wr.Due {
		t.Fatalf("new account: %+v, %v", wr, err)
	}
	if _, err := s.CompleteWeeklyRest(ctx, "u2", today, nil, now); !errors.Is(err, ErrNoWeeklyRest) {
		t.Fatalf("new account completes: %v", err)
	}
}
