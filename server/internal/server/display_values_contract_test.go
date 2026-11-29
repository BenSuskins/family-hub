package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestDisplaySettingsValueContract(t *testing.T) {
	fixture := newContractFixture(t)
	created := fixture.request(t, http.MethodPost, "/api/display-pairing/challenges", "", "", true)
	var challenge struct {
		ID   string `json:"challengeId"`
		Code string `json:"pairingCode"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &challenge); err != nil || created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s %v", created.Code, created.Body.String(), err)
	}
	approved := fixture.request(t, http.MethodPost, "/api/display-pairing/challenges/"+challenge.ID+"/approve", "admin", fmt.Sprintf(`{"pairingCode":%q,"name":"Kitchen"}`, challenge.Code), true)
	if approved.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", approved.Code, approved.Body.String())
	}
	claimed := fixture.request(t, http.MethodPost, "/api/display-pairing/challenges/"+challenge.ID+"/claim", "", fmt.Sprintf(`{"pairingCode":%q}`, challenge.Code), true)
	var credential struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(claimed.Body.Bytes(), &credential); err != nil || claimed.Code != http.StatusOK || credential.Token == "" {
		t.Fatalf("claim: %d %s %v", claimed.Code, claimed.Body.String(), err)
	}
	again := fixture.request(t, http.MethodPost, "/api/display-pairing/challenges/"+challenge.ID+"/claim", "", fmt.Sprintf(`{"pairingCode":%q}`, challenge.Code), true)
	if again.Code != http.StatusConflict {
		t.Fatalf("second claim: %d %s", again.Code, again.Body.String())
	}
	route := "/api/displays/" + challenge.ID + "/commute"
	defaults := fixture.request(t, http.MethodGet, route, "admin", "", true)
	wantDefaults := `{"toWork":{"enabled":false,"weekdays":[2,3,4,5,6],"start":"06:30","end":"09:30"},"toHome":{"enabled":false,"weekdays":[2,3,4,5,6],"start":"16:00","end":"19:30"},"homeStationCode":"","workStationCode":"","trainCount":3}`
	if defaults.Code != http.StatusOK || strings.TrimSpace(defaults.Body.String()) != wantDefaults {
		t.Fatalf("defaults: %d %s", defaults.Code, defaults.Body.String())
	}
	body := `{"toWork":{"enabled":true,"weekdays":[2,3],"start":"06:30","end":"09:30"},"toHome":{"enabled":false,"weekdays":[5],"start":"16:00","end":"19:30"},"homeStationCode":"KEL","workStationCode":"LST","trainCount":3}`
	updated := fixture.request(t, http.MethodPut, route, "admin", body, true)
	if updated.Code != http.StatusOK || strings.TrimSpace(updated.Body.String()) != body {
		t.Fatalf("update: %d %s", updated.Code, updated.Body.String())
	}
	for _, endpoint := range []struct{ path, token string }{{route, "admin"}, {"/api/display/commute", credential.Token}} {
		result := fixture.request(t, http.MethodGet, endpoint.path, endpoint.token, "", true)
		if result.Code != http.StatusOK || strings.TrimSpace(result.Body.String()) != body {
			t.Fatalf("read %s: %d %s", endpoint.path, result.Code, result.Body.String())
		}
	}
	denied := fixture.request(t, http.MethodPut, route, "member", body, true)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("member: %d %s", denied.Code, denied.Body.String())
	}
}
