package api

import (
	"net/http"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/tasks"
)

// subtaskRequest is the JSON body for creating a subtask. Only title is
// required; points is a size only a warden's subtasks may have.
type subtaskRequest struct {
	Title  string `json:"title"`
	Points int    `json:"points"`
}

// subtaskPatchRequest is the JSON body for changing a subtask. Fields that
// are left out stay unchanged; 0 removes the size.
type subtaskPatchRequest struct {
	Title  *string `json:"title"`
	Points *int    `json:"points"`
}

// subtaskOrderRequest lists every subtask of a task in the new order.
type subtaskOrderRequest struct {
	IDs []string `json:"ids"`
}

// completeSubtaskResponse answers checking off a subtask.
type completeSubtaskResponse struct {
	TaskDone bool `json:"task_done"`
	paidResponse
}

// subtaskResponse is the JSON representation of a subtask. done_at is null
// while the subtask is open.
type subtaskResponse struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Points    int     `json:"points,omitempty"`
	Position  int     `json:"position"`
	DoneAt    *string `json:"done_at"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

// GET /me/tasks/{task}/subtasks
func (s *Server) listSubtasks(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	items, err := s.tasks.ListSubtasks(r.Context(), userID, r.PathValue("task"))
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]subtaskResponse, 0, len(items))
	for _, st := range items {
		resp := subtaskResponse{ID: st.ID, Title: st.Title, Points: st.Points, Position: st.Position,
			CreatedAt: st.CreatedAt, UpdatedAt: st.UpdatedAt}
		if st.DoneAt != "" {
			resp.DoneAt = &st.DoneAt
		}
		out = append(out, resp)
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /me/tasks/{task}/subtasks
func (s *Server) createSubtask(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var req subtaskRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := s.tasks.CreateSubtask(r.Context(), userID, r.PathValue("task"), req.Title, req.Points, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// PATCH /me/tasks/{task}/subtasks/{subtask}
func (s *Server) updateSubtask(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var req subtaskPatchRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	patch := tasks.SubtaskPatch{Title: req.Title, Points: req.Points}
	noContentOrFail(w, s.tasks.UpdateSubtask(r.Context(), userID, r.PathValue("task"), r.PathValue("subtask"), patch, s.now()))
}

// DELETE /me/tasks/{task}/subtasks/{subtask}
func (s *Server) deleteSubtask(w http.ResponseWriter, r *http.Request) {
	if userID, ok := s.requireUser(w, r); ok {
		noContentOrFail(w, s.tasks.DeleteSubtask(r.Context(), userID, r.PathValue("task"), r.PathValue("subtask")))
	}
}

// PUT /me/tasks/{task}/subtasks/order
func (s *Server) reorderSubtasks(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var req subtaskOrderRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	noContentOrFail(w, s.tasks.ReorderSubtasks(r.Context(), userID, r.PathValue("task"), req.IDs, s.now()))
}

// POST /me/tasks/{task}/subtasks/{subtask}/complete
// task_done tells the app that this was the last open subtask, so the task
// is done now as well (rule Q20); coins what the subtask and, if so, the task
// paid (rules G2, G4) and level_reached a new level (rule G6).
func (s *Server) completeSubtask(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	taskDone, paid, err := s.tasks.CompleteSubtask(r.Context(), userID, r.PathValue("task"), r.PathValue("subtask"), s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, completeSubtaskResponse{TaskDone: taskDone, paidResponse: newPaidResponse(paid)})
}

// POST /me/tasks/{task}/subtasks/{subtask}/reopen?date=
// The app's current date matters when the task is reopened too (rule Q13).
func (s *Server) reopenSubtask(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if today, ok := s.questDay(w, r); ok {
		noContentOrFail(w, s.tasks.ReopenSubtask(r.Context(), userID, r.PathValue("task"), r.PathValue("subtask"), today, s.now()))
	}
}
