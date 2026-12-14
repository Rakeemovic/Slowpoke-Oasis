package api

import "net/http"

// weeklyRestResponse is the weekly rest of today with its campfire report
// (rules Q31-Q33): the quests completed and coins earned in the seven days
// before the rest day, the streak and the level.
type weeklyRestResponse struct {
	RestOn      string         `json:"rest_on"`
	From        string         `json:"from"`
	Until       string         `json:"until"`
	Due         bool           `json:"due"`
	Quests      []taskResponse `json:"quests"`
	Coins       int            `json:"coins"`
	StreakWeeks int            `json:"streak_weeks"`
	Level       int            `json:"level"`
	Layer       int            `json:"layer"`
	Path        []string       `json:"path"`
}

// weeklyRestRequest completes the weekly rest with the intentions for the week.
type weeklyRestRequest struct {
	Path []string `json:"path"`
}

// GET /me/weekly-rest?date=
func (s *Server) getWeeklyRest(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	today, ok := s.questDay(w, r)
	if !ok {
		return
	}
	wr, err := s.tasks.WeeklyRest(r.Context(), userID, today)
	if err != nil {
		fail(w, err)
		return
	}
	streak, err := s.tasks.Streak(r.Context(), userID, today)
	if err != nil {
		fail(w, err)
		return
	}
	sum, err := s.rewards.Summary(r.Context(), userID)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, weeklyRestResponse{
		RestOn: wr.RestOn, From: wr.From, Until: wr.Until, Due: wr.Due,
		Quests: taskResponses(wr.Quests), Coins: wr.Coins,
		StreakWeeks: streak.Weeks, Level: sum.Level, Layer: sum.Layer, Path: wr.Path,
	})
}

// POST /me/weekly-rest?date=
// Completes the open weekly rest; 409 if there is none (rule Q32).
func (s *Server) completeWeeklyRest(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	today, ok := s.questDay(w, r)
	if !ok {
		return
	}
	var req weeklyRestRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	paid, err := s.tasks.CompleteWeeklyRest(r.Context(), userID, today, req.Path, s.now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, newPaidResponse(paid))
}
