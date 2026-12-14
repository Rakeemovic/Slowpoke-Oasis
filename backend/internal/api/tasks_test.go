package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/tasks"
)

func decodeTasks(t *testing.T, body []byte) []taskResponse {
	t.Helper()
	var out []taskResponse
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return out
}

// A new account brings its task categories; tasks are captured with a title
// only, changed, completed, deleted and restored over HTTP (rules Q1-Q9).
func TestTasksOverHTTP(t *testing.T) {
	h := newTestHandler(t)
	_, bob := register(t, h, "bob")
	_, alice := register(t, h, "alice")

	rec := doToken(t, h, http.MethodGet, "/me/task-categories", bob, nil)
	var categories []taskCategoryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &categories); err != nil || len(categories) != 19 {
		t.Fatalf("categories: %d, %v; want 19 defaults", len(categories), err)
	}
	var paperwork string
	for _, c := range categories {
		if c.Name == "Paperwork" {
			paperwork = c.ID
			if c.Attribute != "intelligence" {
				t.Errorf("Paperwork attribute = %q, want intelligence", c.Attribute)
			}
		}
	}

	rec = doToken(t, h, http.MethodPost, "/me/tasks", bob, map[string]any{"title": "Tax return"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: status %d, body %s", rec.Code, rec.Body)
	}
	id := decodeID(t, rec.Body.Bytes())
	rec = doToken(t, h, http.MethodPatch, "/me/tasks/"+id, bob, map[string]any{
		"points": 8, "category_id": paperwork, "due_on": "2027-07-31", "is_courage": true,
		"first_step": "Open the folder", "first_step_done": true,
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("patch: status %d, body %s", rec.Code, rec.Body)
	}
	rec = doToken(t, h, http.MethodGet, "/me/tasks/"+id, bob, nil)
	var task taskResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &task); err != nil {
		t.Fatal(err)
	}
	if task.Points != 8 || task.CategoryID != paperwork || task.DueOn != "2027-07-31" || !task.IsCourage || task.DoneAt != nil ||
		task.FirstStep != "Open the folder" || task.FirstStepDoneAt == nil {
		t.Errorf("task = %+v", task)
	}

	// Alice cannot see or touch Bob's task: it does not exist for her.
	for _, req := range []struct{ method, path string }{
		{http.MethodGet, "/me/tasks/" + id},
		{http.MethodPost, "/me/tasks/" + id + "/complete"},
		{http.MethodDelete, "/me/tasks/" + id},
	} {
		if rec := doToken(t, h, req.method, req.path, alice, nil); rec.Code != http.StatusNotFound {
			t.Errorf("alice %s %s: status %d, want 404", req.method, req.path, rec.Code)
		}
	}
	if got := decodeTasks(t, doToken(t, h, http.MethodGet, "/me/tasks", alice, nil).Body.Bytes()); len(got) != 0 {
		t.Errorf("alice lists %+v, want nothing", got)
	}

	steps := []struct {
		method, path string
		want         int
	}{
		{http.MethodPost, "/me/tasks/" + id + "/complete", http.StatusOK},
		{http.MethodPost, "/me/tasks/" + id + "/complete", http.StatusConflict},
		{http.MethodPost, "/me/tasks/" + id + "/reopen", http.StatusNoContent},
		{http.MethodDelete, "/me/tasks/" + id, http.StatusNoContent},
		{http.MethodGet, "/me/tasks/" + id, http.StatusNotFound},
		{http.MethodPost, "/me/tasks/" + id + "/restore", http.StatusNoContent},
		{http.MethodGet, "/me/tasks?status=open", http.StatusOK},
		{http.MethodGet, "/me/tasks?status=late", http.StatusBadRequest},
	}
	for _, st := range steps {
		if rec := doToken(t, h, st.method, st.path, bob, nil); rec.Code != st.want {
			t.Errorf("%s %s: status %d, want %d (body %s)", st.method, st.path, rec.Code, st.want, rec.Body)
		}
	}
	if got := decodeTasks(t, doToken(t, h, http.MethodGet, "/me/tasks?status=open", bob, nil).Body.Bytes()); len(got) != 1 || got[0].ID != id {
		t.Errorf("open tasks = %+v, want the restored task", got)
	}
}

