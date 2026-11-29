package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestCommuteValueContracts(t *testing.T) {
	fixture := newContractFixture(t)
	for _, endpoint := range []struct{ path, token string }{{"/api/departures", "member"}, {"/api/display/departures", "display"}} {
		response := fixture.request(t, http.MethodGet, endpoint.path, endpoint.token, "", true)
		var value struct {
			Status          string            `json:"status"`
			Items           []json.RawMessage `json:"items"`
			SelectedEventID *string           `json:"selectedEventID"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil || response.Code != http.StatusOK || value.Status != "setup_required" || value.Items == nil || len(value.Items) != 0 || value.SelectedEventID != nil {
			t.Fatalf("%s: %d %s (%v)", endpoint.path, response.Code, response.Body.String(), err)
		}
		if response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s is cacheable", endpoint.path)
		}
	}
	for _, endpoint := range []string{"/api/departures", "/api/commute/trains/from/KEL/to/LST"} {
		response := fixture.request(t, http.MethodGet, endpoint, "invalid", "", false)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("%s unauthorized: %d %s", endpoint, response.Code, response.Body.String())
		}
	}
	bad := fixture.request(t, http.MethodGet, "/api/commute/trains/from/AB/to/LST", "member", "", false)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid station: %d %s", bad.Code, bad.Body.String())
	}
}
