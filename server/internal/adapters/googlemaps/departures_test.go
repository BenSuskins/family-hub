package googlemaps

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/safehttp"
	commuteapp "github.com/bensuskins/family-hub/internal/application/commute"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type googleDrivingContractCase struct {
	name, geocode, route string
	status               int
	seconds              int
	unresolved           bool
}

func TestGoogleDrivingContract(t *testing.T) {
	latitude, longitude := 51.8, 0.7
	home := commuteapp.Home{Latitude: &latitude, Longitude: &longitude, Timezone: "Europe/London"}
	for _, example := range []googleDrivingContractCase{
		{"valid", `{"status":"OK","results":[{"place_id":"place-one","address_components":[{"types":["street_number"]}]}]}`, `{"routes":[{"duration":"1200.5s"}]}`, 200, 1201, false},
		{"no match", `{"status":"ZERO_RESULTS","results":[]}`, `{}`, 200, 0, true},
		{"ambiguous", `{"status":"OK","results":[{"place_id":"one"},{"place_id":"two"}]}`, `{}`, 200, 0, true},
		{"partial", `{"status":"OK","results":[{"place_id":"one","partial_match":true}]}`, `{}`, 200, 0, true},
		{"vague", `{"status":"OK","results":[{"place_id":"school"}]}`, `{}`, 200, 0, true},
		{"denied", `{"status":"REQUEST_DENIED","error_message":"do-not-expose-key"}`, `{}`, 200, 0, false},
		{"http failure", `{}`, `{}`, 503, 0, false},
		{"malformed", `invalid`, `{}`, 200, 0, false},
		{"missing route", `{"status":"OK","results":[{"place_id":"one","address_components":[{"types":["street_number"]}]}]}`, `{"routes":[]}`, 200, 0, true},
	} {
		t.Run(example.name, func(t *testing.T) { checkGoogleDrivingContract(t, home, example) })
	}
}

func checkGoogleDrivingContract(t *testing.T, home commuteapp.Home, example googleDrivingContractCase) {
	server := httptest.NewServer(googleStub(t, example))
	defer server.Close()
	provider := NewGoogleDriving(server.Client(), "do-not-expose-key", server.URL+"/geocode", server.URL+"/routes")
	seconds, err := provider.DrivingSeconds(context.Background(), home, "10 High Street")
	if example.seconds > 0 {
		if err != nil || seconds != example.seconds {
			t.Fatalf("got %d %v", seconds, err)
		}
		return
	}
	if err == nil {
		t.Fatal("expected error")
	}
	if errors.Is(err, commuteapp.ErrUnresolvedDestination) != example.unresolved {
		t.Fatalf("wrong error: %v", err)
	}
	if strings.Contains(err.Error(), "do-not-expose-key") {
		t.Fatal("credential exposed")
	}
}

func googleStub(t *testing.T, example googleDrivingContractCase) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(example.status)
		if request.URL.Path == "/geocode" {
			assert.Write(t, writer, example.geocode)
			return
		}
		if request.Header.Get("X-Goog-Api-Key") != "do-not-expose-key" || request.Header.Get("X-Goog-FieldMask") != "routes.duration" {
			t.Error("missing route credentials or field mask")
		}
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body["travelMode"] != "DRIVE" || body["routingPreference"] != "TRAFFIC_AWARE" {
			t.Error("route must use driving traffic")
		}
		assert.Write(t, writer, example.route)
	})
}

func TestGoogleDrivingLive(t *testing.T) {
	key := os.Getenv("GOOGLE_MAPS_API_KEY")
	if os.Getenv("RUN_HOUSEHOLD_PROVIDER_CHECK") != "1" || key == "" {
		t.Skip("set RUN_HOUSEHOLD_PROVIDER_CHECK=1 and GOOGLE_MAPS_API_KEY for the public-location provider check")
	}
	latitude, longitude := 51.5074, -0.1278
	home := commuteapp.Home{Latitude: &latitude, Longitude: &longitude, Timezone: "Europe/London", ArrivalMarginMinutes: 10}
	provider := NewGoogleDriving(safehttp.NewClient(10*time.Second), key, "https://maps.googleapis.com/maps/api/geocode/json", "https://routes.googleapis.com/directions/v2:computeRoutes")
	seconds, err := provider.DrivingSeconds(context.Background(), home, "10 Downing Street, London SW1A 2AA, UK")
	if err != nil || seconds <= 0 {
		t.Fatalf("live route unavailable: %v", err)
	}
}
