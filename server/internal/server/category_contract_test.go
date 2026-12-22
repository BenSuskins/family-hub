package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestOpenAPICategoryAdministrationContract(t *testing.T) {
	fixture := newContractFixture(t)
	fixture.expect(t, http.StatusUnauthorized, http.MethodGet, "/api/categories", "", "", false)
	fixture.expect(t, http.StatusForbidden, http.MethodPost, "/api/categories", "member", `{"name":"Kitchen"}`, true)
	created := fixture.expect(t, http.StatusCreated, http.MethodPost, "/api/categories", "admin", `{"name":"Kitchen"}`, true)
	var data map[string]json.RawMessage
	assert.NoError(t, json.Unmarshal(created.Body.Bytes(), &data))
	assertFields(t, data, "ID", "Name", "CreatedByUserID", "CreatedAt")
	var id string
	if err := json.Unmarshal(data["ID"], &id); err != nil || id == "" {
		t.Fatalf("id: %s, %v", created.Body.String(), err)
	}
	path := "/api/categories/" + id
	listed := fixture.expect(t, http.StatusOK, http.MethodGet, "/api/categories", "member", "", true)
	var list []map[string]json.RawMessage
	if err := json.Unmarshal(listed.Body.Bytes(), &list); err != nil || len(list) != 1 {
		t.Fatalf("list: %s, %v", listed.Body.String(), err)
	}
	updated := fixture.expect(t, http.StatusOK, http.MethodPut, path, "admin", `{"name":"Garden"}`, true)
	assert.NoError(t, json.Unmarshal(updated.Body.Bytes(), &data))
	var name string
	if err := json.Unmarshal(data["Name"], &name); err != nil || name != "Garden" {
		t.Fatalf("updated name: %s, %v", updated.Body.String(), err)
	}
	missing := fixture.expect(t, http.StatusInternalServerError, http.MethodPut, "/api/categories/missing", "admin", `{"name":"Missing"}`, true)
	var failure map[string]string
	if err := json.Unmarshal(missing.Body.Bytes(), &failure); err != nil || failure["error"] != "failed to reload category" {
		t.Fatalf("missing update error: %s, %v", missing.Body.String(), err)
	}
	fixture.expect(t, http.StatusNoContent, http.MethodDelete, path, "admin", "", true)
	listed = fixture.request(t, http.MethodGet, "/api/categories", "member", "", true)
	if listed.Code != http.StatusOK || listed.Body.String() != "null\n" {
		t.Fatalf("empty list: %d %s", listed.Code, listed.Body.String())
	}
}
