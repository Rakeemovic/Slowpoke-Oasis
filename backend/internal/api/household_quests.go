package api

import (
	"net/http"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/ledger"
	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/tasks"
)

// householdActor checks that the user belongs to the household in the path
// (404 otherwise) and returns them as an actor on its quest board.
func (s *Server) householdActor(w http.ResponseWriter, r *http.Request) (tasks.Actor, bool) {
	userID, role, ok := s.requireHouseholdMember(w, r)
	return tasks.Actor{UserID: userID, IsOwner: role == ledger.RoleOwner}, ok
}

// GET /households/{household}/quests?status=&limit=&offset=
func (s *Server) listHouseholdQuests(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.householdActor(w, r); !ok {
		return
	}
	q := r.URL.Query()
	limit, offset, err := parsePaging(q)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	items, err := s.tasks.ListTasks(r.Context(), tasks.ListFilter{
		HouseholdID: r.PathValue("household"), Status: tasks.Status(q.Get("status")), Limit: limit, Offset: offset,
	})
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, taskResponses(items))
}

// POST /households/{household}/quests
// Every member may add a quest; it starts in the household backlog (rule H1).
func (s *Server) createHouseholdQuest(w http.ResponseWriter, r *http.Request) {
	a, ok := s.householdActor(w, r)
	if !ok {
		return
	}
	var req taskRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := s.tasks.CreateTask(r.Context(), tasks.NewTask{
		UserID: a.UserID, HouseholdID: r.PathValue("household"), Title: req.Title, Note: req.Note,
		Points: req.Points, CategoryID: req.CategoryID, DueOn: req.DueOn, IsCourage: req.IsCourage, IsWarden: req.IsWarden,
	}, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// GET /households/{household}/quests/{quest}
func (s *Server) getHouseholdQuest(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.householdActor(w, r); !ok {
		return
	}
	t, err := s.tasks.GetHouseholdQuest(r.Context(), r.PathValue("household"), r.PathValue("quest"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newTaskResponse(t))
}

// PATCH /households/{household}/quests/{quest}?date=
// Only the creator and the owner may change a quest (rule H1). Household
// quests have no first step for now (400).
func (s *Server) updateHouseholdQuest(w http.ResponseWriter, r *http.Request) {
	a, ok := s.householdActor(w, r)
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
	if req.FirstStep != nil || req.FirstStepDone != nil {
		writeError(w, http.StatusBadRequest, "household quests have no first step")
		return
	}
	patch := tasks.TaskPatch{
		Title: req.Title, Note: req.Note, Points: req.Points, CategoryID: req.CategoryID,
		DueOn: req.DueOn, IsCourage: req.IsCourage, IsWarden: req.IsWarden, Today: today,
	}
	noContentOrFail(w, s.tasks.UpdateHouseholdQuest(r.Context(), a, r.PathValue("household"), r.PathValue("quest"), patch, s.now()))
}

// DELETE /households/{household}/quests/{quest}
func (s *Server) deleteHouseholdQuest(w http.ResponseWriter, r *http.Request) {
	a, ok := s.householdActor(w, r)
	if !ok {
		return
	}
	noContentOrFail(w, s.tasks.DeleteHouseholdQuest(r.Context(), a, r.PathValue("household"), r.PathValue("quest"), s.now()))
}

// POST /households/{household}/quests/{quest}/take
// A member pulls a quest from the backlog (rule H2).
func (s *Server) takeHouseholdQuest(w http.ResponseWriter, r *http.Request) {
	if a, ok := s.householdActor(w, r); ok {
		noContentOrFail(w, s.tasks.TakeQuest(r.Context(), a, r.PathValue("household"), r.PathValue("quest"), s.now()))
	}
}

// PUT /households/{household}/quests/{quest}/assignee
// The owner pushes a quest to a member (rule H2).
func (s *Server) assignHouseholdQuest(w http.ResponseWriter, r *http.Request) {
	a, ok := s.householdActor(w, r)
	if !ok {
		return
	}
	var req struct {
		UserID string `json:"user_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	noContentOrFail(w, s.tasks.AssignQuest(r.Context(), a, r.PathValue("household"), r.PathValue("quest"), req.UserID, s.now()))
}

// POST /households/{household}/quests/{quest}/give-back
// The holder rejects or gives back a quest; it returns to the backlog (rule H2).
func (s *Server) giveBackHouseholdQuest(w http.ResponseWriter, r *http.Request) {
	if a, ok := s.householdActor(w, r); ok {
		noContentOrFail(w, s.tasks.GiveBackQuest(r.Context(), a, r.PathValue("household"), r.PathValue("quest"), s.now()))
	}
}

// POST /households/{household}/quests/{quest}/confirm
// Another member confirms a reported quest; this is final (rule H5).
func (s *Server) confirmHouseholdQuest(w http.ResponseWriter, r *http.Request) {
	if a, ok := s.householdActor(w, r); ok {
		noContentOrFail(w, s.tasks.ConfirmQuest(r.Context(), a, r.PathValue("household"), r.PathValue("quest"), s.now()))
	}
}

// PUT /households/{household}/members/{user}/confirm-right
// The owner takes away or gives back a member's right to confirm (rule H6).
func (s *Server) setConfirmRight(w http.ResponseWriter, r *http.Request) {
	a, ok := s.householdActor(w, r)
	if !ok {
		return
	}
	var req struct {
		Allowed *bool `json:"allowed"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Allowed == nil {
		writeError(w, http.StatusBadRequest, "allowed is required")
		return
	}
	noContentOrFail(w, s.tasks.SetConfirmRight(r.Context(), a, r.PathValue("household"), r.PathValue("user"), *req.Allowed))
}
