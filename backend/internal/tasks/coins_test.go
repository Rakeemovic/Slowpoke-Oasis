package tasks

import (
	"context"
	"testing"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/rewards"
)

// coins returns the user's balance and XP.
func coins(t *testing.T, r *rewards.Store, userID string) rewards.Summary {
	t.Helper()
	sum, err := r.Summary(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

func completeTask(t *testing.T, s *Store, id string) int {
	t.Helper()
	paid, err := s.CompleteTask(context.Background(), "u1", id, now)
	if err != nil {
		t.Fatal(err)
	}
	return paid
}

func completeSubtask(t *testing.T, s *Store, task, id string) (bool, int) {
	t.Helper()
	done, paid, err := s.CompleteSubtask(context.Background(), "u1", task, id, now)
	if err != nil {
		t.Fatal(err)
	}
	return done, paid
}

func TestNormalTaskPaysItsSizeOnce(t *testing.T) {
	db, s := setup(t)
	r := rewards.New(db)
	ctx := context.Background()

	// G2: the size in points, 1 without a size.
	big := create(t, s, NewTask{UserID: "u1", Title: "Taxes", Points: 8}, now)
	plain := create(t, s, NewTask{UserID: "u1", Title: "Call mum"}, now)
	if got := completeTask(t, s, big); got != 8 {
		t.Errorf("XL task paid %d, want 8", got)
	}
	if got := completeTask(t, s, plain); got != 1 {
		t.Errorf("task without size paid %d, want 1", got)
	}

	// G4: reopening keeps the coins, checking off again pays nothing.
	if err := s.ReopenTask(ctx, "u1", big, today, now); err != nil {
		t.Fatal(err)
	}
	if got := completeTask(t, s, big); got != 0 {
		t.Errorf("checked off again: paid %d, want 0", got)
	}
	// Deleting and purging the task keeps them too.
	if err := s.DeleteTask(ctx, "u1", big, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PurgeDeletedTasks(ctx, now.Add(31*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := coins(t, r, "u1"); got.Balance != 9 || got.XP != 9 {
		t.Errorf("coins = %+v, want balance and XP 9", got)
	}
	if got := coins(t, r, "u2"); got.Balance != 0 {
		t.Errorf("other user has %+v, want nothing", got)
	}
}

func TestSubtasksOfNormalTaskPayNothing(t *testing.T) {
	db, s := setup(t)
	task := create(t, s, NewTask{UserID: "u1", Title: "Garden", Points: 3}, now)
	a := addSubtask(t, s, "u1", task, "a", 0)
	b := addSubtask(t, s, "u1", task, "b", 0)

	if _, paid := completeSubtask(t, s, task, a); paid != 0 {
		t.Errorf("subtask of a normal task paid %d, want 0", paid)
	}
	// The last subtask completes the task, which pays its size.
	if done, paid := completeSubtask(t, s, task, b); !done || paid != 3 {
		t.Errorf("last subtask: done %v, paid %d; want done, 3", done, paid)
	}
	if got := coins(t, rewards.New(db), "u1"); got.Balance != 3 {
		t.Errorf("balance = %d, want 3", got.Balance)
	}
}

func TestWardenPaysSubtasksAndBonus(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	task := create(t, s, NewTask{UserID: "u1", Title: "Move house", Points: 13, IsWarden: true}, now)
	a := addSubtask(t, s, "u1", task, "Pack books", 3)
	b := addSubtask(t, s, "u1", task, "Order van", 0)

	if _, paid := completeSubtask(t, s, task, a); paid != 3 {
		t.Errorf("M subtask paid %d, want 3", paid)
	}
	// The last subtask pays XS (no size) plus the bonus; the task's own size pays nothing.
	if done, paid := completeSubtask(t, s, task, b); !done || paid != 1+rewards.WardenBonus {
		t.Errorf("last subtask: done %v, paid %d; want done, %d", done, paid, 1+rewards.WardenBonus)
	}

	// G4: reopening a subtask and checking it off again pays nothing more.
	if err := s.ReopenSubtask(ctx, "u1", task, b, today, now); err != nil {
		t.Fatal(err)
	}
	if done, paid := completeSubtask(t, s, task, b); !done || paid != 0 {
		t.Errorf("again: done %v, paid %d; want done, 0", done, paid)
	}
	if got := coins(t, rewards.New(db), "u1"); got.Balance != 25 || got.XP != 25 {
		t.Errorf("coins = %+v, want 25", got)
	}
}

func TestWardenWithoutAllSubtasksPaysNoBonus(t *testing.T) {
	db, s := setup(t)
	// Completed directly while a subtask is open: no bonus.
	open := create(t, s, NewTask{UserID: "u1", Title: "Attic", IsWarden: true}, now)
	addSubtask(t, s, "u1", open, "Boxes", 0)
	if got := completeTask(t, s, open); got != 0 {
		t.Errorf("warden with an open subtask paid %d, want 0", got)
	}
	// A warden without subtasks pays nothing.
	empty := create(t, s, NewTask{UserID: "u1", Title: "Cellar", Points: 5, IsWarden: true}, now)
	if got := completeTask(t, s, empty); got != 0 {
		t.Errorf("warden without subtasks paid %d, want 0", got)
	}
	if got := coins(t, rewards.New(db), "u1"); got.Balance != 0 {
		t.Errorf("balance = %d, want 0", got.Balance)
	}
}
