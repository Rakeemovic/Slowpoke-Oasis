package api

import (
	"net/http"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/tasks"
)

// routineRequest is the JSON body for creating a routine. Title and at least
// one weekday (1 Monday to 7 Sunday) are required (rule Q23).
type routineRequest struct {
	Title          string `json:"title"`
	Points         int    `json:"points"`
	CategoryID     string `json:"category_id"`
	IsCourage      bool   `json:"is_courage"`
	Weekdays       []int  `json:"weekdays"`
	EveryOtherWeek bool   `json:"every_other_week"`
}

// routinePatchRequest changes a routine; left-out fields stay unchanged.
type routinePatchRequest struct {
	Title          *string `json:"title"`
	Points         *int    `json:"points"`
	CategoryID     *string `json:"category_id"`
	IsCourage      *bool   `json:"is_courage"`
	Weekdays       *[]int  `json:"weekdays"`
	EveryOtherWeek *bool   `json:"every_other_week"`
	Archived       *bool   `json:"archived"`
}

// routineResponse is the JSON representation of a routine.
type routineResponse struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Points         int    `json:"points,omitempty"`
	CategoryID     string `json:"category_id,omitempty"`
	IsCourage      bool   `json:"is_courage"`
	Weekdays       []int  `json:"weekdays"`
	EveryOtherWeek bool   `json:"every_other_week"`
	StartsOn       string `json:"starts_on"`
	Archived       bool   `json:"archived"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

func newRoutineResponse(r tasks.Routine) routineResponse {
	return routineResponse{
		ID: r.ID, Title: r.Title, Points: r.Points, CategoryID: r.CategoryID, IsCourage: r.IsCourage,
		Weekdays: r.Weekdays, EveryOtherWeek: r.EveryOtherWeek, StartsOn: r.StartsOn, Archived: r.Archived,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// GET /me/routines
func (s *Server) listRoutines(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	items, err := s.tasks.ListRoutines(r.Context(), userID)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]routineResponse, 0, len(items))
	for _, item := range items {
		out = append(out, newRoutineResponse(item))
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /me/routines?date=
// The app's current date is when the routine starts (rule Q24).
func (s *Server) createRoutine(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	today, ok := s.questDay(w, r)
	if !ok {
		return
	}
	var req routineRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	id, err := s.tasks.CreateRoutine(r.Context(), tasks.NewRoutine{
		UserID: userID, Title: req.Title, Points: req.Points, CategoryID: req.CategoryID, IsCourage: req.IsCourage,
		Weekdays: req.Weekdays, EveryOtherWeek: req.EveryOtherWeek, StartsOn: today,
	}, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// GET /me/routines/{routine}
func (s *Server) getRoutine(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	routine, err := s.tasks.GetRoutine(r.Context(), userID, r.PathValue("routine"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newRoutineResponse(routine))
}

// PATCH /me/routines/{routine}?date=
// The app's current date matters when archiving (rule Q27).
func (s *Server) updateRoutine(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	today, ok := s.questDay(w, r)
	if !ok {
		return
	}
	var req routinePatchRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	patch := tasks.RoutinePatch{
		Today: today, Title: req.Title, Points: req.Points, CategoryID: req.CategoryID, IsCourage: req.IsCourage,
		Weekdays: req.Weekdays, EveryOtherWeek: req.EveryOtherWeek, Archived: req.Archived,
	}
	noContentOrFail(w, s.tasks.UpdateRoutine(r.Context(), userID, r.PathValue("routine"), patch, s.now()))
}
