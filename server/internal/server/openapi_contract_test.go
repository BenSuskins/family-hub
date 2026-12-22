package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/bensuskins/family-hub/internal/apidocs"
	choreapp "github.com/bensuskins/family-hub/internal/application/chores"
	mealapp "github.com/bensuskins/family-hub/internal/application/meals"
	"github.com/bensuskins/family-hub/internal/config"
	inventorydomain "github.com/bensuskins/family-hub/internal/domain/inventory"
	"github.com/bensuskins/family-hub/internal/models"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/go-chi/chi/v5"
)

type contractFixture struct {
	database      *sql.DB
	application   *Server
	specification *openapi3.T
	router        routers.Router
	requests      int
}

func newContractFixture(t *testing.T) *contractFixture {
	t.Helper()
	specification, err := openapi3.NewLoader().LoadFromData(apidocs.Specification())
	if err != nil {
		t.Fatal(err)
	}
	if err := specification.Validate(context.Background()); err != nil {
		t.Fatal(err)
	}
	contractRouter, err := legacy.NewRouter(specification)
	if err != nil {
		t.Fatal(err)
	}
	database := testutil.NewTestDatabase(t)
	users := repository.NewUserRepository(database)
	tokens := repository.NewAPITokenRepository(database)
	for _, role := range []models.Role{models.RoleMember, models.RoleAdmin} {
		user, err := users.Create(context.Background(), models.User{OIDCSubject: string(role), Email: string(role) + "@example.com", Name: string(role), Role: role})
		if err != nil {
			t.Fatal(err)
		}
		_, err = tokens.Create(context.Background(), models.APIToken{Name: string(role), TokenHash: repository.HashToken(string(role)), Scope: models.TokenScopeAPI, CreatedByUserID: user.ID})
		if err != nil {
			t.Fatal(err)
		}
		if role == models.RoleAdmin {
			_, err = tokens.Create(context.Background(), models.APIToken{Name: "display", TokenHash: repository.HashToken("display"), Scope: models.TokenScopeDisplay, CreatedByUserID: user.ID})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	return &contractFixture{database: database, application: New(database, config.Config{APIDocsEnabled: true}), specification: specification, router: contractRouter}
}

func (fixture *contractFixture) request(t *testing.T, method, path, token, body string, validateRequest bool, headers ...http.Header) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	for _, header := range headers {
		for name, values := range header {
			request.Header[name] = append([]string(nil), values...)
		}
	}
	fixture.requests++
	request.RemoteAddr = fmt.Sprintf("198.18.%d.%d:1234", fixture.requests/250, fixture.requests%250+1)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	route, parameters, err := fixture.router.FindRoute(request)
	if err != nil {
		t.Fatal(err)
	}
	input := &openapi3filter.RequestValidationInput{Request: request, PathParams: parameters, Route: route, Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
	if validateRequest {
		if err := openapi3filter.ValidateRequest(context.Background(), input); err != nil {
			t.Fatalf("%s %s request: %v", method, path, err)
		}
	}
	response := httptest.NewRecorder()
	fixture.application.router.ServeHTTP(response, request)
	validation := &openapi3filter.ResponseValidationInput{RequestValidationInput: input, Status: response.Code, Header: response.Header(), Options: &openapi3filter.Options{IncludeResponseStatus: true}}
	validation.SetBodyBytes(response.Body.Bytes())
	if response.Code >= 400 || strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
		if err := openapi3filter.ValidateResponse(context.Background(), validation); err != nil {
			t.Fatalf("%s %s response %d: %v\n%s", method, path, response.Code, err, response.Body.String())
		}
	} else {
		validation.Options.ExcludeResponseBody = true
		if err := openapi3filter.ValidateResponse(context.Background(), validation); err != nil {
			t.Fatal(err)
		}
	}
	return response
}

func TestOpenAPITracksEveryRegisteredOperation(t *testing.T) {
	fixture := newContractFixture(t)
	actual := map[string]bool{}
	if err := chi.Walk(fixture.application.router, func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		actual[method+" "+path] = true
		documented := fixture.specification.Paths.Value(path)
		if documented == nil || documented.GetOperation(method) == nil {
			t.Errorf("undocumented operation: %s %s", method, path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for path, item := range fixture.specification.Paths.Map() {
		for method := range item.Operations() {
			if !actual[method+" "+path] {
				t.Errorf("documented operation is not registered: %s %s", method, path)
			}
		}
	}
}

func TestOpenAPIAccessRulesAgainstRealRouter(t *testing.T) {
	fixture := newContractFixture(t)
	placeholder := regexp.MustCompile(`\{[^}]+\}`)
	for path, item := range fixture.specification.Paths.Map() {
		for method, operation := range item.Operations() {
			access, _ := operation.Extensions["x-access"].(string)
			if access == "public" || access == "developer" {
				continue
			}
			t.Run(method+" "+path, func(t *testing.T) {
				target := placeholder.ReplaceAllString(path, "missing")
				credentials := []string{"", "invalid"}
				if access == "oidc" {
					credentials = []string{""}
				}
				for _, token := range credentials {
					response := fixture.request(t, method, target, token, "", false)
					if response.Code != http.StatusUnauthorized {
						t.Fatalf("%s credential %q: got %d, want 401", access, token, response.Code)
					}
				}
				if access == "oidc" {
					return
				}
				wrongScope := "display"
				if access == "display" {
					wrongScope = "member"
				}
				if response := fixture.request(t, method, target, wrongScope, "", false); response.Code != http.StatusUnauthorized {
					t.Fatalf("wrong scope: got %d, want 401", response.Code)
				}
				if access == "admin" {
					if response := fixture.request(t, method, target, "member", "", false); response.Code != http.StatusForbidden {
						t.Fatalf("member on admin route: got %d, want 403", response.Code)
					}
				}
			})
		}
	}
}

func TestOpenAPIReadContracts(t *testing.T) {
	fixture := newContractFixture(t)
	for _, path := range []string{
		"/api/client-config", "/api/me", "/api/users", "/api/categories", "/api/settings", "/api/home-info", "/api/weather", "/api/departures", "/api/chores", "/api/chore-definitions", "/api/chore-history", "/api/meals", "/api/recipes", "/api/calendar", "/api/inventory", "/api/shopping", "/api/goals", "/api/goal-preferences", "/api/scratchpad", "/api/chore-reminders", "/api/bin-collections", "/api/dashboard", "/api/tokens", "/api/calendars", "/api/displays",
		"/api/display/home-info", "/api/display/weather", "/api/display/departures", "/api/display/bin-collections", "/api/display/chores", "/api/display/dashboard", "/api/display/people", "/api/display/meals", "/api/display/calendar", "/api/display/shopping", "/api/display/inventory", "/api/display/scratchpad", "/api/display/recipes", "/api/openapi.json",
	} {
		t.Run(path, func(t *testing.T) {
			token := "admin"
			if strings.HasPrefix(path, "/api/display/") {
				token = "display"
			}
			response := fixture.request(t, http.MethodGet, path, token, "", true)
			if response.Code != http.StatusOK {
				t.Fatalf("got %d: %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestOpenAPIChoreLifecycleContract(t *testing.T) {
	fixture := newContractFixture(t)
	created := fixture.request(t, http.MethodPost, "/api/chores", "member", `{"name":"Take out bins","recurrenceType":"none"}`, true)
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	var chore choreapp.Chore
	if err := json.Unmarshal(created.Body.Bytes(), &chore); err != nil {
		t.Fatal(err)
	}
	path := "/api/chores/" + chore.ID
	completed := fixture.request(t, http.MethodPost, path+"/complete", "member", "", true)
	if completed.Code != http.StatusNoContent {
		t.Fatalf("complete: %d %s", completed.Code, completed.Body.String())
	}
	repeated := fixture.request(t, http.MethodPost, path+"/complete", "member", "", true)
	if repeated.Code != http.StatusConflict {
		t.Fatalf("repeat: %d %s", repeated.Code, repeated.Body.String())
	}
	saved := fixture.request(t, http.MethodGet, path, "member", "", true)
	if !bytes.Contains(saved.Body.Bytes(), []byte(`"Status":"completed"`)) {
		t.Fatalf("saved state: %s", saved.Body.String())
	}
}

func TestOpenAPIRejectsInvalidResponseShapes(t *testing.T) {
	fixture := newContractFixture(t)
	request := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	route, parameters, err := fixture.router.FindRoute(request)
	if err != nil {
		t.Fatal(err)
	}
	for _, payload := range []string{`{"id":"wrong-casing"}`, `{"ID":42}`, `[]`} {
		input := &openapi3filter.ResponseValidationInput{RequestValidationInput: &openapi3filter.RequestValidationInput{Request: request, PathParams: parameters, Route: route}, Status: 200, Header: http.Header{"Content-Type": []string{"application/json"}}}
		input.SetBodyBytes([]byte(payload))
		if err := openapi3filter.ValidateResponse(context.Background(), input); err == nil {
			t.Fatalf("invalid response accepted: %s", payload)
		}
	}
}

func TestOpenAPIChoreDefinitionLifecycleContract(t *testing.T) {
	fixture := newContractFixture(t)
	created := fixture.request(t, http.MethodPost, "/api/chore-definitions", "member", `{"name":"Bins","dueDate":"2026-01-01","recurrenceType":"daily","recurrenceCount":2}`, true)
	if created.Code != http.StatusCreated {
		t.Fatalf("create definition: %d %s", created.Code, created.Body.String())
	}
	var definition struct {
		ID          string
		CurrentTask *choreapp.Chore
	}
	if err := json.Unmarshal(created.Body.Bytes(), &definition); err != nil {
		t.Fatal(err)
	}
	if definition.ID == "" || definition.CurrentTask == nil {
		t.Fatalf("missing current chore: %s", created.Body.String())
	}
	definitionPath := "/api/chore-definitions/" + definition.ID
	updated := fixture.request(t, http.MethodPut, definitionPath, "member", `{"name":"Bins edited","dueDate":"2026-01-01","recurrenceType":"daily","recurrenceCount":2}`, true)
	if updated.Code != http.StatusOK {
		t.Fatalf("update: %d %s", updated.Code, updated.Body.String())
	}
	skipped := fixture.request(t, http.MethodPost, "/api/chores/"+definition.CurrentTask.ID+"/skip", "member", "", true)
	if skipped.Code != http.StatusNoContent {
		t.Fatalf("skip: %d %s", skipped.Code, skipped.Body.String())
	}
	history := fixture.request(t, http.MethodGet, "/api/chore-history?definition_id="+definition.ID+"&limit=1", "member", "", true)
	if history.Code != http.StatusOK {
		t.Fatalf("history: %d %s", history.Code, history.Body.String())
	}
}

func TestOpenAPIHouseholdDataContract(t *testing.T) {
	fixture := newContractFixture(t)
	areaResponse := fixture.request(t, http.MethodPost, "/api/inventory/areas", "member", `{"name":"Pantry"}`, true)
	if areaResponse.Code != http.StatusCreated {
		t.Fatalf("area: %d %s", areaResponse.Code, areaResponse.Body.String())
	}
	var area inventorydomain.Area
	if err := json.Unmarshal(areaResponse.Body.Bytes(), &area); err != nil {
		t.Fatal(err)
	}
	itemResponse := fixture.request(t, http.MethodPost, "/api/inventory/areas/"+area.ID+"/items", "member", `{"name":"Milk","trackingMode":"count","quantity":5}`, true)
	if itemResponse.Code != http.StatusCreated {
		t.Fatalf("item: %d %s", itemResponse.Code, itemResponse.Body.String())
	}
	var stock inventorydomain.Item
	if err := json.Unmarshal(itemResponse.Body.Bytes(), &stock); err != nil {
		t.Fatal(err)
	}
	updated := fixture.request(t, http.MethodPatch, "/api/inventory/items/"+stock.ID+"/stock", "member", `{"quantityDelta":2}`, true)
	if updated.Code != http.StatusOK {
		t.Fatalf("stock: %d %s", updated.Code, updated.Body.String())
	}
	shoppingBody := fmt.Sprintf(`{"name":"Milk","inventoryItemID":%q}`, stock.ID)
	shoppingResponse := fixture.request(t, http.MethodPost, "/api/shopping/items", "member", shoppingBody, true)
	if shoppingResponse.Code != http.StatusCreated {
		t.Fatalf("shopping: %d %s", shoppingResponse.Code, shoppingResponse.Body.String())
	}
	var shopping struct {
		ID         string  `json:"id"`
		Version    int     `json:"version"`
		PurchaseID *string `json:"purchaseID"`
	}
	if err := json.Unmarshal(shoppingResponse.Body.Bytes(), &shopping); err != nil {
		t.Fatal(err)
	}
	purchaseBody := fmt.Sprintf(`{"purchased":true,"version":%d}`, shopping.Version)
	purchased := fixture.request(t, http.MethodPatch, "/api/shopping/items/"+shopping.ID, "member", purchaseBody, true)
	if purchased.Code != http.StatusOK {
		t.Fatalf("purchase: %d %s", purchased.Code, purchased.Body.String())
	}
	if err := json.Unmarshal(purchased.Body.Bytes(), &shopping); err != nil {
		t.Fatal(err)
	}
	if shopping.PurchaseID == nil {
		t.Fatal("purchase ID missing")
	}
	restockBody := fmt.Sprintf(`{"purchaseID":%q,"quantity":2}`, *shopping.PurchaseID)
	restocked := fixture.request(t, http.MethodPost, "/api/shopping/items/"+shopping.ID+"/restock", "member", restockBody, true)
	if restocked.Code != http.StatusOK {
		t.Fatalf("restock: %d %s", restocked.Code, restocked.Body.String())
	}
	drawing := fixture.request(t, http.MethodPut, "/api/scratchpad", "member", `{"strokes":[{"color":"#3c654c","points":[{"x":0.2,"y":0.3}]}]}`, true)
	if drawing.Code != http.StatusOK {
		t.Fatalf("drawing: %d %s", drawing.Code, drawing.Body.String())
	}
	home := fixture.request(t, http.MethodPatch, "/api/home-info", "admin", `{"latitude":51.5,"longitude":-0.1,"timezone":"Europe/London","arrivalMarginMinutes":10}`, true)
	if home.Code != http.StatusOK {
		t.Fatalf("home: %d %s", home.Code, home.Body.String())
	}
}

func TestOpenAPICalendarSubscriptionsContract(t *testing.T) {
	fixture := newContractFixture(t)
	listed := fixture.request(t, http.MethodGet, "/api/calendars", "admin", "", true)
	if listed.Code != http.StatusOK {
		t.Fatalf("list: %d %s", listed.Code, listed.Body.String())
	}
	missing := fixture.request(t, http.MethodPatch, "/api/calendars/missing/color", "admin", `{"color":"blue"}`, true)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing calendar: %d %s", missing.Code, missing.Body.String())
	}
}

func TestOpenAPIIdentityExchangeContract(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer oidc" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"sub":"contract-identity","email":"identity@example.com","name":"Family"}`))
	}))
	defer provider.Close()
	fixture := newContractFixture(t)
	fixture.application = New(fixture.database, config.Config{APIDocsEnabled: true, OIDCUserInfoURL: provider.URL})
	response := fixture.request(t, http.MethodPost, "/api/auth/exchange?client=web", "oidc", "", true)
	if response.Code != http.StatusOK {
		t.Fatalf("exchange: %d %s", response.Code, response.Body.String())
	}

	var payload struct {
		User map[string]json.RawMessage `json:"user"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	record, err := repository.NewUserRepository(fixture.database).FindByOIDCSubject(context.Background(), "contract-identity")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]json.RawMessage
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(payload.User, want) {
		t.Errorf("exchange user = %v; want the original user response fields", payload.User)
	}
}

func TestOpenAPIDisplayAndReminderContract(t *testing.T) {
	fixture := newContractFixture(t)
	challenge := fixture.request(t, http.MethodPost, "/api/display-pairing/challenges", "", "", true)
	if challenge.Code != http.StatusCreated {
		t.Fatalf("challenge: %d %s", challenge.Code, challenge.Body.String())
	}
	var data struct {
		ID   string `json:"challengeId"`
		Code string `json:"pairingCode"`
	}
	if err := json.Unmarshal(challenge.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"pairingCode":%q,"name":"Kitchen"}`, data.Code)
	approved := fixture.request(t, http.MethodPost, "/api/display-pairing/challenges/"+data.ID+"/approve", "admin", body, true)
	if approved.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", approved.Code, approved.Body.String())
	}
	claimed := fixture.request(t, http.MethodPost, "/api/display-pairing/challenges/"+data.ID+"/claim", "", fmt.Sprintf(`{"pairingCode":%q}`, data.Code), true)
	if claimed.Code != http.StatusOK {
		t.Fatalf("claim: %d %s", claimed.Code, claimed.Body.String())
	}
	var credentials struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(claimed.Body.Bytes(), &credentials); err != nil {
		t.Fatal(err)
	}
	settings := fixture.request(t, http.MethodGet, "/api/display/settings", credentials.Token, "", true)
	if settings.Code != http.StatusOK {
		t.Fatalf("settings: %d %s", settings.Code, settings.Body.String())
	}
	reminders := fixture.request(t, http.MethodPatch, "/api/chore-reminders", "admin", `{"enabled":false,"times":["09:00","18:00"]}`, true)
	if reminders.Code != http.StatusOK {
		t.Fatalf("reminders: %d %s", reminders.Code, reminders.Body.String())
	}
}

func TestOpenAPIRecipeCatalogueContract(t *testing.T) {
	fixture := newContractFixture(t)
	created := fixture.request(t, http.MethodPost, "/api/recipes", "member", `{"title":"Soup","steps":["Cook 10 minutes"],"ingredients":[{"name":"Main","items":["Water"]}]}`, true)
	if created.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	var item models.Recipe
	if err := json.Unmarshal(created.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	if item.ID == "" {
		t.Fatal("missing recipe ID")
	}
	list := fixture.request(t, http.MethodGet, "/api/recipes", "member", "", true)
	if list.Code != http.StatusOK {
		t.Fatalf("list: %d %s", list.Code, list.Body.String())
	}
	detail := fixture.request(t, http.MethodGet, "/api/recipes/"+item.ID, "member", "", true)
	if detail.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", detail.Code, detail.Body.String())
	}
	updated := fixture.request(t, http.MethodPut, "/api/recipes/"+item.ID, "member", `{"title":"Stew","steps":["Simmer"],"ingredients":[]}`, true)
	if updated.Code != http.StatusOK {
		t.Fatalf("update: %d %s", updated.Code, updated.Body.String())
	}
	mealBody := fmt.Sprintf(`{"date":"2026-01-01","mealType":"dinner","name":"Stew","recipeID":%q}`, item.ID)
	meal := fixture.request(t, http.MethodPost, "/api/meals", "member", mealBody, true)
	if meal.Code != http.StatusOK {
		t.Fatalf("meal: %d %s", meal.Code, meal.Body.String())
	}
	deleted := fixture.request(t, http.MethodDelete, "/api/recipes/"+item.ID, "member", "", true)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", deleted.Code, deleted.Body.String())
	}
	meals := fixture.request(t, http.MethodGet, "/api/meals?week=2026-01-01", "member", "", true)
	var plans []mealapp.Meal
	if err := json.Unmarshal(meals.Body.Bytes(), &plans); err != nil {
		t.Fatal(err)
	}
	if meals.Code != http.StatusOK || len(plans) != 1 || plans[0].RecipeID != nil {
		t.Fatalf("meal after deletion: %d %s", meals.Code, meals.Body.String())
	}

}

func TestOpenAPIGoalLifecycleContract(t *testing.T) {
	fixture := newContractFixture(t)
	users := map[string]string{}
	for _, name := range []string{"member", "admin"} {
		var user struct{ ID string }
		if err := json.Unmarshal(fixture.request(t, http.MethodGet, "/api/me", name, "", true).Body.Bytes(), &user); err != nil {
			t.Fatal(err)
		}
		users[name] = user.ID
	}
	type goal struct {
		ID          string `json:"id"`
		Status      string `json:"status"`
		Flower      string `json:"flower"`
		OpenPeriods []struct {
			ID       string  `json:"id"`
			Progress float64 `json:"progress"`
			State    string  `json:"state"`
		} `json:"openPeriods"`
	}
	send := func(method, path, token, body string, want int, result any) {
		t.Helper()
		response := fixture.request(t, method, path, token, body, true)
		if response.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, want, response.Body.String())
		}
		if result != nil {
			if err := json.Unmarshal(response.Body.Bytes(), result); err != nil {
				t.Fatal(err)
			}
		}
	}
	var created []goal
	send(http.MethodPost, "/api/goals", "admin", fmt.Sprintf(`{"title":"Run","period":"weekly","measure":"count","repeating":true,"target":2,"unit":"runs","flower":"tulip","sharing":"each","starts":"current","assigneeIDs":[%q,%q]}`, users["member"], users["admin"]), http.StatusCreated, &created)
	if len(created) != 2 {
		t.Fatalf("created %+v", created)
	}
	path := "/api/goals/" + created[0].ID
	progress := fmt.Sprintf(`{"id":"entry","periodID":%q,"amount":2}`, created[0].OpenPeriods[0].ID)
	send(http.MethodPost, path+"/progress", "admin", progress, http.StatusForbidden, nil)
	var logged goal
	send(http.MethodPost, path+"/progress", "member", progress, http.StatusOK, &logged)
	if logged.OpenPeriods[0].State != "completed" || logged.Status != "active" {
		t.Fatalf("logged %+v", logged)
	}
	send(http.MethodDelete, path+"/progress/entry", "member", "", http.StatusOK, &logged)
	if logged.OpenPeriods[0].Progress != 0 {
		t.Fatalf("undone %+v", logged)
	}
	send(http.MethodPut, path, "admin", fmt.Sprintf(`{"title":"Run more","target":4,"assigneeIDs":[%q]}`, users["member"]), http.StatusOK, &logged)
	if logged.Flower != "tulip" {
		t.Fatalf("flower after an edit without one: %+v", logged)
	}
	send(http.MethodPost, path+"/pause", "member", "", http.StatusOK, &logged)
	if logged.Status != "paused" {
		t.Fatalf("paused %+v", logged)
	}
	send(http.MethodPost, path+"/progress", "member", progress, http.StatusConflict, nil)
	send(http.MethodPost, path+"/resume", "member", "", http.StatusOK, nil)
	send(http.MethodGet, path+"/history", "member", "", http.StatusOK, nil)
	send(http.MethodDelete, path, "member", "", http.StatusNoContent, nil)
	send(http.MethodPut, path, "admin", fmt.Sprintf(`{"title":"Run","target":4,"assigneeIDs":[%q]}`, users["member"]), http.StatusNotFound, nil)
	var listed []goal
	send(http.MethodGet, "/api/goals", "member", "", http.StatusOK, &listed)
	if len(listed) != 1 {
		t.Fatalf("listed %+v", listed)
	}
	send(http.MethodPost, "/api/goals", "admin", `{"title":"Run","period":"weekly","measure":"done","sharing":"together","starts":"current","assigneeIDs":["missing"]}`, http.StatusBadRequest, nil)
	send(http.MethodPut, "/api/goal-preferences", "member", `{"checkInEnabled":true,"checkInWeekday":6,"checkInTime":"07:30"}`, http.StatusOK, nil)
	send(http.MethodPut, "/api/goal-preferences", "member", `{"checkInEnabled":true,"checkInWeekday":6,"checkInTime":"7am"}`, http.StatusBadRequest, nil)
}
