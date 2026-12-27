package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/httpapi"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestTokenAdministrationHTTPContract(t *testing.T) {
	fixture := newContractFixture(t)
	for _, test := range []struct {
		token  string
		status int
	}{{"", http.StatusUnauthorized}, {"member", http.StatusForbidden}} {
		fixture.expect(t, test.status, http.MethodPost, "/api/tokens", test.token, `{"name":"Tablet"}`, true)
	}
	response := fixture.expect(t, http.StatusCreated, http.MethodPost, "/api/tokens", "admin", `{"name":"Tablet"}`, true)
	var created map[string]string
	assert.NoError(t, json.Unmarshal(response.Body.Bytes(), &created))
	if len(created) != 3 || created["id"] == "" || created["name"] != "Tablet" || len(created["token"]) != 64 {
		t.Fatalf("create fields=%v", created)
	}
	listed := fixture.expect(t, http.StatusOK, http.MethodGet, "/api/tokens", "admin", "", true)
	var records []map[string]json.RawMessage
	assert.NoError(t, json.Unmarshal(listed.Body.Bytes(), &records))
	index := slices.IndexFunc(records, func(record map[string]json.RawMessage) bool {
		return string(record["ID"]) == strconv.Quote(created["id"])
	})
	if index < 0 {
		t.Fatalf("created token absent from list: %s", listed.Body.String())
	}
	record := records[index]
	assertFields(t, record, "ID", "Name", "TokenHash", "Scope", "CreatedByUserID", "ExpiresAt", "CreatedAt")
	var hash, scope string
	assert.NoError(t, json.Unmarshal(record["TokenHash"], &hash))
	assert.NoError(t, json.Unmarshal(record["Scope"], &scope))
	if hash != credentials.Hash(created["token"]) || scope != "api" {
		t.Fatalf("hash=%q scope=%q", hash, scope)
	}
	fixture.expect(t, http.StatusForbidden, http.MethodGet, "/api/tokens", "member", "", true)
}

type emptyManagedTokenStore struct{}

func (emptyManagedTokenStore) Create(context.Context, identityapp.TokenRecord) (identityapp.TokenRecord, error) {
	return identityapp.TokenRecord{}, nil
}

func (emptyManagedTokenStore) FindAll(context.Context) ([]identityapp.TokenRecord, error) {
	return nil, nil
}
func (emptyManagedTokenStore) Delete(context.Context, string) error { return nil }

func TestEmptyTokenListJSON(t *testing.T) {
	service := identityapp.NewTokenAdministration(emptyManagedTokenStore{}, nil, nil)
	handler := httpapi.NewAPIHandler(nil, nil, nil, service, nil, nil, nil, nil, nil, nil, nil, nil, nil, "", "")
	response := httptest.NewRecorder()
	handler.ListTokens(response, httptest.NewRequest(http.MethodGet, "/api/tokens", nil))
	if response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != "[]" {
		t.Fatalf("empty list: %d %s", response.Code, response.Body.String())
	}
}
