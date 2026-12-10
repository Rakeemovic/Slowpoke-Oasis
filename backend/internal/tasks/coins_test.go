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
	return paid.Coins
}

func completeSubtask(t *testing.T, s *Store, task, id string) (bool, int) {
	t.Helper()
	done, paid, err := s.CompleteSubtask(context.Background(), "u1", task, id, now)
	if err != nil {
		t.Fatal(err)
	}
	return done, paid.Coins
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

func TestCompletionReportsANewLevel(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	// G6: level 2 starts at 20 XP.
	first := create(t, s, NewTask{UserID: "u1", Title: "a", Points: 13}, now)
	second := create(t, s, NewTask{UserID: "u1", Title: "b", Points: 8}, now)
	if paid, err := s.CompleteTask(ctx, "u1", first, now); err != nil || paid.LevelReached != 0 {
		t.Errorf("13 XP: paid %+v, err %v; want no new level", paid, err)
	}
	if paid, err := s.CompleteTask(ctx, "u1", second, now); err != nil || paid.Coins != 8 || paid.LevelReached != 2 {
		t.Errorf("21 XP: paid %+v, err %v; want 8 coins and level 2", paid, err)
	}
	got := coins(t, rewards.New(db), "u1")
	if got.Level != 2 || got.Layer != 1 || got.LevelXP != 20 || got.NextLevelXP != 50 {
		t.Errorf("summary = %+v, want level 2 of layer 1, 20 to 50 XP", got)
	}

	// A warden's last subtask can reach a level through its bonus: 29 + 22 = 51 XP.
	completeTask(t, s, create(t, s, NewTask{UserID: "u1", Title: "d", Points: 8}, now))
	warden := create(t, s, NewTask{UserID: "u1", Title: "c", IsWarden: true}, now)
	step := addSubtask(t, s, "u1", warden, "step", 0)
	if _, paid, err := s.CompleteSubtask(ctx, "u1", warden, step, now); err != nil || paid.Coins != 22 || paid.LevelReached != 3 {
		t.Errorf("51 XP: paid %+v, err %v; want 22 coins and level 3", paid, err)
	}
}

func TestAttributesKeepWhatTheCoinsWereCreditedFor(t *testing.T) {
	_, s := setup(t)
	r := rewards.New(s.db)
	ctx := context.Background()
	newCategory := func(name string, a Attribute) string {
		id, err := s.CreateCategory(ctx, NewCategory{UserID: "u1", Name: name, Attribute: a}, now)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	gym := newCategory("Gym", Strength)
	study := newCategory("Study", Intelligence)
	plan := newCategory("Plans", Wisdom)

	lift := create(t, s, NewTask{UserID: "u1", Title: "Lift", Points: 3, CategoryID: gym}, now)
	create(t, s, NewTask{UserID: "u1", Title: "Not done", Points: 5, CategoryID: gym}, now)
	brave := create(t, s, NewTask{UserID: "u1", Title: "Exam", Points: 5, CategoryID: study, IsCourage: true}, now)
	braveWise := create(t, s, NewTask{UserID: "u1", Title: "Plan", Points: 2, CategoryID: plan, IsCourage: true}, now)
	bare := create(t, s, NewTask{UserID: "u1", Title: "Nothing", Points: 8}, now)
	for _, id := range []string{lift, brave, braveWise, bare} {
		completeTask(t, s, id)
	}

	// G7: moving a quest to another category later moves no points.
	if err := s.UpdateTask(ctx, "u1", lift, TaskPatch{CategoryID: &study}, now); err != nil {
		t.Fatal(err)
	}
	got := coins(t, r, "u1").Attributes
	want := map[string]int{"strength": 3, "dexterity": 0, "constitution": 0, "intelligence": 5, "wisdom": 7, "charisma": 0}
	for a, n := range want {
		if got[a] != n {
			t.Errorf("%s = %d, want %d (all: %v)", a, got[a], n, got)
		}
	}
}
