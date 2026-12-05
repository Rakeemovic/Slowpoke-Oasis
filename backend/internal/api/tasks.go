package api

import (
	"net/http"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/tasks"
)

// taskRequest is the JSON body for creating a task. Only title is required.
type taskRequest struct {
	Title      string `json:"title"`
	Note       string `json:"note"`
	Points     int    `json:"points"`
	CategoryID string `json:"category_id"`
	DueOn      string `json:"due_on"`
	IsCourage  bool   `json:"is_courage"`
}

// taskPatchRequest is the JSON body for changing a task. Fields that are left
// out stay unchanged; "" or 0 removes an optional value.
type taskPatchRequest struct {
	Title      *string `json:"title"`
	Note       *string `json:"note"`
	Points     *int    `json:"points"`
	CategoryID *string `json:"category_id"`
	DueOn      *string `json:"due_on"`
	IsCourage  *bool   `json:"is_courage"`
}

// taskResponse is the JSON representation of a task. done_at is null while
// the task is open.
type taskResponse struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Note       string  `json:"note,omitempty"`
	Points     int     `json:"points,omitempty"`
	CategoryID string  `json:"category_id,omitempty"`
	DueOn      string  `json:"due_on,omitempty"`
	IsCourage  bool    `json:"is_courage"`
	DoneAt     *string `json:"done_at"`
	CreatedAt  string  `json:"created_at"`
	UpdatedAt  string  `json:"updated_at"`
}

// deletedTaskResponse is a soft-deleted task that can still be restored.
type deletedTaskResponse struct {
	taskResponse
	DeletedAt string `json:"deleted_at"`
}

func newTaskResponse(t tasks.Task) taskResponse {
	resp := taskResponse{
		ID: t.ID, Title: t.Title, Note: t.Note, Points: t.Points, CategoryID: t.CategoryID,
		DueOn: t.DueOn, IsCourage: t.IsCourage, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
	if t.DoneAt != "" {
		resp.DoneAt = &t.DoneAt
	}
	return resp
}

// GET /me/tasks?status=&limit=&offset=
func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, offset, err := parsePaging(q)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	items, err := s.tasks.ListTasks(r.Context(), tasks.ListFilter{
		UserID: userID, Status: tasks.Status(q.Get("status")), Limit: limit, Offset: offset,
	})
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]taskResponse, 0, len(items))
	for _, t := range items {
		out = append(out, newTaskResponse(t))
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /me/tasks
func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var req taskRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := s.tasks.CreateTask(r.Context(), tasks.NewTask{
		UserID: userID, Title: req.Title, Note: req.Note, Points: req.Points,
		CategoryID: req.CategoryID, DueOn: req.DueOn, IsCourage: req.IsCourage,
	}, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// GET /me/tasks/{task}
func (s *Server) getTask(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	t, err := s.tasks.GetTask(r.Context(), userID, r.PathValue("task"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newTaskResponse(t))
}

// PATCH /me/tasks/{task}
func (s *Server) updateTask(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var req taskPatchRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	patch := tasks.TaskPatch{
		Title: req.Title, Note: req.Note, Points: req.Points,
		CategoryID: req.CategoryID, DueOn: req.DueOn, IsCourage: req.IsCourage,
	}
	noContentOrFail(w, s.tasks.UpdateTask(r.Context(), userID, r.PathValue("task"), patch, s.now()))
}

// POST /me/tasks/{task}/complete
func (s *Server) completeTask(w http.ResponseWriter, r *http.Request) {
	if userID, ok := s.requireUser(w, r); ok {
		noContentOrFail(w, s.tasks.CompleteTask(r.Context(), userID, r.PathValue("task"), s.now()))
	}
}

// POST /me/tasks/{task}/reopen
func (s *Server) reopenTask(w http.ResponseWriter, r *http.Request) {
	if userID, ok := s.requireUser(w, r); ok {
		noContentOrFail(w, s.tasks.ReopenTask(r.Context(), userID, r.PathValue("task"), s.now()))
	}
}

// DELETE /me/tasks/{task}
func (s *Server) deleteTask(w http.ResponseWriter, r *http.Request) {
	if userID, ok := s.requireUser(w, r); ok {
		noContentOrFail(w, s.tasks.DeleteTask(r.Context(), userID, r.PathValue("task"), s.now()))
	}
}

// POST /me/tasks/{task}/restore
func (s *Server) restoreTask(w http.ResponseWriter, r *http.Request) {
	if userID, ok := s.requireUser(w, r); ok {
		noContentOrFail(w, s.tasks.RestoreTask(r.Context(), userID, r.PathValue("task"), s.now()))
	}
}

// GET /me/tasks/deleted?limit=&offset=
func (s *Server) listDeletedTasks(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	limit, offset, err := parsePaging(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	items, err := s.tasks.ListDeletedTasks(r.Context(), userID, s.now(), limit, offset)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]deletedTaskResponse, 0, len(items))
	for _, d := range items {
		out = append(out, deletedTaskResponse{taskResponse: newTaskResponse(d.Task), DeletedAt: d.DeletedAt})
	}
	writeJSON(w, http.StatusOK, out)
}

// taskCategoryRequest is the JSON body for creating a task category.
type taskCategoryRequest struct {
	Name      string          `json:"name"`
	Attribute tasks.Attribute `json:"attribute"`
}

// taskCategoryPatchRequest is the JSON body for changing a task category.
// Fields that are left out stay unchanged; "" removes the attribute.
type taskCategoryPatchRequest struct {
	Name      *string          `json:"name"`
	Attribute *tasks.Attribute `json:"attribute"`
	Archived  *bool            `json:"archived"`
}

// taskCategoryResponse is the JSON representation of a task category.
type taskCategoryResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Attribute string `json:"attribute,omitempty"`
	Archived  bool   `json:"archived"`
	TaskCount int    `json:"task_count"`
}

// GET /me/task-categories
func (s *Server) listTaskCategories(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	items, err := s.tasks.ListCategories(r.Context(), userID)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]taskCategoryResponse, 0, len(items))
	for _, c := range items {
		out = append(out, taskCategoryResponse{
			ID: c.ID, Name: c.Name, Attribute: string(c.Attribute), Archived: c.Archived, TaskCount: c.TaskCount,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /me/task-categories
func (s *Server) createTaskCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var req taskCategoryRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := s.tasks.CreateCategory(r.Context(), tasks.NewCategory{
		UserID: userID, Name: req.Name, Attribute: req.Attribute,
	}, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// PATCH /me/task-categories/{category}
func (s *Server) updateTaskCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	var req taskCategoryPatchRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	patch := tasks.CategoryPatch{Name: req.Name, Attribute: req.Attribute, Archived: req.Archived}
	noContentOrFail(w, s.tasks.UpdateCategory(r.Context(), userID, r.PathValue("category"), patch))
}

// noContentOrFail answers 204 for a change that worked, else the error.
func noContentOrFail(w http.ResponseWriter, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
