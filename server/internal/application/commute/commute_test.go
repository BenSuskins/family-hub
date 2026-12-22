package commute_test

import (
	"context"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/application/commute"
)

type trainProvider struct {
	calls               int
	origin, destination string
	platform            string
}

func (provider *trainProvider) FetchTrains(_ context.Context, origin, destination string, count int) (commute.Board, error) {
	provider.calls++
	provider.origin = origin
	provider.destination = destination
	return commute.Board{Trains: []commute.Train{{ServiceID: "first", Platform: &provider.platform}}}, nil
}

func TestFetchTrainsCachesNormalizedRouteForThirtySeconds(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	provider := &trainProvider{platform: "2"}
	service := commute.New(provider, func() time.Time { return now })
	first, err := service.FetchTrains(context.Background(), " kel ", "lst", 5)
	if err != nil || provider.origin != "KEL" || provider.destination != "LST" {
		t.Fatalf("fetch: %v %+v", err, provider)
	}
	first.Trains[0].ServiceID = "changed"
	*first.Trains[0].Platform = "3"
	provider.platform = "4"
	cached, err := service.FetchTrains(context.Background(), "KEL", "LST", 5)
	if err != nil || cached.Trains[0].ServiceID != "first" || *cached.Trains[0].Platform != "2" || provider.calls != 1 {
		t.Fatalf("cache: %+v, calls %d, error %v", cached, provider.calls, err)
	}
	now = now.Add(30 * time.Second)
	_, err = service.FetchTrains(context.Background(), "KEL", "LST", 5)
	if err != nil || provider.calls != 2 {
		t.Fatalf("expiry: calls %d, error %v", provider.calls, err)
	}
}
