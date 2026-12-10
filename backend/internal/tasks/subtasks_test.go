package tasks

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
)

// addSubtask creates a subtask and fails the test on an error.
func addSubtask(t *testing.T, s *Store, userID, taskID, title string, points int) string {
	t.Helper()
	id, err := s.CreateSubtask(context.Background(), userID, taskID, title, points, now)
	if err != nil {
		t.Fatalf("create subtask %q: %v", title, err)
	}
	return id
}

// subtaskTitles lists the titles of a task's subtasks in their order.
func subtaskTitles(t *testing.T, s *Store, userID, taskID string) []string {
	t.Helper()
	list, err := s.ListSubtasks(context.Background(), userID, taskID)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, st := range list {
		out = append(out, st.Title)
	}
	return out
}

func TestSubtasksOfNormalTask(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	task := create(t, s, NewTask{UserID: "u1", Title: "Clean the flat", Points: 5}, now)

	a := addSubtask(t, s, "u1", task, " Kitchen ", 0)
	addSubtask(t, s, "u1", task, "Bathroom", 0)
	if got := subtaskTitles(t, s, "u1", task); !slices.Equal(got, []string{"Kitchen", "Bathroom"}) {
		t.Errorf("subtasks = %v, want trimmed titles in creation order", got)
	}

	// Q18: a normal task's subtasks have no size.
	if _, err := s.CreateSubtask(ctx, "u1", task, "Hallway", 2, now); !errors.Is(err, ErrSubtaskSizeNotWarden) {
		t.Errorf("create sized subtask: err = %v, want ErrSubtaskSizeNotWarden", err)
	}
	two := 2
	if err := s.UpdateSubtask(ctx, "u1", task, a, SubtaskPatch{Points: &two}, now); !errors.Is(err, ErrSubtaskSizeNotWarden) {
		t.Errorf("size a subtask: err = %v, want ErrSubtaskSizeNotWarden", err)
	}
	if _, err := s.CreateSubtask(ctx, "u1", task, " ", 0, now); !errors.Is(err, ErrInvalidTitle) {
		t.Errorf("empty title: err = %v, want ErrInvalidTitle", err)
	}

	got, err := s.GetTask(ctx, "u1", task)
	if err != nil {
		t.Fatal(err)
	}
	if got.SubtaskCount != 2 || got.SubtasksDone != 0 || got.IsWarden {
		t.Errorf("task = %d subtasks, %d done, warden %v; want 2, 0, false",
			got.SubtaskCount, got.SubtasksDone, got.IsWarden)
	}
}

func TestSubtasksOfWarden(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	// Q16: the warden flag is independent of the size.
	task := create(t, s, NewTask{UserID: "u1", Title: "Move house", IsWarden: true}, now)

	a := addSubtask(t, s, "u1", task, "Pack books", 3)
	b := addSubtask(t, s, "u1", task, "Order van", 0)
	if _, err := s.CreateSubtask(ctx, "u1", task, "Too big", 5, now); !errors.Is(err, ErrInvalidSubtaskPoints) {
		t.Errorf("size L: err = %v, want ErrInvalidSubtaskPoints", err)
	}
	two := 2
	if err := s.UpdateSubtask(ctx, "u1", task, b, SubtaskPatch{Points: &two}, now); err != nil {
		t.Fatalf("size a warden's subtask: %v", err)
	}

	// Switching the flag off keeps the sizes, but no new ones can be set.
	off := false
	if err := s.UpdateTask(ctx, "u1", task, TaskPatch{IsWarden: &off, Today: today}, now); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListSubtasks(ctx, "u1", task)
	if err != nil {
		t.Fatal(err)
	}
	if list[0].Points != 3 || list[1].Points != 2 {
		t.Errorf("points after switching off = %d, %d; want 3, 2", list[0].Points, list[1].Points)
	}
	one := 1
	if err := s.UpdateSubtask(ctx, "u1", task, a, SubtaskPatch{Points: &one}, now); !errors.Is(err, ErrSubtaskSizeNotWarden) {
		t.Errorf("resize after switching off: err = %v, want ErrSubtaskSizeNotWarden", err)
	}
	zero := 0
	if err := s.UpdateSubtask(ctx, "u1", task, a, SubtaskPatch{Points: &zero}, now); err != nil {
		t.Errorf("removing a size is always fine: %v", err)
	}
}

