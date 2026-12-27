package server

import (
	"context"
	"encoding/json"
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/credentials"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/config"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

func TestChoreDefinitionsSeparateSetupTasksAndHistory(t *testing.T) {
	connection := testutil.NewTestDatabase(t)
	user, err := sqlite.NewUserRepository(connection).Create(context.Background(), userapp.User{OIDCSubject: "chores", Email: "chores@x", Name: "Ben", Role: userapp.RoleMember})
	assert.NoError(t, err)
	_, err = sqlite.NewAPITokenRepository(connection).Create(context.Background(), identityapp.TokenRecord{Name: "test", TokenHash: credentials.Hash("chores"), Scope: identityapp.TokenScopeAPI, CreatedByUserID: user.ID})
	assert.NoError(t, err)
	server := New(connection, config.Config{}, nil)
	call := func(method, path, body string, status int) []byte {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer chores")
		response := httptest.NewRecorder()
		server.router.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, response.Code, response.Body.String())
		}
		return response.Body.Bytes()
	}
	if got := strings.TrimSpace(string(call("GET", "/api/chores", "", 200))); got != "[]" {
		t.Fatalf("empty chore list = %s, want []", got)
	}
	var definition choreapp.ChoreDefinition
	created := call("POST", "/api/chore-definitions", `{"name":"Bins","dueDate":"2020-01-01","recurrenceType":"daily","recurrenceCount":2}`, 201)
	assert.NoError(t, json.Unmarshal(created, &definition))
	var definitionWire map[string]json.RawMessage
	assert.NoError(t, json.Unmarshal(created, &definitionWire))
	if got := slices.Sorted(maps.Keys(definitionWire)); !slices.Equal(got, []string{"Active", "Chore", "CurrentTask", "DeletedAt", "ID"}) || string(definitionWire["DeletedAt"]) != "null" {
		t.Fatalf("definition payload changed: %s", created)
	}
	assertChoreWire(t, definitionWire["Chore"])
	assertChoreWire(t, definitionWire["CurrentTask"])

	listed := call("GET", "/api/chores", "", 200)
	var tasks []choreapp.Chore
	assert.NoError(t, json.Unmarshal(listed, &tasks))
	var listWire []json.RawMessage
	if err := json.Unmarshal(listed, &listWire); err != nil || len(listWire) != 1 {
		t.Fatalf("expected a single chore payload, got %s (%v)", listed, err)
	}
	assertChoreWire(t, listWire[0])
	if len(tasks) != 1 || definition.CurrentTask == nil {
		t.Fatalf("expected one task: %+v", tasks)
	}
	checkDefinitionEdits(t, call, definition)
}

func checkDefinitionEdits(t *testing.T, call func(method string, path string, body string, status int) []byte, definition choreapp.ChoreDefinition) {
	owner := *definition.CurrentTask.AssignedToUserID
	call("PUT", "/api/chore-definitions/"+definition.ID, `{"name":"Empty bins","dueDate":"2030-01-01","recurrenceType":"daily","recurrenceCount":2}`, 200)
	assert.NoError(t, json.Unmarshal(call("GET", "/api/chore-definitions/"+definition.ID, "", 200), &definition))
	if definition.CurrentTask.Name != "Empty bins" || definition.CurrentTask.DueDate.Format("2006-01-02") != "2020-01-01" || *definition.CurrentTask.AssignedToUserID != owner {
		t.Fatalf("edit changed task ownership or date: %+v", definition)
	}
	call("POST", "/api/chores/"+definition.CurrentTask.ID+"/skip", "", 204)
	call("POST", "/api/chores/"+definition.CurrentTask.ID+"/complete", "", 409)
	call("GET", "/api/chores/"+definition.CurrentTask.ID, "", 409)
	assert.NoError(t, json.Unmarshal(call("GET", "/api/chore-definitions/"+definition.ID, "", 200), &definition))
	if definition.CurrentTask == nil {
		t.Fatal("skip did not create successor")
	}
	call("POST", "/api/chores/"+definition.CurrentTask.ID+"/complete", "", 204)
	checkFinishedDefinition(t, call, definition)
}

func checkFinishedDefinition(t *testing.T, call func(method string, path string, body string, status int) []byte, definition choreapp.ChoreDefinition) {
	var active []choreapp.ChoreDefinition
	assert.NoError(t, json.Unmarshal(call("GET", "/api/chore-definitions", "", 200), &active))
	if len(active) != 0 {
		t.Fatal("finished definition remains active")
	}
	var history struct {
		Items      []choreapp.Chore
		NextCursor string
	}
	assert.NoError(t, json.Unmarshal(call("GET", "/api/chore-history?definition_id="+definition.ID+"&limit=1", "", 200), &history))
	if len(history.Items) != 1 || history.NextCursor == "" {
		t.Fatalf("history pagination: %+v", history)
	}
	assert.NoError(t, json.Unmarshal(call("GET", "/api/chore-history?definition_id="+definition.ID+"&cursor="+history.NextCursor, "", 200), &history))
	if len(history.Items) != 1 {
		t.Fatal("missing second history page")
	}
	call("DELETE", "/api/chore-definitions/"+definition.ID, "", 204)
	call("GET", "/api/chore-history?definition_id="+definition.ID, "", 200)
	call("GET", "/api/chore-history?limit=0", "", 400)
	call("POST", "/api/chore-definitions", `{"name":"One off"}`, 201)
}

func assertChoreWire(t *testing.T, payload json.RawMessage) {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatal(err)
	}
	want := []string{"AssignedToUserID", "CategoryID", "CompletedAt", "CompletedByUserID", "CreatedAt", "CreatedByUserID", "Description", "DueDate", "DueTime", "EligibleAssignees", "ID", "IsForecast", "LastAssignedIndex", "Name", "RecurOnComplete", "RecurrenceCount", "RecurrenceType", "RecurrenceUntil", "RecurrenceValue", "ResolvedAt", "ResolvedByUserID", "SeriesID", "Status", "UpdatedAt"}
	if got := slices.Sorted(maps.Keys(fields)); !slices.Equal(got, want) {
		t.Errorf("chore response keys = %v; want %v", got, want)
	}
	if string(fields["RecurrenceType"]) != `"daily"` || string(fields["Status"]) != `"pending"` || string(fields["CompletedAt"]) != "null" {
		t.Errorf("recurrence, status or null completion changed: %s", payload)
	}
}
