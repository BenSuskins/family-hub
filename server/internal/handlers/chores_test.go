package handlers

import (
	"context"
	"net/http"
	"strings"
	"testing"

	categoryapp "github.com/bensuskins/family-hub/internal/application/categories"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestCompleteChore_API(t *testing.T) {
	api := newAPIFixture(t)
	ctx := context.Background()
	chore := assert.Must(api.chores.Create(ctx, choreapp.Chore{
		Name:            "Chore to complete",
		CreatedByUserID: api.user.ID,
		Status:          choredomain.StatusPending,
	}))(t)

	api.request(t, http.MethodPost, "/api/chores/"+chore.ID+"/complete", "", http.StatusNoContent)
	updated := assert.Must(api.chores.FindByID(ctx, chore.ID))(t)
	if updated.Status != choredomain.StatusCompleted {
		t.Errorf("expected chore to be completed, got %s", updated.Status)
	}

	api.request(t, http.MethodPost, "/api/chores/"+chore.ID+"/complete", "", http.StatusConflict)
	api.request(t, http.MethodPost, "/api/chores/nonexistent-id/complete", "", http.StatusNotFound)
}

func TestCreateChore_API_FullOptions(t *testing.T) {
	api := newAPIFixture(t)
	ctx := context.Background()
	category := assert.Must(api.categories.Create(ctx, categoryapp.Category{Name: "Kitchen", CreatedByUserID: api.user.ID}))(t)

	response := api.request(t, http.MethodPost, "/api/chores", `{
		"name": "Mop floors",
		"description": "Whole kitchen",
		"categoryId": "`+category.ID+`",
		"assignees": ["`+api.user.ID+`"],
		"dueDate": "2026-06-01",
		"dueTime": "18:30",
		"recurrenceType": "weekly",
		"recurrenceInterval": 2,
		"recurrenceDays": ["monday", "thursday"],
		"recurrenceUntil": "2026-12-31",
		"recurOnComplete": true
	}`, http.StatusCreated)

	checkFullChoreOptions(t, api.series, ctx, category, decodeResponse[choreapp.Chore](t, response))
}

func checkFullChoreOptions(t *testing.T, seriesRepo *repository.SQLiteChoreSeriesRepository, ctx context.Context, category categoryapp.Category, created choreapp.Chore) {
	if created.RecurrenceType != choredomain.RecurrenceWeekly {
		t.Errorf("expected weekly recurrence, got %q", created.RecurrenceType)
	}
	if created.CategoryID == nil || *created.CategoryID != category.ID {
		t.Errorf("expected category %q, got %v", category.ID, created.CategoryID)
	}
	if created.DueTime == nil || *created.DueTime != "18:30" {
		t.Errorf("expected due time 18:30, got %v", created.DueTime)
	}
	if !strings.Contains(created.RecurrenceValue, "monday") || !strings.Contains(created.RecurrenceValue, "thursday") {
		t.Errorf("expected recurrence days in value, got %q", created.RecurrenceValue)
	}
	if !strings.Contains(created.RecurrenceValue, "\"interval\":2") {
		t.Errorf("expected interval 2 in value, got %q", created.RecurrenceValue)
	}

	if created.SeriesID == nil {
		t.Fatalf("expected series id to be set for recurring chore")
	}
	series, err := seriesRepo.FindByID(ctx, *created.SeriesID)
	assert.NoError(t, err, "loading series")
	if !series.RecurOnComplete {
		t.Errorf("expected recurOnComplete true on series")
	}
	if series.RecurrenceUntil == nil {
		t.Errorf("expected recurrenceUntil set on series")
	}
}