func TestLastSubtaskCompletesTask(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	task := create(t, s, NewTask{UserID: "u1", Title: "Tax return", Points: 3}, now)
	a := addSubtask(t, s, "u1", task, "Collect receipts", 0)
	b := addSubtask(t, s, "u1", task, "Send form", 0)

	if done, _, err := s.CompleteSubtask(ctx, "u1", task, a, now); err != nil || done {
		t.Fatalf("complete first: done = %v, err = %v; want false, nil", done, err)
	}
	if _, _, err := s.CompleteSubtask(ctx, "u1", task, a, now); !errors.Is(err, ErrSubtaskAlreadyDone) {
		t.Errorf("complete twice: err = %v, want ErrSubtaskAlreadyDone", err)
	}
	if done, _, err := s.CompleteSubtask(ctx, "u1", task, b, now); err != nil || !done {
		t.Fatalf("complete last: done = %v, err = %v; want true, nil", done, err)
	}
	got, _ := s.GetTask(ctx, "u1", task)
	if got.DoneAt == "" || got.SubtasksDone != 2 {
		t.Errorf("task done_at = %q, subtasks done = %d; want done, 2", got.DoneAt, got.SubtasksDone)
	}

	// Q20: a done task's subtasks stay as they are ...
	if _, err := s.CreateSubtask(ctx, "u1", task, "Late", 0, now); !errors.Is(err, ErrTaskIsDone) {
		t.Errorf("add to done task: err = %v, want ErrTaskIsDone", err)
	}
	if err := s.DeleteSubtask(ctx, "u1", task, a); !errors.Is(err, ErrTaskIsDone) {
		t.Errorf("delete from done task: err = %v, want ErrTaskIsDone", err)
	}
	// ... except that reopening one reopens the task.
	if err := s.ReopenSubtask(ctx, "u1", task, b, today, now); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetTask(ctx, "u1", task)
	if got.DoneAt != "" || got.SubtasksDone != 1 {
		t.Errorf("after reopening: done_at = %q, subtasks done = %d; want open, 1", got.DoneAt, got.SubtasksDone)
	}
	if err := s.ReopenSubtask(ctx, "u1", task, b, today, now); !errors.Is(err, ErrSubtaskNotDone) {
		t.Errorf("reopen open subtask: err = %v, want ErrSubtaskNotDone", err)
	}

	// Completing the task itself leaves open subtasks open.
	if _, err := s.CompleteTask(ctx, "u1", task, now); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetTask(ctx, "u1", task)
	if got.SubtasksDone != 1 {
		t.Errorf("subtasks done after completing the task = %d, want 1", got.SubtasksDone)
	}
}

