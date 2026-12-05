package api

import (
	"encoding/json"
	"net/http"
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
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("patch: status %d, body %s", rec.Code, rec.Body)
	}
	rec = doToken(t, h, http.MethodGet, "/me/tasks/"+id, bob, nil)
	var task taskResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &task); err != nil {
		t.Fatal(err)
	}
	if task.Points != 8 || task.CategoryID != paperwork || task.DueOn != "2027-07-31" || !task.IsCourage || task.DoneAt != nil {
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
		{http.MethodPost, "/me/tasks/" + id + "/complete", http.StatusNoContent},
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
	tests := []struct {
		method, path string
		body         map[string]any
		want         int
	}{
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
