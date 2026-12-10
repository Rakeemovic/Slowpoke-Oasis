package tasks

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

var now = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

// today is the app's date in the tests.
const today = "2026-12-05"

// setup opens an in-memory database with two users, u1 and u2, who both have
// the default task categories.
func setup(t *testing.T) (*sql.DB, *Store) {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	s := New(db)
	for _, id := range []string{"u1", "u2"} {
		if _, err := db.Exec(`INSERT INTO user (id, name, created_at) VALUES (?, ?, '2026-01-01T00:00:00Z')`, id, id); err != nil {
			t.Fatal(err)
		}
		if err := s.inTx(context.Background(), func(tx *sql.Tx) error {
			return CreateStarterCategories(context.Background(), tx, id, now)
		}); err != nil {
			t.Fatalf("starter categories: %v", err)
		}
	}
	return db, s
}

// categoryID returns the ID of one of the user's categories by name.
func categoryID(t *testing.T, s *Store, userID, name string) string {
	t.Helper()
	list, err := s.ListCategories(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range list {
		if c.Name == name {
			return c.ID
		}
	}
	t.Fatalf("no category %q for %s", name, userID)
	return ""
}

func create(t *testing.T, s *Store, in NewTask, at time.Time) string {
	t.Helper()
	id, err := s.CreateTask(context.Background(), in, at)
	if err != nil {
		t.Fatalf("create %+v: %v", in, err)
	}
	return id
}

func titles(t *testing.T, s *Store, f ListFilter) []string {
	t.Helper()
	list, err := s.ListTasks(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, task := range list {
		out = append(out, task.Title)
	}
	return out
}

func ptr[T any](v T) *T { return &v }

// New users start with the default categories and their attributes (Q9).
func TestStarterCategories(t *testing.T) {
	_, s := setup(t)
	list, err := s.ListCategories(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != len(defaultCategories) || len(list) != 19 {
		t.Fatalf("%d categories, want 19", len(list))
	}
	byName := map[string]Attribute{}
	for _, c := range list {
		byName[c.Name] = c.Attribute
	}
	for name, want := range map[string]Attribute{"Household": Strength, "Cooking": Dexterity, "Rest": Constitution,
		"Finance": Intelligence, "Reflection": Wisdom, "Family": Charisma, "Shopping": ""} {
		if got, ok := byName[name]; !ok || got != want {
			t.Errorf("%s: attribute %q (present %v), want %q", name, got, ok, want)
		}
	}
}

// A task needs only a title; everything else is optional and checked (Q2-Q5).
func TestCreateTask(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()

	id := create(t, s, NewTask{UserID: "u1", Title: "  Call the plumber  "}, now)
	got, err := s.GetTask(ctx, "u1", id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Call the plumber" || got.Points != 0 || got.CategoryID != "" || got.DoneAt != "" || got.IsCourage {
		t.Errorf("task = %+v, want a bare open task with a trimmed title", got)
	}

	cooking := categoryID(t, s, "u1", "Cooking")
	id = create(t, s, NewTask{UserID: "u1", Title: "Tax return", Note: "forms in the drawer", Points: 8,
		CategoryID: categoryID(t, s, "u1", "Paperwork"), DueOn: "2027-07-31", IsCourage: true}, now)
	got, _ = s.GetTask(ctx, "u1", id)
	if got.Points != 8 || got.DueOn != "2027-07-31" || !got.IsCourage || got.Note != "forms in the drawer" {
		t.Errorf("task = %+v, want all fields stored", got)
	}

	if err := s.UpdateCategory(ctx, "u1", cooking, CategoryPatch{Archived: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		in   NewTask
		want error
	}{
		{"blank title", NewTask{Title: "   "}, ErrInvalidTitle},
		{"long title", NewTask{Title: strings.Repeat("ä", 201)}, ErrInvalidTitle},
		{"long note", NewTask{Title: "x", Note: strings.Repeat("n", 2001)}, ErrNoteTooLong},
		{"size 4", NewTask{Title: "x", Points: 4}, ErrInvalidPoints},
		{"no such day", NewTask{Title: "x", DueOn: "2027-02-30"}, ErrInvalidDueDate},
		{"other user's category", NewTask{Title: "x", CategoryID: categoryID(t, s, "u2", "Garden")}, ErrCategoryNotFound},
		{"archived category", NewTask{Title: "x", CategoryID: cooking}, ErrCategoryArchived},
	}
	for _, tt := range tests {
		tt.in.UserID = "u1"
		if _, err := s.CreateTask(ctx, tt.in, now); !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
	}
}

// Only the owner sees or changes a task; to others it does not exist (Q1).
func TestTasksBelongToTheirUser(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	id := create(t, s, NewTask{UserID: "u1", Title: "Mine"}, now)

	checks := map[string]error{
		"get":      func() error { _, err := s.GetTask(ctx, "u2", id); return err }(),
		"update":   s.UpdateTask(ctx, "u2", id, TaskPatch{Title: ptr("Theirs")}, now),
		"complete": second(s.CompleteTask(ctx, "u2", id, now)),
		"delete":   s.DeleteTask(ctx, "u2", id, now),
	}
	for name, err := range checks {
		if !errors.Is(err, ErrTaskNotFound) {
			t.Errorf("%s by u2: err = %v, want ErrTaskNotFound", name, err)
		}
	}
	if got := titles(t, s, ListFilter{UserID: "u2"}); len(got) != 0 {
		t.Errorf("u2 lists %v, want nothing", got)
	}
}

// A patch changes only what it names; "" and 0 remove optional values. A
// newly chosen category must be active, an archived one may stay (Q5).
func TestUpdateTask(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	garden := categoryID(t, s, "u1", "Garden")
	cooking := categoryID(t, s, "u1", "Cooking")
	id := create(t, s, NewTask{UserID: "u1", Title: "Mow", Points: 3, CategoryID: garden, DueOn: "2027-05-01", Note: "front"}, now)

	later := now.Add(time.Hour)
	if err := s.UpdateTask(ctx, "u1", id, TaskPatch{Today: today, Title: ptr("Mow the lawn"), Points: ptr(0), DueOn: ptr(""), IsCourage: ptr(true)}, later); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetTask(ctx, "u1", id)
	if got.Title != "Mow the lawn" || got.Points != 0 || got.DueOn != "" || !got.IsCourage ||
		got.Note != "front" || got.CategoryID != garden || got.UpdatedAt != store.Timestamp(later) {
		t.Errorf("task = %+v", got)
	}

	if err := s.UpdateCategory(ctx, "u1", garden, CategoryPatch{Archived: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTask(ctx, "u1", id, TaskPatch{CategoryID: ptr(garden), Note: ptr("")}, later); err != nil {
		t.Errorf("keeping an archived category: %v", err)
	}
	if err := s.UpdateCategory(ctx, "u1", cooking, CategoryPatch{Archived: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTask(ctx, "u1", id, TaskPatch{CategoryID: ptr(cooking)}, later); !errors.Is(err, ErrCategoryArchived) {
		t.Errorf("choosing an archived category: err = %v, want ErrCategoryArchived", err)
	}
	if err := s.UpdateTask(ctx, "u1", id, TaskPatch{Today: today, Points: ptr(7)}, later); !errors.Is(err, ErrInvalidPoints) {
		t.Errorf("size 7: err = %v, want ErrInvalidPoints", err)
	}
	if err := s.UpdateTask(ctx, "u1", id, TaskPatch{CategoryID: ptr("")}, later); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetTask(ctx, "u1", id); got.CategoryID != "" || got.Note != "" {
		t.Errorf("task = %+v, want category and note removed", got)
	}
}

// Completing and reopening only work from the other state (Q6).
func TestCompleteAndReopen(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	id := create(t, s, NewTask{UserID: "u1", Title: "Laundry"}, now)

	if err := s.ReopenTask(ctx, "u1", id, today, now); !errors.Is(err, ErrNotDone) {
		t.Errorf("reopen open task: err = %v, want ErrNotDone", err)
	}
	done := now.Add(time.Hour)
	if _, err := s.CompleteTask(ctx, "u1", id, done); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetTask(ctx, "u1", id); got.DoneAt != store.Timestamp(done) {
		t.Errorf("done_at = %q, want %q", got.DoneAt, store.Timestamp(done))
	}
	if _, err := s.CompleteTask(ctx, "u1", id, done); !errors.Is(err, ErrAlreadyDone) {
		t.Errorf("complete twice: err = %v, want ErrAlreadyDone", err)
	}
	if err := s.ReopenTask(ctx, "u1", id, today, done); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetTask(ctx, "u1", id); got.DoneAt != "" {
		t.Errorf("done_at = %q after reopening, want empty", got.DoneAt)
	}
}

// Open tasks come first, newest first; done ones after, most recently done first.
func TestListTasks(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	for i, title := range []string{"a", "b", "c", "d"} {
		create(t, s, NewTask{UserID: "u1", Title: title}, now.Add(time.Duration(i)*time.Minute))
	}
	list, _ := s.ListTasks(ctx, ListFilter{UserID: "u1"})
	ids := map[string]string{}
	for _, task := range list {
		ids[task.Title] = task.ID
	}
	_, _ = s.CompleteTask(ctx, "u1", ids["a"], now.Add(time.Hour))
	_, _ = s.CompleteTask(ctx, "u1", ids["c"], now.Add(2*time.Hour))

	tests := []struct {
		filter ListFilter
		want   []string
	}{
		{ListFilter{UserID: "u1"}, []string{"d", "b", "c", "a"}},
		{ListFilter{UserID: "u1", Status: StatusOpen}, []string{"d", "b"}},
		{ListFilter{UserID: "u1", Status: StatusDone}, []string{"c", "a"}},
		{ListFilter{UserID: "u1", Limit: 2, Offset: 1}, []string{"b", "c"}},
	}
	for _, tt := range tests {
		if got := titles(t, s, tt.filter); !slices.Equal(got, tt.want) {
			t.Errorf("%+v: %v, want %v", tt.filter, got, tt.want)
		}
	}
	if _, err := s.ListTasks(ctx, ListFilter{UserID: "u1", Status: "late"}); !errors.Is(err, ErrInvalidStatus) {
		t.Errorf("unknown status: err = %v, want ErrInvalidStatus", err)
	}
}

// Deleted tasks are hidden, restorable for 30 days and then purged (Q7).
func TestDeleteRestoreAndPurge(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()
	keep := create(t, s, NewTask{UserID: "u1", Title: "Keep"}, now)
	gone := create(t, s, NewTask{UserID: "u1", Title: "Gone"}, now)

	if err := s.DeleteTask(ctx, "u1", gone, now); err != nil {
		t.Fatal(err)
	}
	if got := titles(t, s, ListFilter{UserID: "u1"}); !slices.Equal(got, []string{"Keep"}) {
		t.Errorf("list = %v, want only Keep", got)
	}
	if _, err := s.CompleteTask(ctx, "u1", gone, now); !errors.Is(err, ErrTaskNotFound) {
		t.Errorf("complete deleted: err = %v, want ErrTaskNotFound", err)
	}
	deleted, err := s.ListDeletedTasks(ctx, "u1", now, 0, 0)
	if err != nil || len(deleted) != 1 || deleted[0].ID != gone || deleted[0].DeletedAt != store.Timestamp(now) {
		t.Errorf("deleted = %+v, %v; want Gone", deleted, err)
	}
	if err := s.RestoreTask(ctx, "u1", gone, now); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreTask(ctx, "u1", gone, now); !errors.Is(err, ErrTaskNotFound) {
		t.Errorf("restore twice: err = %v, want ErrTaskNotFound", err)
	}

	_ = s.DeleteTask(ctx, "u1", gone, now)
	_ = s.DeleteTask(ctx, "u1", keep, now.AddDate(0, 0, 20))
	late := now.AddDate(0, 0, 31)
	if err := s.RestoreTask(ctx, "u1", gone, late); !errors.Is(err, ErrTaskNotFound) {
		t.Errorf("restore after 31 days: err = %v, want ErrTaskNotFound", err)
	}
	if deleted, _ := s.ListDeletedTasks(ctx, "u1", late, 0, 0); len(deleted) != 1 || deleted[0].ID != keep {
		t.Errorf("deleted after 31 days = %+v, want only Keep", deleted)
	}
	if n, err := s.PurgeDeletedTasks(ctx, late); err != nil || n != 1 {
		t.Errorf("purge = %d, %v; want 1", n, err)
	}
	if err := s.RestoreTask(ctx, "u1", keep, late); err != nil {
		t.Errorf("restore within 30 days: %v", err)
	}
}

// Categories have unique names per user, at most 50, and one of six
// attributes or none; they are archived, never deleted (Q8).
func TestCategories(t *testing.T) {
	_, s := setup(t)
	ctx := context.Background()

	id, err := s.CreateCategory(ctx, NewCategory{UserID: "u1", Name: " Music ", Attribute: Dexterity}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCategory(ctx, NewCategory{UserID: "u1", Name: "music"}, now); !errors.Is(err, ErrCategoryNameUsed) {
		t.Errorf("same name: err = %v, want ErrCategoryNameUsed", err)
	}
	if _, err := s.CreateCategory(ctx, NewCategory{UserID: "u2", Name: "Music"}, now); err != nil {
		t.Errorf("same name for another user: %v", err)
	}
	if _, err := s.CreateCategory(ctx, NewCategory{UserID: "u1", Name: "Magic", Attribute: "luck"}, now); !errors.Is(err, ErrInvalidAttribute) {
		t.Errorf("unknown attribute: err = %v, want ErrInvalidAttribute", err)
	}
	if _, err := s.CreateCategory(ctx, NewCategory{UserID: "u1", Name: ""}, now); !errors.Is(err, ErrInvalidName) {
		t.Errorf("empty name: err = %v, want ErrInvalidName", err)
	}
	if err := s.UpdateCategory(ctx, "u1", id, CategoryPatch{Name: ptr("Piano"), Attribute: ptr(Attribute(""))}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateCategory(ctx, "u1", id, CategoryPatch{Name: ptr("garden")}); !errors.Is(err, ErrCategoryNameUsed) {
		t.Errorf("rename to a used name: err = %v, want ErrCategoryNameUsed", err)
	}
	if err := s.UpdateCategory(ctx, "u2", id, CategoryPatch{Archived: ptr(true)}); !errors.Is(err, ErrCategoryNotFound) {
		t.Errorf("other user's category: err = %v, want ErrCategoryNotFound", err)
	}
	if err := s.UpdateCategory(ctx, "u2", id, CategoryPatch{}); !errors.Is(err, ErrCategoryNotFound) {
		t.Errorf("empty patch on other user's category: err = %v, want ErrCategoryNotFound", err)
	}
	list, _ := s.ListCategories(ctx, "u1")
	for _, c := range list {
		if c.ID == id && (c.Name != "Piano" || c.Attribute != "") {
			t.Errorf("category = %+v, want Piano without attribute", c)
		}
	}

	// 19 defaults + Piano; the limit counts archived categories too.
	for i := len(list); i < maxCategoriesPerUser; i++ {
		if _, err := s.CreateCategory(ctx, NewCategory{UserID: "u1", Name: "Extra " + string(rune('A'+i))}, now); err != nil {
			t.Fatalf("category %d: %v", i+1, err)
		}
	}
	if _, err := s.CreateCategory(ctx, NewCategory{UserID: "u1", Name: "One too many"}, now); !errors.Is(err, ErrCategoryLimit) {
		t.Errorf("51st category: err = %v, want ErrCategoryLimit", err)
	}
}

// Deleting an account removes the user's tasks and categories, nobody else's (Q11).
func TestRemoveUserData(t *testing.T) {
	db, s := setup(t)
	ctx := context.Background()
	create(t, s, NewTask{UserID: "u1", Title: "Mine", CategoryID: categoryID(t, s, "u1", "Garden")}, now)
	create(t, s, NewTask{UserID: "u2", Title: "Theirs"}, now)

	if err := s.inTx(ctx, func(tx *sql.Tx) error { return RemoveUserData(ctx, tx, "u1") }); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"task": 1, "task_category": 19} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table + ` WHERE user_id IN ('u1', 'u2')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("%s: %d rows left, want %d (only u2's)", table, n, want)
		}
	}
}

// second returns the error of a call that also returns a value.
func second[T any](_ T, err error) error {
	return err
}
