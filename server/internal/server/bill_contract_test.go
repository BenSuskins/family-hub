package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestOpenAPIBillLifecycleContract(t *testing.T) {
	fixture := newContractFixture(t)
	var member struct{ ID string }
	assert.NoError(t, json.Unmarshal(fixture.request(t, http.MethodGet, "/api/me", "member", "", true).Body.Bytes(), &member))
	person := "/api/bills/people/" + member.ID
	fixture.expect(t, http.StatusNoContent, http.MethodPut, person, "member", `{"payPence":265000,"period":"monthly"}`, true)
	fixture.expect(t, http.StatusBadRequest, http.MethodPut, person, "member", `{"payPence":-1,"period":"monthly"}`, false)
	fixture.expect(t, http.StatusNotFound, http.MethodPut, "/api/bills/people/missing", "member", `{"payPence":1,"period":"yearly"}`, true)

	created := fixture.expect(t, http.StatusCreated, http.MethodPost, "/api/bills", "member", fmt.Sprintf(`{"name":"Phone","category":"communications","amountPence":1400,"period":"monthly","due":9,"userID":%q}`, member.ID), true)
	var bill map[string]json.RawMessage
	assert.NoError(t, json.Unmarshal(created.Body.Bytes(), &bill))
	assertFields(t, bill, "id", "name", "category", "amountPence", "period", "due", "userID")
	var billID string
	assert.NoError(t, json.Unmarshal(bill["id"], &billID))

	fixture.expect(t, http.StatusOK, http.MethodPut, "/api/bills/"+billID, "admin", `{"name":"Phones","category":"communications","amountPence":2800,"period":"yearly","due":0,"userID":null}`, true)
	fixture.expect(t, http.StatusBadRequest, http.MethodPost, "/api/bills", "member", `{"name":"","category":"other","amountPence":1,"period":"monthly"}`, false)
	fixture.expect(t, http.StatusNoContent, http.MethodPut, "/api/bills/split", "member", fmt.Sprintf(`{"split":"custom","shares":{%q:100}}`, member.ID), true)
	fixture.expect(t, http.StatusBadRequest, http.MethodPut, "/api/bills/split", "member", `{"split":"custom","shares":{}}`, true)

	var book struct {
		Bills []struct {
			Name   string  `json:"name"`
			UserID *string `json:"userID"`
		} `json:"bills"`
		People []struct {
			Share int `json:"share"`
		} `json:"people"`
		Split string `json:"split"`
	}
	listed := fixture.expect(t, http.StatusOK, http.MethodGet, "/api/bills", "member", "", true)
	if listed.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("pay must not be cached")
	}
	assert.NoError(t, json.Unmarshal(listed.Body.Bytes(), &book))
	if len(book.Bills) != 1 || book.Bills[0].Name != "Phones" || book.Bills[0].UserID != nil || len(book.People) != 1 || book.People[0].Share != 100 || book.Split != "custom" {
		t.Fatalf("got %+v", book)
	}
	fixture.expect(t, http.StatusNoContent, http.MethodDelete, "/api/bills/"+billID, "member", "", true)
	fixture.expect(t, http.StatusNotFound, http.MethodDelete, "/api/bills/"+billID, "member", "", true)
	fixture.expect(t, http.StatusNoContent, http.MethodDelete, person, "member", "", true)
	fixture.expect(t, http.StatusUnauthorized, http.MethodGet, "/api/bills", "display", "", false)
}
