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
	IsWarden   bool   `json:"is_warden"`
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
	IsWarden   *bool   `json:"is_warden"`
	// FirstStep "" removes it; FirstStepDone checks it off (rules Q21, Q22).
	FirstStep     *string `json:"first_step"`
	FirstStepDone *bool   `json:"first_step_done"`
}

// taskResponse is the JSON representation of a task. done_at is null while
// the task is open.
type taskResponse struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Note       string `json:"note,omitempty"`
	Points     int    `json:"points,omitempty"`
	CategoryID string `json:"category_id,omitempty"`
	DueOn      string `json:"due_on,omitempty"`
	IsCourage  bool   `json:"is_courage"`
	IsWarden   bool   `json:"is_warden"`
	FirstStep  string `json:"first_step,omitempty"`
	// FirstStepDoneAt is set once the first step is checked off.
	FirstStepDoneAt *string `json:"first_step_done_at"`
	// SubtaskCount and SubtasksDone let a list show progress without
	// loading the subtasks.
	SubtaskCount int `json:"subtask_count"`
	SubtasksDone int `json:"subtasks_done"`
	// NextSubtask is the first open subtask in order, left out without one.
	NextSubtask *nextSubtaskResponse `json:"next_subtask,omitempty"`
	FocusDate   string               `json:"focus_date,omitempty"`
	// RoutineID and RoutineOn mark a routine's quest and its day (rule Q24).
	RoutineID string `json:"routine_id,omitempty"`
	RoutineOn string `json:"routine_on,omitempty"`
	// HouseholdID, CreatedBy and AssigneeID describe a household quest
	// (rules H1, H2); ReportedAt is set once its holder reported it done.
	HouseholdID string  `json:"household_id,omitempty"`
	CreatedBy   string  `json:"created_by,omitempty"`
	AssigneeID  *string `json:"assignee_id"`
	ReportedAt  *string `json:"reported_at"`
	DoneAt      *string `json:"done_at"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

// nextSubtaskResponse names the subtask Today offers to check off next.
type nextSubtaskResponse struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// deletedTaskResponse is a soft-deleted task that can still be restored.
type deletedTaskResponse struct {
	taskResponse
	DeletedAt string `json:"deleted_at"`
}

func newTaskResponse(t tasks.Task) taskResponse {
	resp := taskResponse{
		ID: t.ID, Title: t.Title, Note: t.Note, Points: t.Points, CategoryID: t.CategoryID,
		DueOn: t.DueOn, IsCourage: t.IsCourage, IsWarden: t.IsWarden, FirstStep: t.FirstStep,
		SubtaskCount: t.SubtaskCount, SubtasksDone: t.SubtasksDone, FocusDate: t.FocusDate, RoutineID: t.RoutineID, RoutineOn: t.RoutineOn, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
	if t.DoneAt != "" {
		resp.DoneAt = &t.DoneAt
	}
	if t.FirstStepDoneAt != "" {
		resp.FirstStepDoneAt = &t.FirstStepDoneAt
	}
	if t.HouseholdID != "" {
		resp.HouseholdID, resp.CreatedBy = t.HouseholdID, t.CreatedBy
		resp.AssigneeID, resp.ReportedAt = nullIfEmpty(t.AssigneeID), nullIfEmpty(t.ReportedAt)
	}
	if t.NextSubtaskID != "" {
		resp.NextSubtask = &nextSubtaskResponse{ID: t.NextSubtaskID, Title: t.NextSubtaskTitle}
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
	writeJSON(w, http.StatusOK, taskResponses(items))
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
		CategoryID: req.CategoryID, DueOn: req.DueOn, IsCourage: req.IsCourage, IsWarden: req.IsWarden,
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

// PATCH /me/tasks/{task}?date=
// The app's current date matters when points change (rule Q13).
func (s *Server) updateTask(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	today, ok := s.questDay(w, r)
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
		IsWarden: req.IsWarden, FirstStep: req.FirstStep, FirstStepDone: req.FirstStepDone, Today: today,
	}
	noContentOrFail(w, s.tasks.UpdateTask(r.Context(), userID, r.PathValue("task"), patch, s.now()))
}

// POST /me/tasks/{task}/complete
// coins tells the app what the task paid, 0 if it had paid before (rule G4);
// level_reached a new level those coins reached (rule G6);
// awaiting_confirmation that a household quest was reported done and waits
// for another member (rule H5).
func (s *Server) completeTask(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	c, err := s.tasks.CompleteTask(r.Context(), userID, r.PathValue("task"), s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		paidResponse
		AwaitingConfirmation bool `json:"awaiting_confirmation"`
	}{newPaidResponse(c.Paid), c.AwaitingConfirmation})
}

// POST /me/tasks/{task}/reopen?date=
func (s *Server) reopenTask(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if today, ok := s.questDay(w, r); ok {
		noContentOrFail(w, s.tasks.ReopenTask(r.Context(), userID, r.PathValue("task"), today, s.now()))
	}
}

// todayResponse lists the tasks on Today (rule Q14). open_main counts the
// open main quests against max_open_main.
type todayResponse struct {
	Date  string         `json:"date"`
	Main  []taskResponse `json:"main"`
	Quick []taskResponse `json:"quick"`
	// Routines are the quests of routines for this week (rule Q25).
	Routines    []taskResponse `json:"routines"`
	OpenMain    int            `json:"open_main"`
	MaxOpenMain int            `json:"max_open_main"`
	// CarryOver offers the open quests of an earlier day (rule Q15); null
	// when there is nothing to offer.
	CarryOver *carryOverResponse `json:"carry_over"`
	Streak    streakResponse     `json:"streak"`
	// WeeklyRest says whether the weekly rest is open and holds this week's
	// path (rules Q31, Q33).
	WeeklyRest weeklyRestState `json:"weekly_rest"`
}

// weeklyRestState is what Today shows of the weekly rest.
type weeklyRestState struct {
	Due  bool     `json:"due"`
	Path []string `json:"path"`
}

// streakResponse is the weekly streak (rules Q28-Q30): weeks done in a row,
// whether the user rests this week and whether this week is done.
type streakResponse struct {
	Weeks    int  `json:"weeks"`
	Resting  bool `json:"resting"`
	WeekDone bool `json:"week_done"`
}

// restWeekRequest marks the current week as a rest week or takes it off.
type restWeekRequest struct {
	Resting bool `json:"resting"`
}

// PUT /me/rest-week?date=
// The week is the one of the app's current date (rule Q29).
func (s *Server) setRestWeek(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	today, ok := s.questDay(w, r)
	if !ok {
		return
	}
	var req restWeekRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	noContentOrFail(w, s.tasks.SetResting(r.Context(), userID, today, req.Resting))
}

// carryOverResponse is the day still having open quests, with those quests.
type carryOverResponse struct {
	Date  string         `json:"date"`
	Tasks []taskResponse `json:"tasks"`
}

// carryOverRequest answers the offer: the picked quests of day From go on
// Today, the others back to the backlog.
type carryOverRequest struct {
	From    string   `json:"from"`
	TaskIDs []string `json:"task_ids"`
}

// GET /me/today?date=
func (s *Server) todayView(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	today, ok := s.questDay(w, r)
	if !ok {
		return
	}
	list, err := s.tasks.Today(r.Context(), userID, today, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	resp := todayResponse{Date: list.Date, Main: taskResponses(list.Main), Quick: taskResponses(list.Quick),
		Routines:    taskResponses(list.Routines),
		MaxOpenMain: tasks.MaxOpenMainQuests,
		Streak:      streakResponse{Weeks: list.Streak.Weeks, Resting: list.Streak.Resting, WeekDone: list.Streak.WeekDone},
		WeeklyRest:  weeklyRestState{Due: list.WeeklyRest.Due, Path: list.WeeklyRest.Path}}
	for _, t := range list.Main {
		if t.DoneAt == "" && t.ReportedAt == "" {
			resp.OpenMain++
		}
	}
	offer, err := s.tasks.CarryOverFor(r.Context(), userID, today)
	if err != nil {
		fail(w, err)
		return
	}
	if offer.Date != "" {
		resp.CarryOver = &carryOverResponse{Date: offer.Date, Tasks: taskResponses(offer.Tasks)}
	}
	writeJSON(w, http.StatusOK, resp)
}

// PUT /me/today/{task}?date=
func (s *Server) putOnToday(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if today, ok := s.questDay(w, r); ok {
		noContentOrFail(w, s.tasks.PutOnToday(r.Context(), userID, r.PathValue("task"), today, s.now()))
	}
}

// POST /me/today/carry-over?date=
func (s *Server) answerCarryOver(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	today, ok := s.questDay(w, r)
	if !ok {
		return
	}
	var req carryOverRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	noContentOrFail(w, s.tasks.AnswerCarryOver(r.Context(), userID, req.From, today, req.TaskIDs, s.now()))
}

// DELETE /me/today/{task}
func (s *Server) takeOffToday(w http.ResponseWriter, r *http.Request) {
	if userID, ok := s.requireUser(w, r); ok {
		noContentOrFail(w, s.tasks.TakeOffToday(r.Context(), userID, r.PathValue("task"), s.now()))
	}
}

// taskResponses converts a list of tasks.
func taskResponses(items []tasks.Task) []taskResponse {
	out := make([]taskResponse, 0, len(items))
	for _, t := range items {
		out = append(out, newTaskResponse(t))
	}
	return out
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

// questDay is today for the quest and coin endpoints: there the app's date may
// be at most a day away from the server's, as moving it ahead would pay coins
// early (rule Q34). Money endpoints keep any valid date through today.
func (s *Server) questDay(w http.ResponseWriter, r *http.Request) (string, bool) {
	today, ok := s.today(w, r)
	if !ok {
		return "", false
	}
	if err := tasks.CheckDay(today, s.now()); err != nil {
		fail(w, err)
		return "", false
	}
	return today, true
}
