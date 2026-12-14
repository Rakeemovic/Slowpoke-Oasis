package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// Subtasks over HTTP: a warden's sized subtasks, the order, completing the
// task with the last subtask and the status codes (rules Q16-Q20).
func TestSubtasksOverHTTP(t *testing.T) {
	h := newTestHandlerOn(t, "2026-12-05")
	_, bob := register(t, h, "bob")
	_, alice := register(t, h, "alice")

	rec := doToken(t, h, http.MethodPost, "/me/tasks", bob, map[string]any{"title": "Move house", "is_warden": true})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create task: status %d, body %s", rec.Code, rec.Body)
	}
	task := decodeID(t, rec.Body.Bytes())
	base := "/me/tasks/" + task + "/subtasks"

	add := func(title string, points int) string {
		t.Helper()
		rec := doToken(t, h, http.MethodPost, base, bob, map[string]any{"title": title, "points": points})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create subtask %q: status %d, body %s", title, rec.Code, rec.Body)
		}
		return decodeID(t, rec.Body.Bytes())
	}
	pack, van := add("Pack books", 3), add("Order van", 0)

	if rec := doToken(t, h, http.MethodPut, base+"/order", bob, map[string]any{"ids": []string{van, pack}}); rec.Code != http.StatusNoContent {
		t.Fatalf("reorder: status %d, body %s", rec.Code, rec.Body)
	}
	var list []subtaskResponse
	if err := json.Unmarshal(doToken(t, h, http.MethodGet, base, bob, nil).Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != van || list[1].Points != 3 || list[0].DoneAt != nil {
		t.Errorf("subtasks = %+v, want van first, books with 3 points, both open", list)
	}

	complete := func(id string) bool {
		t.Helper()
		rec := doToken(t, h, http.MethodPost, base+"/"+id+"/complete", bob, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("complete: status %d, body %s", rec.Code, rec.Body)
		}
		var resp struct {
			TaskDone bool `json:"task_done"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp.TaskDone
	}
	if complete(van) {
		t.Error("task done after the first of two subtasks")
	}
	var mid taskResponse
	if err := json.Unmarshal(doToken(t, h, http.MethodGet, "/me/tasks/"+task, bob, nil).Body.Bytes(), &mid); err != nil {
		t.Fatal(err)
	}
	if mid.NextSubtask == nil || mid.NextSubtask.ID != pack || mid.NextSubtask.Title != "Pack books" {
		t.Errorf("next_subtask = %+v, want Pack books", mid.NextSubtask)
	}
	if !complete(pack) {
		t.Error("task not done after the last subtask")
	}
	var got taskResponse
	if err := json.Unmarshal(doToken(t, h, http.MethodGet, "/me/tasks/"+task, bob, nil).Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.DoneAt == nil || !got.IsWarden || got.SubtaskCount != 2 || got.SubtasksDone != 2 || got.NextSubtask != nil {
		t.Errorf("task = %+v, want done warden with 2 of 2 subtasks done", got)
	}

	for _, st := range []struct {
		name, method, path, token string
		body                      any
		want                      int
	}{
		{"add to done task", http.MethodPost, base, bob, map[string]any{"title": "Late"}, http.StatusConflict},
		{"complete again", http.MethodPost, base + "/" + van + "/complete", bob, nil, http.StatusConflict},
		{"reopen reopens task", http.MethodPost, base + "/" + van + "/reopen?date=2026-12-05", bob, nil, http.StatusNoContent},
		{"reopen open one", http.MethodPost, base + "/" + van + "/reopen?date=2026-12-05", bob, nil, http.StatusConflict},
		{"size L", http.MethodPatch, base + "/" + van, bob, map[string]any{"points": 5}, http.StatusBadRequest},
		{"empty title", http.MethodPatch, base + "/" + van, bob, map[string]any{"title": " "}, http.StatusBadRequest},
		{"incomplete order", http.MethodPut, base + "/order", bob, map[string]any{"ids": []string{van}}, http.StatusBadRequest},
		{"unknown subtask", http.MethodDelete, base + "/nope", bob, nil, http.StatusNotFound},
		{"foreign list", http.MethodGet, base, alice, nil, http.StatusNotFound},
		{"foreign add", http.MethodPost, base, alice, map[string]any{"title": "Mine"}, http.StatusNotFound},
		{"foreign delete", http.MethodDelete, base + "/" + van, alice, nil, http.StatusNotFound},
		{"delete", http.MethodDelete, base + "/" + van, bob, nil, http.StatusNoContent},
	} {
		if rec := doToken(t, h, st.method, st.path, st.token, st.body); rec.Code != st.want {
			t.Errorf("%s: status %d, want %d (body %s)", st.name, rec.Code, st.want, rec.Body)
		}
	}

	// A normal task's subtasks have no size.
	rec = doToken(t, h, http.MethodPost, "/me/tasks", bob, map[string]any{"title": "Clean up"})
	normal := decodeID(t, rec.Body.Bytes())
	rec = doToken(t, h, http.MethodPost, "/me/tasks/"+normal+"/subtasks", bob, map[string]any{"title": "Desk", "points": 2})
	if rec.Code != http.StatusConflict {
		t.Errorf("sized subtask of a normal task: status %d, want 409", rec.Code)
	}
}