func TestReopenSubtaskKeepsTodayLimit(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	task := create(t, s, NewTask{UserID: "u1", Title: "Warden"}, now)
	sub := addSubtask(t, s, "u1", task, "Step", 0)
	if err := s.PutOnToday(ctx, "u1", task, today, now); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CompleteSubtask(ctx, "u1", task, sub, now); err != nil {
		t.Fatal(err)
	}
	for i := range MaxOpenMainQuests {
		id := create(t, s, NewTask{UserID: "u1", Title: fmt.Sprintf("main %d", i)}, now)
		if err := s.PutOnToday(ctx, "u1", id, today, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ReopenSubtask(ctx, "u1", task, sub, today, now); !errors.Is(err, ErrTodayFull) {
		t.Errorf("reopen with full Today: err = %v, want ErrTodayFull", err)
	}
	list, _ := s.ListSubtasks(ctx, "u1", task)
	if list[0].DoneAt == "" {
		t.Error("subtask was reopened although the task could not be")
	}
}

func TestReorderSubtasks(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	task := create(t, s, NewTask{UserID: "u1", Title: "Garden"}, now)
	a := addSubtask(t, s, "u1", task, "a", 0)
	b := addSubtask(t, s, "u1", task, "b", 0)
	c := addSubtask(t, s, "u1", task, "c", 0)

	if err := s.ReorderSubtasks(ctx, "u1", task, []string{c, a, b}, now); err != nil {
		t.Fatal(err)
	}
	if got := subtaskTitles(t, s, "u1", task); !slices.Equal(got, []string{"c", "a", "b"}) {
		t.Errorf("order = %v, want [c a b]", got)
	}
	// New ones are appended at the end.
	addSubtask(t, s, "u1", task, "d", 0)
	if got := subtaskTitles(t, s, "u1", task); !slices.Equal(got, []string{"c", "a", "b", "d"}) {
		t.Errorf("order = %v, want [c a b d]", got)
	}

	other := create(t, s, NewTask{UserID: "u1", Title: "Other"}, now)
	x := addSubtask(t, s, "u1", other, "x", 0)
	for name, ids := range map[string][]string{
		"missing one":    {a, b, c},
		"duplicate":      {a, a, b, c},
		"foreign":        {a, b, c, x},
		"unknown":        {a, b, c, "nope"},
		"one too many":   {a, b, c, x, "nope"},
		"empty":          nil,
		"twice the same": {c, c, c, c},
	} {
		if err := s.ReorderSubtasks(ctx, "u1", task, ids, now); !errors.Is(err, ErrInvalidSubtaskOrder) {
			t.Errorf("%s: err = %v, want ErrInvalidSubtaskOrder", name, err)
		}
	}
	if got := subtaskTitles(t, s, "u1", task); !slices.Equal(got, []string{"c", "a", "b", "d"}) {
		t.Errorf("a failed reorder changed the order: %v", got)
	}
}

func TestSubtaskLimitAndAccess(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	task := create(t, s, NewTask{UserID: "u1", Title: "Big"}, now)
	var first string
	for i := range MaxSubtasksPerTask {
		id := addSubtask(t, s, "u1", task, fmt.Sprintf("step %d", i), 0)
		if i == 0 {
			first = id
		}
	}
	if _, err := s.CreateSubtask(ctx, "u1", task, "one more", 0, now); !errors.Is(err, ErrSubtaskLimit) {
		t.Errorf("31st subtask: err = %v, want ErrSubtaskLimit", err)
	}

	// Another user's task and its subtasks do not exist for u2 (Q1).
	if _, err := s.ListSubtasks(ctx, "u2", task); !errors.Is(err, ErrTaskNotFound) {
		t.Errorf("list foreign: err = %v, want ErrTaskNotFound", err)
	}
	if _, _, err := s.CompleteSubtask(ctx, "u2", task, first, now); !errors.Is(err, ErrTaskNotFound) {
		t.Errorf("complete foreign: err = %v, want ErrTaskNotFound", err)
	}
	// A subtask of another task is not found under this one.
	other := create(t, s, NewTask{UserID: "u1", Title: "Other"}, now)
	if err := s.DeleteSubtask(ctx, "u1", other, first); !errors.Is(err, ErrSubtaskNotFound) {
		t.Errorf("delete under wrong task: err = %v, want ErrSubtaskNotFound", err)
	}

	// Deleting is final and frees a place.
	if err := s.DeleteSubtask(ctx, "u1", task, first); err != nil {
		t.Fatal(err)
	}
	addSubtask(t, s, "u1", task, "replacement", 0)

	// A deleted task hides its subtasks; purging removes them for good (Q17).
	if err := s.DeleteTask(ctx, "u1", task, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ListSubtasks(ctx, "u1", task); !errors.Is(err, ErrTaskNotFound) {
		t.Errorf("list of deleted task: err = %v, want ErrTaskNotFound", err)
	}
	if _, err := s.PurgeDeletedTasks(ctx, now.AddDate(0, 0, 31)); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.QueryRow(`SELECT COUNT(*) FROM subtask WHERE task_id = ?`, task).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("%d subtasks left after purging their task, want 0", left)
	}
}

func TestNextSubtask(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	task := create(t, s, NewTask{UserID: "u1", Title: "Garden"}, now)
	next := func() (string, string) {
		t.Helper()
		got, err := s.GetTask(ctx, "u1", task)
		if err != nil {
			t.Fatal(err)
		}
		return got.NextSubtaskID, got.NextSubtaskTitle
	}
	if id, _ := next(); id != "" {
		t.Errorf("without subtasks: next = %q, want none", id)
	}
	a := addSubtask(t, s, "u1", task, "a", 0)
	b := addSubtask(t, s, "u1", task, "b", 0)

	// The first open subtask in order comes next, also after reordering.
	if id, title := next(); id != a || title != "a" {
		t.Errorf("next = %q %q, want a", id, title)
	}
	if err := s.ReorderSubtasks(ctx, "u1", task, []string{b, a}, now); err != nil {
		t.Fatal(err)
	}
	if id, _ := next(); id != b {
		t.Errorf("after reorder: next = %q, want b", id)
	}
	if _, _, err := s.CompleteSubtask(ctx, "u1", task, b, now); err != nil {
		t.Fatal(err)
	}
	if id, _ := next(); id != a {
		t.Errorf("after checking off b: next = %q, want a", id)
	}
	if _, _, err := s.CompleteSubtask(ctx, "u1", task, a, now); err != nil {
		t.Fatal(err)
	}
	if id, _ := next(); id != "" {
		t.Errorf("all done: next = %q, want none", id)
	}
}
