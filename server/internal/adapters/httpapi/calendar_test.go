package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/storedsettings"
	"github.com/bensuskins/family-hub/internal/application/bins"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestListCalendar_API(t *testing.T) {
	api := newAPIFixture(t)
	dueDate := assert.Must(time.Parse("2006-01-02", "2026-03-15"))(t)
	assert.Must(api.chores.Create(context.Background(), choreapp.Chore{
		Name:            "March chore",
		CreatedByUserID: api.user.ID,
		DueDate:         &dueDate,
		Status:          choredomain.StatusPending,
	}))(t)

	type calendar struct {
		Chores []choreResponse `json:"chores"`
	}
	march := decodeResponse[calendar](t, api.request(t, http.MethodGet, "/api/calendar?month=2026-03", "", http.StatusOK))
	if len(march.Chores) != 1 {
		t.Errorf("expected 1 chore, got %d", len(march.Chores))
	}
	empty := decodeResponse[calendar](t, api.request(t, http.MethodGet, "/api/calendar?month=2020-01", "", http.StatusOK))
	if empty.Chores == nil || len(empty.Chores) != 0 {
		t.Errorf("expected chores to be [], got %v", empty.Chores)
	}
	api.request(t, http.MethodGet, "/api/calendar", "", http.StatusOK)
	api.request(t, http.MethodGet, "/api/calendar?month=not-a-month", "", http.StatusBadRequest)
}

func TestDashboardStats_EmptyListsAreNotNull(t *testing.T) {
	api := newAPIFixture(t)
	body := decodeResponse[map[string]any](t, api.request(t, http.MethodGet, "/api/dashboard", "", http.StatusOK))
	for _, key := range []string{"chores_due_today_list", "chores_overdue_list"} {
		if body[key] == nil {
			t.Errorf("%s must be [] not null, which the iPhone app cannot decode", key)
		}
	}
}

func TestDashboardStatsIncludesCollectionsDueTomorrow(t *testing.T) {
	api := newAPIFixture(t)
	location := assert.Must(time.LoadLocation("Europe/London"))(t)
	tomorrow := time.Now().In(location).AddDate(0, 0, 1).Format("2006-01-02")
	assert.NoError(t, storedsettings.NewBinScheduleAdapter(api.settings).Save(context.Background(), bins.Schedule{Collections: []bins.Collection{
		{Date: tomorrow, Type: "food_caddy", Name: "Food caddy"},
		{Date: "2099-01-01", Type: "grey", Name: "Non-recyclable waste"},
	}, Enabled: true, UploadedAt: time.Now().UTC().Format(time.RFC3339)}))

	body := decodeResponse[struct {
		Collections []dashboardBinResponse `json:"bin_collections_tomorrow"`
	}](t, api.request(t, http.MethodGet, "/api/dashboard", "", http.StatusOK))
	if len(body.Collections) != 1 || body.Collections[0].Name != "Food caddy" {
		t.Fatalf("tomorrow collections = %+v", body.Collections)
	}
}

func TestDashboardStats_IncludesChores(t *testing.T) {
	api := newAPIFixture(t)
	ctx := context.Background()
	today := time.Now().Truncate(24 * time.Hour)
	assert.Must(api.chores.Create(ctx, choreapp.Chore{
		Name:            "Due today chore",
		CreatedByUserID: api.user.ID,
		DueDate:         &today,
		Status:          choredomain.StatusPending,
	}))(t)
	yesterday := today.AddDate(0, 0, -1)
	assert.Must(api.chores.Create(ctx, choreapp.Chore{
		Name:            "Overdue chore",
		CreatedByUserID: api.user.ID,
		DueDate:         &yesterday,
		Status:          choredomain.StatusOverdue,
	}))(t)

	checkDashboardChores(t, decodeResponse[map[string]any](t, api.request(t, http.MethodGet, "/api/dashboard", "", http.StatusOK)))
}

func checkDashboardChores(t *testing.T, body map[string]any) {
	dueTodayList, found := body["chores_due_today_list"]
	if !found {
		t.Fatal("expected chores_due_today_list in response")
	}
	if len(dueTodayList.([]any)) != 1 {
		t.Errorf("expected 1 chore due today, got %d", len(dueTodayList.([]any)))
	}

	overdueList, found := body["chores_overdue_list"]
	if !found {
		t.Fatal("expected chores_overdue_list in response")
	}
	if len(overdueList.([]any)) != 1 {
		t.Errorf("expected 1 overdue chore, got %d", len(overdueList.([]any)))
	}

	if count, ok := body["chores_due_today"]; !ok {
		t.Fatal("expected chores_due_today count in response")
	} else if int(count.(float64)) != 1 {
		t.Errorf("expected chores_due_today count 1, got %v", count)
	}

	if count, ok := body["chores_overdue"]; !ok {
		t.Fatal("expected chores_overdue count in response")
	} else if int(count.(float64)) != 1 {
		t.Errorf("expected chores_overdue count 1, got %v", count)
	}
}