func TestTaskValidationOverHTTP(t *testing.T) {
	h := newTestHandler(t)
	_, bob := register(t, h, "bob")
	type taskCase struct {
		method, path string
		body         map[string]any
		want         int
	}
	tests := []taskCase{
		{http.MethodPost, "/me/tasks", map[string]any{"title": " "}, http.StatusBadRequest},
		{http.MethodPost, "/me/tasks", map[string]any{"title": "x", "points": 4}, http.StatusBadRequest},
		{http.MethodPost, "/me/tasks", map[string]any{"title": "x", "due_on": "31.07.2027"}, http.StatusBadRequest},
		{http.MethodPost, "/me/tasks", map[string]any{"title": "x", "category_id": "nope"}, http.StatusNotFound},
		{http.MethodPost, "/me/task-categories", map[string]any{"name": "Garden"}, http.StatusConflict},
		{http.MethodPost, "/me/task-categories", map[string]any{"name": "Magic", "attribute": "luck"}, http.StatusBadRequest},
		{http.MethodPost, "/me/task-categories", map[string]any{"name": "Music", "attribute": "dexterity"}, http.StatusCreated},
		{http.MethodPatch, "/me/task-categories/nope", map[string]any{"archived": true}, http.StatusNotFound},
		{http.MethodGet, "/me/tasks", nil, http.StatusOK},
	}
	rec := doToken(t, h, http.MethodPost, "/me/tasks", bob, map[string]any{"title": "Stepless"})
	stepless := "/me/tasks/" + decodeID(t, rec.Body.Bytes())
	tests = append(tests,
		taskCase{http.MethodPatch, stepless, map[string]any{"first_step_done": true}, http.StatusConflict},
		taskCase{http.MethodPatch, stepless, map[string]any{"first_step": strings.Repeat("x", 201)}, http.StatusBadRequest},
	)
	for _, tt := range tests {
		if rec := doToken(t, h, tt.method, tt.path, bob, tt.body); rec.Code != tt.want {
			t.Errorf("%s %s %v: status %d, want %d (body %s)", tt.method, tt.path, tt.body, rec.Code, tt.want, rec.Body)
		}
	}
	if rec := doToken(t, h, http.MethodGet, "/me/tasks", "", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("without login: status %d, want 401", rec.Code)
	}
}

// Deleting the account removes the user's tasks and task categories (rule Q11).
func TestAccountDeletionRemovesTasks(t *testing.T) {
	s := newTestServer(t)
	h := s.Routes()
	bobID, bob := register(t, h, "bob")
	if rec := doToken(t, h, http.MethodPost, "/me/tasks", bob, map[string]any{"title": "Mine"}); rec.Code != http.StatusCreated {
		t.Fatalf("create: status %d", rec.Code)
	}
	if rec := doToken(t, h, http.MethodDelete, "/auth/account", bob, map[string]any{"password": testPassword}); rec.Code != http.StatusNoContent {
		t.Fatalf("delete account: status %d, body %s", rec.Code, rec.Body)
	}
	for _, f := range []func() (int, error){
		func() (int, error) {
			l, err := s.tasks.ListTasks(t.Context(), tasks.ListFilter{UserID: bobID})
			return len(l), err
		},
		func() (int, error) { l, err := s.tasks.ListCategories(t.Context(), bobID); return len(l), err },
	} {
		if n, err := f(); err != nil || n != 0 {
			t.Errorf("left after deletion: %d, %v; want 0", n, err)
		}
	}
}

// Today over HTTP: putting quests on the day, the limit of 3 open main
// quests, quick quests apart, and the date from ?date= (rules Q12-Q14).
func TestTodayOverHTTP(t *testing.T) {
	h := newTestHandlerOn(t, "2026-12-05")
	_, bob := register(t, h, "bob")
	newTask := func(title string, points int) string {
		rec := doToken(t, h, http.MethodPost, "/me/tasks", bob, map[string]any{"title": title, "points": points})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s: status %d", title, rec.Code)
		}
		return decodeID(t, rec.Body.Bytes())
	}
	ids := []string{newTask("a", 2), newTask("b", 3), newTask("c", 5), newTask("d", 8)}
	quick := newTask("q", 1)

	for i, id := range append(ids, quick) {
		want := http.StatusNoContent
		if i == 3 {
			want = http.StatusConflict
		}
		if rec := doToken(t, h, http.MethodPut, "/me/today/"+id+"?date=2026-12-05", bob, nil); rec.Code != want {
			t.Errorf("put task %d: status %d, want %d (body %s)", i, rec.Code, want, rec.Body)
		}
	}
	rec := doToken(t, h, http.MethodGet, "/me/today?date=2026-12-05", bob, nil)
	var today todayResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &today); err != nil {
		t.Fatal(err)
	}
	if today.Date != "2026-12-05" || len(today.Main) != 3 || len(today.Quick) != 1 ||
		today.OpenMain != 3 || today.MaxOpenMain != 3 || today.Main[0].FocusDate != "2026-12-05" {
		t.Errorf("today = %+v", today)
	}

	steps := []struct {
		method, path string
		want         int
	}{
		{http.MethodPost, "/me/tasks/" + ids[0] + "/complete", http.StatusOK},
		{http.MethodPut, "/me/today/" + ids[3] + "?date=2026-12-05", http.StatusNoContent},
		{http.MethodPost, "/me/tasks/" + ids[0] + "/reopen?date=2026-12-05", http.StatusConflict},
		{http.MethodDelete, "/me/today/" + ids[3], http.StatusNoContent},
		{http.MethodPost, "/me/tasks/" + ids[0] + "/reopen?date=2026-12-05", http.StatusNoContent},
		{http.MethodPut, "/me/today/" + ids[3] + "?date=5.12.2026", http.StatusBadRequest},
		{http.MethodGet, "/me/today?date=2026-12-06", http.StatusOK},
	}
	for _, st := range steps {
		if rec := doToken(t, h, st.method, st.path, bob, nil); rec.Code != st.want {
			t.Errorf("%s %s: status %d, want %d (body %s)", st.method, st.path, rec.Code, st.want, rec.Body)
		}
	}
	if rec := doToken(t, h, http.MethodPatch, "/me/tasks/"+quick+"?date=2026-12-05", bob, map[string]any{"points": 2}); rec.Code != http.StatusConflict {
		t.Errorf("quick to S on a full day: status %d, want 409", rec.Code)
	}
	rec = doToken(t, h, http.MethodGet, "/me/today?date=2026-12-06", bob, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &today); err != nil || len(today.Main) != 0 || len(today.Quick) != 0 {
		t.Errorf("next day = %+v, %v; want empty lists", today, err)
	}
}

