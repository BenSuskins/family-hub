package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestHomeValueContract(t *testing.T) {
	fixture := newContractFixture(t)
	fixture.expect(t, http.StatusOK, http.MethodPatch, "/api/home-info", "admin", `{"latitude":51.5,"longitude":-0.1,"timezone":"Europe/London","arrivalMarginMinutes":10}`, true)
	updated := fixture.expect(t, http.StatusOK, http.MethodPatch, "/api/home-info", "admin", `{"arrivalMarginMinutes":25}`, true)
	assertHome := func(body []byte, familyName bool) {
		t.Helper()
		var value map[string]any
		assert.NoError(t, json.Unmarshal(body, &value))
		want := 4
		if familyName {
			want++
			if value["familyName"] != "Family" {
				t.Fatalf("family name: %s", body)
			}
		}
		if len(value) != want || value["latitude"] != 51.5 || value["longitude"] != -0.1 || value["timezone"] != "Europe/London" || value["arrivalMarginMinutes"] != float64(25) {
			t.Fatalf("home fields: %s", body)
		}
	}
	assertHome(updated.Body.Bytes(), false)
	for _, endpoint := range []struct{ path, token string }{{"/api/home-info", "member"}, {"/api/display/home-info", "display"}} {
		response := fixture.expect(t, http.StatusOK, http.MethodGet, endpoint.path, endpoint.token, "", true)
		assertHome(response.Body.Bytes(), true)
	}
	fixture.expect(t, http.StatusBadRequest, http.MethodPatch, "/api/home-info", "admin", `{"latitude":91}`, false)
	fixture.expect(t, http.StatusForbidden, http.MethodPatch, "/api/home-info", "member", `{"arrivalMarginMinutes":30}`, false)
	response := fixture.request(t, http.MethodGet, "/api/home-info", "member", "", true)
	assertHome(response.Body.Bytes(), true)
}

func TestScratchpadValueContract(t *testing.T) {
	fixture := newContractFixture(t)
	type drawing struct {
		Strokes []struct {
			Color  string `json:"color"`
			Points []struct {
				X float64 `json:"x"`
				Y float64 `json:"y"`
			} `json:"points"`
		} `json:"strokes"`
		UpdatedAt string `json:"updatedAt"`
	}
	for _, endpoint := range []struct{ path, token string }{{"/api/scratchpad", "member"}, {"/api/display/scratchpad", "display"}} {
		response := fixture.request(t, http.MethodGet, endpoint.path, endpoint.token, "", true)
		var value drawing
		if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil || response.Code != http.StatusOK || value.Strokes == nil || len(value.Strokes) != 0 || value.UpdatedAt == "" {
			t.Fatalf("initial %s: %d %s (%v)", endpoint.path, response.Code, response.Body.String(), err)
		}
	}
	fixture.expect(t, http.StatusInternalServerError, http.MethodPut, "/api/display/scratchpad", "display", `{"strokes":[{"color":"#3c654c","points":[{"x":0.2,"y":0.3}]}]}`, true)
	fixture.expect(t, http.StatusOK, http.MethodPut, "/api/scratchpad", "member", `{"strokes":[{"color":"#3c654c","points":[{"x":0.2,"y":0.3}]}]}`, true)
	fixture.expect(t, http.StatusBadRequest, http.MethodPut, "/api/scratchpad", "member", `{"strokes":[{"color":"#3c654c","points":[{"x":2,"y":0.3}]}]}`, false)
	read := fixture.request(t, http.MethodGet, "/api/scratchpad", "member", "", true)
	var value drawing
	if err := json.Unmarshal(read.Body.Bytes(), &value); err != nil || read.Code != http.StatusOK || len(value.Strokes) != 1 || value.Strokes[0].Color != "#3c654c" || len(value.Strokes[0].Points) != 1 || value.Strokes[0].Points[0].X != 0.2 || value.Strokes[0].Points[0].Y != 0.3 || value.UpdatedAt == "" {
		t.Fatalf("saved drawing: %d %s (%v)", read.Code, read.Body.String(), err)
	}
	fixture.expect(t, http.StatusOK, http.MethodPut, "/api/scratchpad", "member", `{"strokes":[]}`, true)
	read = fixture.request(t, http.MethodGet, "/api/display/scratchpad", "display", "", true)
	if err := json.Unmarshal(read.Body.Bytes(), &value); err != nil || value.Strokes == nil || len(value.Strokes) != 0 {
		t.Fatalf("cleared drawing: %s (%v)", read.Body.String(), err)
	}
}
