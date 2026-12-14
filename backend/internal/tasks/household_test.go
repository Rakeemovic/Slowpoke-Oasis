package tasks

import (
	"context"
	"database/sql"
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