// Today offers yesterday's open quests and the answer picks some up (rule Q15).
func TestCarryOverOverHTTP(t *testing.T) {
	h := newTestHandlerOn(t, "2026-12-05")
	_, bob := register(t, h, "bob")
	var ids []string
	for _, title := range []string{"a", "b"} {
		rec := doToken(t, h, http.MethodPost, "/me/tasks", bob, map[string]any{"title": title})
		id := decodeID(t, rec.Body.Bytes())
		if rec := doToken(t, h, http.MethodPut, "/me/today/"+id+"?date=2026-12-04", bob, nil); rec.Code != http.StatusNoContent {
			t.Fatalf("put %s: status %d", title, rec.Code)
		}
		ids = append(ids, id)
	}

	var today todayResponse
	rec := doToken(t, h, http.MethodGet, "/me/today?date=2026-12-05", bob, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &today); err != nil {
		t.Fatal(err)
	}
	if today.CarryOver == nil || today.CarryOver.Date != "2026-12-04" || len(today.CarryOver.Tasks) != 2 {
		t.Fatalf("carry_over = %+v, want yesterday's two quests", today.CarryOver)
	}

	answers := []struct {
		body map[string]any
		want int
	}{
		{map[string]any{"from": "2026-12-03", "task_ids": []string{ids[0]}}, http.StatusConflict},
		{map[string]any{"from": "2026-12-04", "task_ids": []string{"nope"}}, http.StatusConflict},
		{map[string]any{"from": "2026-12-04", "task_ids": []string{ids[0]}}, http.StatusNoContent},
	}
	for _, a := range answers {
		if rec := doToken(t, h, http.MethodPost, "/me/today/carry-over?date=2026-12-05", bob, a.body); rec.Code != a.want {
			t.Errorf("answer %v: status %d, want %d (body %s)", a.body, rec.Code, a.want, rec.Body)
		}
	}
	rec = doToken(t, h, http.MethodGet, "/me/today?date=2026-12-05", bob, nil)
	today = todayResponse{}
	if err := json.Unmarshal(rec.Body.Bytes(), &today); err != nil {
		t.Fatal(err)
	}
	if today.CarryOver != nil || len(today.Main) != 1 || today.Main[0].ID != ids[0] {
		t.Errorf("today after answering = %+v, want only a and no offer", today)
	}
}

// TestQuestDayNearServer checks rule Q34: quest and coin endpoints take the
// app's date only within a day of the server's; money endpoints take any.
func TestQuestDayNearServer(t *testing.T) {
	h := newTestHandlerOn(t, "2026-12-14")
	_, bob := register(t, h, "bob")
	for date, want := range map[string]int{
		"2026-12-13": http.StatusOK,
		"2026-12-15": http.StatusOK,
		"2026-12-16": http.StatusBadRequest,
		"2026-12-07": http.StatusBadRequest,
	} {
		if rec := doToken(t, h, http.MethodGet, "/me/today?date="+date, bob, nil); rec.Code != want {
			t.Errorf("today on %s: status %d, want %d", date, rec.Code, want)
		}
	}
	if rec := doToken(t, h, http.MethodGet, "/me/today", bob, nil); rec.Code != http.StatusOK {
		t.Errorf("today without a date: status %d, want 200", rec.Code)
	}

	var me struct {
		PersonalLedgerID string `json:"personal_ledger_id"`
	}
	if err := json.Unmarshal(doToken(t, h, http.MethodGet, "/me", bob, nil).Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	if rec := doToken(t, h, http.MethodGet, "/ledgers/"+me.PersonalLedgerID+"/safe-to-spend?date=2027-03-01", bob, nil); rec.Code != http.StatusOK {
		t.Errorf("safe to spend far ahead: status %d, want 200", rec.Code)
	}
}
