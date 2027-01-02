package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/httpresponse"
	"github.com/bensuskins/family-hub/internal/adapters/middleware"
	goalapp "github.com/bensuskins/family-hub/internal/application/goals"
	goaldomain "github.com/bensuskins/family-hub/internal/domain/goals"
	"github.com/go-chi/chi/v5"
)

// recentPeriods is how many results the client shows beside a goal.
const recentPeriods = 8

type GoalHandler struct {
	service       *goalapp.Service
	pushAvailable bool
}

func NewGoalHandler(service *goalapp.Service, pushAvailable bool) *GoalHandler {
	return &GoalHandler{service: service, pushAvailable: pushAvailable}
}

func (g *GoalHandler) List(writer http.ResponseWriter, request *http.Request) {
	goals, clock, err := g.service.List(request.Context(), request.URL.Query().Get("include_archived") == "true")
	if err != nil {
		goalFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, goalResponses(goals, clock))
}

func (g *GoalHandler) Get(writer http.ResponseWriter, request *http.Request) {
	goal, clock, err := g.service.Get(request.Context(), chi.URLParam(request, "id"))
	writeGoal(writer, request, goal, clock, err)
}

func (g *GoalHandler) Create(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		goalBody
		Period    string `json:"period"`
		Measure   string `json:"measure"`
		Repeating bool   `json:"repeating"`
		Sharing   string `json:"sharing"`
		Starts    string `json:"starts"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	if body.Starts != "current" && body.Starts != "next" {
		writeJSONError(writer, http.StatusBadRequest, "starts must be current or next")
		return
	}
	draft := goalapp.Draft{
		Sharing:    goalapp.Sharing(body.Sharing),
		StartsNext: body.Starts == "next",
		Goal: goaldomain.Goal{
			Title:       body.Title,
			Notes:       body.Notes,
			Unit:        body.Unit,
			Cadence:     goaldomain.Cadence(body.Period),
			Measure:     goaldomain.Measure(body.Measure),
			Repeating:   body.Repeating,
			Target:      body.Target,
			StartValue:  body.StartValue,
			AssigneeIDs: body.AssigneeIDs,
			Milestones:  body.milestones(),
		},
	}
	if body.Flower != nil {
		draft.Goal.Flower = *body.Flower
	}
	goals, clock, err := g.service.Create(request.Context(), draft, middleware.User(request.Context()).ID)
	if err != nil {
		goalFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusCreated, goalResponses(goals, clock))
}

func (g *GoalHandler) Update(writer http.ResponseWriter, request *http.Request) {
	var body goalBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	goal, clock, err := g.service.Update(request.Context(), chi.URLParam(request, "id"), goalapp.Edit{
		Title:       body.Title,
		Notes:       body.Notes,
		Unit:        body.Unit,
		Target:      body.Target,
		StartValue:  body.StartValue,
		AssigneeIDs: body.AssigneeIDs,
		Milestones:  body.milestones(),
		Flower:      body.Flower,
	}, middleware.User(request.Context()).ID)
	writeGoal(writer, request, goal, clock, err)
}

func (g *GoalHandler) Archive(writer http.ResponseWriter, request *http.Request) {
	finishChange(writer, request, g.service.Archive(request.Context(), chi.URLParam(request, "id")), goalFailure)
}

func (g *GoalHandler) Pause(writer http.ResponseWriter, request *http.Request) {
	g.setPaused(writer, request, true)
}

func (g *GoalHandler) Resume(writer http.ResponseWriter, request *http.Request) {
	g.setPaused(writer, request, false)
}

func (g *GoalHandler) setPaused(writer http.ResponseWriter, request *http.Request, paused bool) {
	goal, clock, err := g.service.SetPaused(request.Context(), chi.URLParam(request, "id"), paused)
	writeGoal(writer, request, goal, clock, err)
}

// History returns every period, newest first.
func (g *GoalHandler) History(writer http.ResponseWriter, request *http.Request) {
	goal, clock, err := g.service.Get(request.Context(), chi.URLParam(request, "id"))
	if err != nil {
		goalFailure(writer, request, err)
		return
	}
	periods := make([]goalPeriodResponse, 0, len(goal.Periods))
	for index := len(goal.Periods) - 1; index >= 0; index-- {
		periods = append(periods, goalPeriodResponseFor(goal, goal.Periods[index], clock))
	}
	writeJSON(writer, http.StatusOK, periods)
}

func (g *GoalHandler) LogProgress(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		ID          string  `json:"id"`
		PeriodID    string  `json:"periodID"`
		Amount      float64 `json:"amount"`
		MilestoneID string  `json:"milestoneID"`
	}
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	goal, clock, err := g.service.Log(request.Context(), chi.URLParam(request, "id"), goalapp.Progress{
		EntryID:     body.ID,
		PeriodID:    body.PeriodID,
		UserID:      middleware.User(request.Context()).ID,
		MilestoneID: body.MilestoneID,
		Amount:      body.Amount,
	})
	writeGoal(writer, request, goal, clock, err)
}

func (g *GoalHandler) UndoProgress(writer http.ResponseWriter, request *http.Request) {
	goal, clock, err := g.service.Undo(
		request.Context(),
		chi.URLParam(request, "id"),
		chi.URLParam(request, "entryID"),
		middleware.User(request.Context()).ID,
	)
	writeGoal(writer, request, goal, clock, err)
}

type goalPreferencesBody struct {
	CheckInEnabled bool   `json:"checkInEnabled"`
	CheckInWeekday int    `json:"checkInWeekday"`
	CheckInTime    string `json:"checkInTime"`
	// NotifyWhenAssigned keeps its saved value when a request leaves it out.
	NotifyWhenAssigned *bool `json:"notifyWhenAssigned"`
}

func (g *GoalHandler) Preferences(writer http.ResponseWriter, request *http.Request) {
	preferences, err := g.service.Preferences(request.Context(), middleware.User(request.Context()).ID)
	if err != nil {
		goalFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		goalPreferencesBody
		PushAvailable bool `json:"pushAvailable"`
	}{
		goalPreferencesBody{
			CheckInEnabled:     preferences.CheckInEnabled,
			CheckInWeekday:     preferences.CheckInWeekday,
			CheckInTime:        preferences.CheckInTime,
			NotifyWhenAssigned: &preferences.NotifyWhenAssigned,
		},
		g.pushAvailable,
	})
}

func (g *GoalHandler) UpdatePreferences(writer http.ResponseWriter, request *http.Request) {
	var body goalPreferencesBody
	if !decodeJSONBody(writer, request, &body) {
		return
	}
	userID := middleware.User(request.Context()).ID
	preferences, err := g.service.Preferences(request.Context(), userID)
	if err != nil {
		goalFailure(writer, request, err)
		return
	}
	preferences.CheckInEnabled, preferences.CheckInWeekday, preferences.CheckInTime = body.CheckInEnabled, body.CheckInWeekday, body.CheckInTime
	if body.NotifyWhenAssigned != nil {
		preferences.NotifyWhenAssigned = *body.NotifyWhenAssigned
	}
	if err := g.service.SavePreferences(request.Context(), userID, preferences); err != nil {
		goalFailure(writer, request, err)
		return
	}
	g.Preferences(writer, request)
}

func writeGoal(
	writer http.ResponseWriter,
	request *http.Request,
	goal goaldomain.Goal,
	clock goalapp.Clock,
	err error,
) {
	if err != nil {
		goalFailure(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, goalResponseFor(goal, clock))
}

func goalFailure(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, goaldomain.ErrNotFound):
		writeJSONError(writer, http.StatusNotFound, "goal not found")
	case errors.Is(err, goaldomain.ErrInvalid):
		writeJSONError(writer, http.StatusBadRequest, err.Error())
	case errors.Is(err, goaldomain.ErrNotAssignee):
		httpresponse.Refuse(writer, request, http.StatusForbidden, err.Error())
	case errors.Is(err, goaldomain.ErrClosed), errors.Is(err, goaldomain.ErrConflict):
		writeJSONError(writer, http.StatusConflict, err.Error())
	default:
		writeAPIError(writer, request, http.StatusInternalServerError, "goal request failed", err)
	}
}

type goalMilestoneBody struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type goalBody struct {
	Title       string              `json:"title"`
	Notes       string              `json:"notes"`
	Target      float64             `json:"target"`
	StartValue  float64             `json:"startValue"`
	Unit        string              `json:"unit"`
	AssigneeIDs []string            `json:"assigneeIDs"`
	Milestones  []goalMilestoneBody `json:"milestones"`
	// Flower keeps its saved value when an edit leaves it out.
	Flower *string `json:"flower"`
}

func (g goalBody) milestones() []goaldomain.Milestone {
	result := make([]goaldomain.Milestone, len(g.Milestones))
	for index, milestone := range g.Milestones {
		result[index] = goaldomain.Milestone(milestone)
	}
	return result
}

type goalResponse struct {
	ID              string               `json:"id"`
	Title           string               `json:"title"`
	Notes           string               `json:"notes"`
	Period          string               `json:"period"`
	Measure         string               `json:"measure"`
	Repeating       bool                 `json:"repeating"`
	Target          float64              `json:"target"`
	StartValue      float64              `json:"startValue"`
	Unit            string               `json:"unit"`
	Flower          string               `json:"flower"`
	Status          string               `json:"status"`
	Archived        bool                 `json:"archived"`
	CreatedByUserID string               `json:"createdByUserID"`
	AssigneeIDs     []string             `json:"assigneeIDs"`
	Milestones      []goalMilestoneBody  `json:"milestones"`
	Streak          int                  `json:"streak"`
	BestStreak      int                  `json:"bestStreak"`
	Wins            int                  `json:"wins"`
	LastCompletedAt *time.Time           `json:"lastCompletedAt"`
	Recent          []goalRecentResponse `json:"recent"`
	// OpenPeriods holds the periods that accept progress, or the first one when
	// the goal has not started. The oldest is first.
	OpenPeriods []goalPeriodResponse `json:"openPeriods"`
}

type goalRecentResponse struct {
	Start string `json:"start"`
	State string `json:"state"`
}

type goalPeriodResponse struct {
	ID          string              `json:"id"`
	Start       string              `json:"start"`
	LastDay     string              `json:"lastDay"`
	EndsAt      time.Time           `json:"endsAt"`
	ClosesAt    time.Time           `json:"closesAt"`
	Current     bool                `json:"current"`
	Target      float64             `json:"target"`
	StartValue  float64             `json:"startValue"`
	Progress    float64             `json:"progress"`
	Fraction    float64             `json:"fraction"`
	State       string              `json:"state"`
	CompletedAt *time.Time          `json:"completedAt"`
	Pace        goalPaceResponse    `json:"pace"`
	Entries     []goalEntryResponse `json:"entries"`
}

type goalPaceResponse struct {
	Status    string  `json:"status"`
	Delta     float64 `json:"delta"`
	Remaining float64 `json:"remaining"`
	DaysLeft  int     `json:"daysLeft"`
}

type goalEntryResponse struct {
	ID          string    `json:"id"`
	UserID      string    `json:"userID"`
	Amount      float64   `json:"amount"`
	MilestoneID string    `json:"milestoneID"`
	CreatedAt   time.Time `json:"createdAt"`
}

func goalResponses(goals []goaldomain.Goal, clock goalapp.Clock) []goalResponse {
	result := make([]goalResponse, len(goals))
	for index, goal := range goals {
		result[index] = goalResponseFor(goal, clock)
	}
	return result
}

func goalResponseFor(goal goaldomain.Goal, clock goalapp.Clock) goalResponse {
	response := goalResponse{
		ID:              goal.ID,
		Title:           goal.Title,
		Notes:           goal.Notes,
		Period:          string(goal.Cadence),
		Measure:         string(goal.Measure),
		Repeating:       goal.Repeating,
		Target:          goal.Target,
		StartValue:      goal.StartValue,
		Unit:            goal.Unit,
		Flower:          goal.Flower,
		Status:          string(goal.Status(clock.Now, clock.Location)),
		Archived:        goal.Archived,
		CreatedByUserID: goal.CreatedByUserID,
		AssigneeIDs:     goal.AssigneeIDs,
		Milestones:      []goalMilestoneBody{},
		Recent:          []goalRecentResponse{},
		OpenPeriods:     []goalPeriodResponse{},
	}
	if response.AssigneeIDs == nil {
		response.AssigneeIDs = []string{}
	}
	response.Streak, response.BestStreak = goal.Streak()
	for _, milestone := range goal.Milestones {
		response.Milestones = append(response.Milestones, goalMilestoneBody(milestone))
	}
	for index, period := range goal.Periods {
		if period.State == goaldomain.Completed {
			response.Wins++
			response.LastCompletedAt = period.CompletedAt
		}
		if index >= len(goal.Periods)-recentPeriods {
			response.Recent = append(
				response.Recent,
				goalRecentResponse{Start: period.Start, State: string(period.State)},
			)
		}
		if clock.Now.Before(period.ClosesAt(clock.Location)) {
			response.OpenPeriods = append(response.OpenPeriods, goalPeriodResponseFor(goal, period, clock))
		}
	}
	return response
}

func goalPeriodResponseFor(goal goaldomain.Goal, period goaldomain.Period, clock goalapp.Clock) goalPeriodResponse {
	pace := goal.PaceAt(period, clock.Now, clock.Location)
	response := goalPeriodResponse{
		ID:          period.ID,
		Start:       period.Start,
		LastDay:     period.LastDay(),
		EndsAt:      period.EndsAt(clock.Location),
		ClosesAt:    period.ClosesAt(clock.Location),
		Current:     period.Current(clock.Now, clock.Location),
		Target:      period.Target,
		StartValue:  period.StartValue,
		Progress:    period.Progress,
		Fraction:    period.Fraction(),
		State:       string(period.State),
		CompletedAt: period.CompletedAt,
		Pace: goalPaceResponse{
			Status:    string(pace.Status),
			Delta:     pace.Delta,
			Remaining: pace.Remaining,
			DaysLeft:  pace.DaysLeft,
		},
		Entries: make([]goalEntryResponse, len(period.Entries)),
	}
	for index, entry := range period.Entries {
		response.Entries[index] = goalEntryResponse{
			ID:          entry.ID,
			UserID:      entry.UserID,
			Amount:      entry.Amount,
			MilestoneID: entry.MilestoneID,
			CreatedAt:   entry.CreatedAt,
		}
	}
	return response
}
