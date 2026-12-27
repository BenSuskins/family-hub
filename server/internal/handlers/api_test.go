package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAPIHandler_ClientConfig(t *testing.T) {
	tests := []struct {
		name         string
		clientID     string
		oidcIssuer   string
		wantStatus   int
		wantClientID string
		wantIssuer   string
	}{
		{
			name:         "returns client config as JSON",
			clientID:     "familyhub-ios",
			oidcIssuer:   "https://auth.example.com/application/o/familyhub",
			wantStatus:   http.StatusOK,
			wantClientID: "familyhub-ios",
			wantIssuer:   "https://auth.example.com/application/o/familyhub",
		},
		{
			name:       "empty config still returns 200",
			clientID:   "",
			oidcIssuer: "",
			wantStatus: http.StatusOK,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := &APIHandler{clientID: test.clientID, oidcIssuer: test.oidcIssuer}

			request := httptest.NewRequest(http.MethodGet, "/api/client-config", nil)
			recorder := httptest.NewRecorder()
			handler.ClientConfig(recorder, request)

			if recorder.Code != test.wantStatus {
				t.Fatalf("want status %d, got %d", test.wantStatus, recorder.Code)
			}

			var body struct {
				ClientID string `json:"clientID"`
				Issuer   string `json:"issuer"`
			}
			if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
				t.Fatalf("decoding response: %v", err)
			}
			if body.ClientID != test.wantClientID {
				t.Errorf("want clientID %q, got %q", test.wantClientID, body.ClientID)
			}
			if body.Issuer != test.wantIssuer {
				t.Errorf("want issuer %q, got %q", test.wantIssuer, body.Issuer)
			}
		})
	}
}
