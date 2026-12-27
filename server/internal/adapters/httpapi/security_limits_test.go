package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/oidc"
	identityapp "github.com/bensuskins/family-hub/internal/application/identity"
)

func TestDecodeJSONBodyWithLimit(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		maximum    int64
		wantStatus int
	}{
		{name: "valid body at limit", body: `{"value":1}`, maximum: 11, wantStatus: http.StatusOK},
		{name: "body above limit", body: `{"value":1} `, maximum: 11, wantStatus: http.StatusRequestEntityTooLarge},
		{name: "trailing JSON value", body: `{"value":1}{}`, maximum: 32, wantStatus: http.StatusBadRequest},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body))
			response := httptest.NewRecorder()
			var decoded map[string]int

			if decodeJSONBodyWithLimit(response, request, &decoded, test.maximum) {
				if test.wantStatus != http.StatusOK {
					t.Fatalf("expected rejection with status %d", test.wantStatus)
				}
				return
			}
			if response.Code != test.wantStatus {
				t.Fatalf("expected status %d, got %d: %s", test.wantStatus, response.Code, response.Body.String())
			}
		})
	}
}

func TestExchangeTokenUsesBoundedHTTPTimeout(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	}))
	defer provider.Close()

	handler := &APIHandler{identity: identityapp.New(oidc.NewOIDCProvider(provider.URL, &http.Client{Timeout: 10 * time.Millisecond}), nil, nil, nil, nil)}
	request := httptest.NewRequest(http.MethodPost, "/api/auth/exchange", nil)
	request.Header.Set("Authorization", "Bearer oidc-token")
	response := httptest.NewRecorder()

	handler.ExchangeToken(response, request)

	if response.Code != http.StatusBadGateway {
		t.Fatalf("expected timeout to reject exchange with 502, got %d: %s", response.Code, response.Body.String())
	}
}

func TestParseRestoreMultipartFormEnforcesRequestSizeLimit(t *testing.T) {
	body, contentType := buildMultipartFile(t, "backup.db.gz", []byte("0123456789"))
	request := httptest.NewRequest(http.MethodPost, "/", body)
	request.Header.Set("Content-Type", contentType)
	if err := parseRestoreMultipartForm(httptest.NewRecorder(), request, 8); err == nil {
		t.Fatal("expected oversized multipart request to fail")
	} else {
		var maxBytesError *http.MaxBytesError
		if !errors.As(err, &maxBytesError) {
			t.Fatalf("expected MaxBytesError, got %v", err)
		}
	}
}
