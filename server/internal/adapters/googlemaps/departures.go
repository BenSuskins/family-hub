package googlemaps

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/safehttp"
	commuteapp "github.com/bensuskins/family-hub/internal/application/commute"
)

type Driving struct {
	client       *http.Client
	key          string
	geocodingURL string
	routesURL    string
}

func NewDriving(client *http.Client, key, geocodingURL, routesURL string) *Driving {
	return &Driving{client: client, key: key, geocodingURL: geocodingURL, routesURL: routesURL}
}

func (d *Driving) DrivingSeconds(ctx context.Context, home commuteapp.Home, destination string) (int, error) {
	if d.key == "" {
		return 0, errors.New("route provider is not configured")
	}
	if home.Latitude == nil || home.Longitude == nil {
		return 0, errors.New("home location missing")
	}
	placeID, err := d.findPlace(ctx, destination)
	if err != nil {
		return 0, err
	}
	return d.routeSeconds(ctx, *home.Latitude, *home.Longitude, placeID)
}

type geocodedPlace struct {
	Partial    bool   `json:"partial_match"`
	PlaceID    string `json:"place_id"`
	Components []struct {
		Types []string `json:"types"`
	} `json:"address_components"`
}

// hasStreetNumber tells a full address from a street, town or area.
func (g geocodedPlace) hasStreetNumber() bool {
	for _, component := range g.Components {
		if slices.Contains(component.Types, "street_number") {
			return true
		}
	}
	return false
}

func (d *Driving) findPlace(ctx context.Context, destination string) (string, error) {
	parameters := url.Values{"address": {destination}, "key": {d.key}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, d.geocodingURL+"?"+parameters.Encode(), nil)
	if err != nil {
		return "", errors.New("invalid geocoding endpoint")
	}
	var places struct {
		Status  string          `json:"status"`
		Results []geocodedPlace `json:"results"`
	}
	if err := safehttp.DecodeJSON(d.client, request, &places); err != nil {
		return "", err
	}
	if places.Status == "ZERO_RESULTS" {
		return "", commuteapp.ErrUnresolvedDestination
	}
	if places.Status != "OK" {
		return "", errors.New("geocoding unavailable")
	}
	if len(places.Results) != 1 {
		return "", commuteapp.ErrUnresolvedDestination
	}
	place := places.Results[0]
	if place.Partial || place.PlaceID == "" || !place.hasStreetNumber() {
		return "", commuteapp.ErrUnresolvedDestination
	}
	return place.PlaceID, nil
}

func (d *Driving) routeSeconds(ctx context.Context, latitude, longitude float64, placeID string) (int, error) {
	body, err := json.Marshal(map[string]any{
		"origin": map[string]any{
			"location": map[string]any{"latLng": map[string]float64{"latitude": latitude, "longitude": longitude}},
		},
		"destination":              map[string]string{"placeId": placeID},
		"travelMode":               "DRIVE",
		"routingPreference":        "TRAFFIC_AWARE",
		"computeAlternativeRoutes": false,
	})
	if err != nil {
		return 0, errors.New("invalid routes request")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, d.routesURL, bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("invalid routes endpoint")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Goog-Api-Key", d.key)
	request.Header.Set("X-Goog-FieldMask", "routes.duration")
	var response struct {
		Routes []struct {
			Duration string `json:"duration"`
		} `json:"routes"`
	}
	if err := safehttp.DecodeJSON(d.client, request, &response); err != nil {
		return 0, err
	}
	if len(response.Routes) == 0 {
		return 0, commuteapp.ErrUnresolvedDestination
	}
	duration, err := time.ParseDuration(response.Routes[0].Duration)
	if err != nil || duration <= 0 || duration > 7*24*time.Hour {
		return 0, errors.New("invalid driving duration")
	}
	seconds := int((duration + time.Second - 1) / time.Second)
	return seconds, nil
}
