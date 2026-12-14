package tasks

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/rewards"
)

// householdOf puts u1 (owner) and u2 into household h1.
func householdOf(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, q := range []string{
		`INSERT INTO household (id, name, created_at) VALUES ('h1', 'Flat', '2026-01-01T00:00:00Z')`,
		`INSERT INTO household_member (household_id, user_id, role) VALUES ('h1', 'u1', 'owner'), ('h1', 'u2', 'member')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

// H5: a quest that waits longer than ConfirmWindow goes back to the backlog.
func TestReturnUnconfirmedQuests(t *testing.T) {
	db, s := setup(t)
	householdOf(t, db)
	ctx := context.Background()
	id, err := s.CreateTask(ctx, NewTask{UserID: "u1", HouseholdID: "h1", Title: "Mop"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.TakeQuest(ctx, Actor{UserID: "u2"}, "h1", id, now); err != nil {
		t.Fatal(err)
	}
	if c, err := s.CompleteTask(ctx, "u2", id, now); err != nil || !c.AwaitingConfirmation {
		t.Fatalf("report: %+v, %v", c, err)
	}

	if n, err := s.ReturnUnconfirmedQuests(ctx, now.Add(ConfirmWindow)); err != nil || n != 0 {
		t.Fatalf("at exactly 48 hours: returned %d, %v; want 0", n, err)
	}
	if n, err := s.ReturnUnconfirmedQuests(ctx, now.Add(ConfirmWindow+time.Second)); err != nil || n != 1 {
		t.Fatalf("after 48 hours: returned %d, %v; want 1", n, err)
	}
	q, err := s.GetHouseholdQuest(ctx, "h1", id)
	if err != nil || q.AssigneeID != "" || q.ReportedAt != "" || q.DoneAt != "" {
		t.Errorf("quest after the window: %+v, %v; want it open in the backlog", q, err)
	}
}

// H1: the database refuses a household quest with a category or a holder
// from outside the household.
func TestHouseholdQuestTriggers(t *testing.T) {
	db, s := setup(t)
	householdOf(t, db)
	id, err := s.CreateTask(context.Background(), NewTask{UserID: "u1", HouseholdID: "h1", Title: "Mop"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO user (id, name, created_at) VALUES ('u3', 'u3', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	for what, q := range map[string]string{
		"outsider holds": `UPDATE task SET assignee_id = 'u3' WHERE id = ?`,
		"category":       `UPDATE task SET category_id = (SELECT id FROM task_category WHERE user_id = 'u1' LIMIT 1) WHERE id = ?`,
		"made personal":  `UPDATE task SET household_id = NULL WHERE id = ?`,
	} {
		if _, err := db.Exec(q, id); err == nil {
			t.Errorf("%s: no error", what)
		}
	}
}

// H7: the holder gets the quest's size as spendable coins without XP, the
// household 20 % on top in tenths of a coin, once.
func TestHouseholdQuestCoins(t *testing.T) {
	db, s := setup(t)
	householdOf(t, db)
	ctx := context.Background()
	id, err := s.CreateTask(ctx, NewTask{UserID: "u1", HouseholdID: "h1", Title: "Mop", Points: 5, IsCourage: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.TakeQuest(ctx, Actor{UserID: "u2"}, "h1", id, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CompleteTask(ctx, "u2", id, now); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmQuest(ctx, Actor{UserID: "u1", IsOwner: true}, "h1", id, now); err != nil {
		t.Fatal(err)
	}

	sum, err := rewards.New(db).Summary(ctx, "u2")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Balance != 5 || sum.XP != 0 || sum.Attributes["wisdom"] != 0 {
		t.Errorf("u2: balance %d, XP %d, wisdom %d; want 5, 0, 0", sum.Balance, sum.XP, sum.Attributes["wisdom"])
	}
	var tenths int
	if err := db.QueryRow(`SELECT SUM(amount) FROM coin_entry WHERE household_id = 'h1'`).Scan(&tenths); err != nil || tenths != 10 {
		t.Errorf("household share: %d tenths, %v; want 10 (1 coin)", tenths, err)
	}
}

// H5: a reported quest frees its place on Today and is not carried over;
// taking the report back needs the place again. It cannot be deleted.
func TestReportedQuestFreesTodayPlace(t *testing.T) {
	db, s := setup(t)
	householdOf(t, db)
	ctx := context.Background()
	quest, err := s.CreateTask(ctx, NewTask{UserID: "u1", HouseholdID: "h1", Title: "Mop", Points: 3}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.TakeQuest(ctx, Actor{UserID: "u2"}, "h1", quest, now); err != nil {
		t.Fatal(err)
	}
	onToday := func(id string) error { return s.PutOnToday(ctx, "u2", id, today, now) }
	if err := onToday(quest); err != nil {
		t.Fatal(err)
	}
	personal := func(title string) string {
		id, err := s.CreateTask(ctx, NewTask{UserID: "u2", Title: title, Points: 3}, now)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	for _, title := range []string{"Write", "Read"} {
		if err := onToday(personal(title)); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := s.CompleteTask(ctx, "u2", quest, now); err != nil {
		t.Fatal(err)
	}
	if err := onToday(personal("Run")); err != nil {
		t.Errorf("fourth door after the report: %v, want room", err)
	}
	if err := s.ReopenTask(ctx, "u2", quest, today, now); !errors.Is(err, ErrTodayFull) {
		t.Errorf("withdraw with a full Today: %v, want ErrTodayFull", err)
	}
	if err := s.DeleteHouseholdQuest(ctx, Actor{UserID: "u1", IsOwner: true}, "h1", quest, now); !errors.Is(err, ErrQuestReported) {
		t.Errorf("delete while reported: %v, want ErrQuestReported", err)
	}

	offer, err := s.CarryOverFor(ctx, "u2", "2026-12-06")
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range offer.Tasks {
		if task.ID == quest {
			t.Errorf("carry-over offers the reported quest")
		}
	}
}
