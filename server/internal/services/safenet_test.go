package services_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/services"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type validateExternalURLCase struct {
	name    string
	url     string
	wantErr bool
}

func TestValidateExternalURL(t *testing.T) {
	tests := []validateExternalURLCase{
		{
			name:    "valid HTTPS URL",
			url:     "https://8.8.8.8/recipe",
			wantErr: false,
		},
		{
			name:    "valid HTTP URL",
			url:     "http://8.8.8.8/recipe",
			wantErr: false,
		},
		{
			name:    "localhost blocked",
			url:     "http://localhost:8080/secret",
			wantErr: true,
		},
		{
			name:    "127.0.0.1 blocked",
			url:     "http://127.0.0.1/secret",
			wantErr: true,
		},
		{
			name:    "cloud metadata IP blocked",
			url:     "http://169.254.169.254/latest/meta-data/",
			wantErr: true,
		},
		{
			name:    "private 10.x blocked",
			url:     "http://10.0.0.1/internal",
			wantErr: true,
		},
		{
			name:    "private 192.168.x blocked",
			url:     "http://192.168.1.1/internal",
			wantErr: true,
		},
		{
			name:    "private 172.16.x blocked",
			url:     "http://172.16.0.1/internal",
			wantErr: true,
		},
		{
			name:    "FTP scheme blocked",
			url:     "ftp://example.com/file",
			wantErr: true,
		},
		{
			name:    "file scheme blocked",
			url:     "file:///etc/passwd",
			wantErr: true,
		},
		{
			name:    "empty URL blocked",
			url:     "",
			wantErr: true,
		},
		{
			name:    "metadata.google.internal blocked",
			url:     "http://metadata.google.internal/computeMetadata/v1/",
			wantErr: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) { checkValidateExternalURL(t, testCase) })
	}
}

func checkValidateExternalURL(t *testing.T, testCase validateExternalURLCase) {
	err := services.ValidateExternalURL(t.Context(), testCase.url)
	if testCase.wantErr && err == nil {
		t.Errorf("expected error for URL %q, got nil", testCase.url)
	}
	if !testCase.wantErr && err != nil {
		t.Errorf("unexpected error for URL %q: %v", testCase.url, err)
	}
}

type redirectTransport func(*http.Request) *http.Response

func (transport redirectTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request), nil
}

func redirectResponse(location string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusFound,
		Header:     http.Header{"Location": {location}},
		Body:       io.NopCloser(strings.NewReader("")),
	}
}

func TestSafeHTTPClient_BlocksRedirectToPrivateIP(t *testing.T) {
	client := services.NewSafeHTTPClient(5 * time.Second)
	requests := 0
	client.Transport = redirectTransport(func(request *http.Request) *http.Response {
		requests++
		if request.URL.Hostname() != "8.8.8.8" {
			t.Fatalf("transport reached redirected host %s", request.URL)
		}
		return redirectResponse("http://127.0.0.1/secret")
	})
	_, err := client.Get("http://8.8.8.8/recipe")
	if err == nil || requests != 1 {
		t.Fatalf("redirect guard: requests=%d, error=%v", requests, err)
	}
}

func TestSafeHTTPClient_BlocksDirectPrivateIP(t *testing.T) {
	client := services.NewSafeHTTPClient(5 * time.Second)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		assert.Write(t, writer, "internal secret data")
	}))
	defer server.Close()

	response, err := client.Get(server.URL)
	if response != nil {
		assert.NoError(t, response.Body.Close())
	}
	if err == nil || requests.Load() != 0 {
		t.Fatalf("private connection: requests=%d, error=%v", requests.Load(), err)
	}
}

func TestSafeHTTPClient_BlocksTooManyRedirects(t *testing.T) {
	client := services.NewSafeHTTPClient(5 * time.Second)
	requests := 0
	client.Transport = redirectTransport(func(request *http.Request) *http.Response {
		requests++
		return redirectResponse(request.URL.String())
	})
	_, err := client.Get("http://8.8.8.8/recipe")
	if err == nil || requests != 10 {
		t.Fatalf("redirect limit: requests=%d, error=%v", requests, err)
	}
}
