package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestOpenAPIUpkeepLifecycleContract(t *testing.T) {
	fixture := newContractFixture(t)
	body := `{"name":"Boiler service","dueDate":"2026-01-08","repeatMonths":12,"costPence":9500,"contact":"Sam"}`
	created := fixture.expect(t, http.StatusCreated, http.MethodPost, "/api/upkeep/jobs", "member", body, true)
	var job map[string]json.RawMessage
	assert.NoError(t, json.Unmarshal(created.Body.Bytes(), &job))
	assertFields(t, job, "id", "name", "dueDate", "repeatMonths", "costPence", "contact")
	var jobID string
	assert.NoError(t, json.Unmarshal(job["id"], &jobID))
	path := "/api/upkeep/jobs/" + jobID

	fixture.expect(t, http.StatusOK, http.MethodPut, path, "member", body, true)
	fixture.expect(t, http.StatusBadRequest, http.MethodPost, "/api/upkeep/jobs", "member", `{"name":"","dueDate":"2026-01-08"}`, false)
	fixture.expect(t, http.StatusNoContent, http.MethodPost, path+"/complete", "member", `{"id":"entry","doneOn":"2026-01-05","costPence":9000}`, true)
	fixture.expect(t, http.StatusBadRequest, http.MethodPost, path+"/complete", "member", `{"id":"later","doneOn":"2999-01-05","costPence":0}`, true)

	fixture.expect(t, http.StatusUnauthorized, http.MethodPut, "/api/upkeep/reminders", "display", `{"enabled":true,"leadDays":7}`, true)
	fixture.expect(t, http.StatusForbidden, http.MethodPut, "/api/upkeep/reminders", "member", `{"enabled":true,"leadDays":7}`, true)
	fixture.expect(t, http.StatusNoContent, http.MethodPut, "/api/upkeep/reminders", "admin", `{"enabled":true,"leadDays":7}`, true)

	var book struct {
		Jobs []struct {
			DueDate string `json:"dueDate"`
		} `json:"jobs"`
		History []struct {
			JobID string `json:"jobID"`
		} `json:"history"`
		Reminders struct {
			LeadDays int `json:"leadDays"`
		} `json:"reminders"`
	}
	assert.NoError(t, json.Unmarshal(fixture.expect(t, http.StatusOK, http.MethodGet, "/api/upkeep", "member", "", true).Body.Bytes(), &book))
	if len(book.Jobs) != 1 || book.Jobs[0].DueDate != "2027-01-05" || len(book.History) != 1 || book.History[0].JobID != jobID || book.Reminders.LeadDays != 7 {
		t.Fatalf("got %+v", book)
	}
	fixture.expect(t, http.StatusNoContent, http.MethodDelete, "/api/upkeep/history/entry", "member", "", true)
	fixture.expect(t, http.StatusNotFound, http.MethodDelete, "/api/upkeep/history/entry", "member", "", true)
	fixture.expect(t, http.StatusNoContent, http.MethodDelete, path, "member", "", true)
	fixture.expect(t, http.StatusNotFound, http.MethodPost, path+"/complete", "member", `{"id":"entry","doneOn":"2026-01-05","costPence":0}`, true)
}
