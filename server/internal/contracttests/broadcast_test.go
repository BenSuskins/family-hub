package contracttests

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	app "github.com/bensuskins/family-hub/internal/application/notifications"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	"github.com/bensuskins/family-hub/internal/testutil"
	"github.com/bensuskins/family-hub/internal/testutil/assert"
)

type broadcastStoreFake struct {
	mutex          sync.Mutex
	owner, message string
	created        time.Time
	delivery       app.BroadcastDelivery
}

func (b *broadcastStoreFake) Prepare(_ context.Context, _, owner, message string, now time.Time) (time.Time, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if b.owner == "" {
		b.owner = owner
		b.message = message
		b.created = now
		b.delivery = app.BroadcastDelivery{ID: "delivery", Device: app.Device{ID: "device"}, State: app.DeliveryPending}
	}
	if b.owner != owner || b.message != message {
		return time.Time{}, app.ErrBroadcastConflict
	}
	return b.created.Add(5 * time.Minute), nil
}

func (b *broadcastStoreFake) Deliveries(context.Context, string) ([]app.BroadcastDelivery, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return []app.BroadcastDelivery{b.delivery}, nil
}

func (b *broadcastStoreFake) Claim(_ context.Context, _ string, _ time.Time) (bool, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if b.delivery.State != app.DeliveryPending && b.delivery.State != app.DeliveryRetry {
		return false, nil
	}
	b.delivery.State = app.DeliverySending
	return true, nil
}

func (b *broadcastStoreFake) Finish(_ context.Context, _ string, state app.DeliveryState) error {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	b.delivery.State = state
	return nil
}

func TestBroadcastStoreContract(t *testing.T) {
	factories := map[string]func(*testing.T) (app.BroadcastStore, string){
		"fake": func(*testing.T) (app.BroadcastStore, string) { return &broadcastStoreFake{}, "user" },
		"sqlite": func(t *testing.T) (app.BroadcastStore, string) {
			database := testutil.NewTestDatabase(t)
			ctx := context.Background()
			user, err := sqlite.NewUserRepository(database).Create(ctx, userapp.User{OIDCSubject: "broadcast-contract", Email: "broadcast@example.com", Name: "Admin", Role: userapp.RoleAdmin})
			assert.NoError(t, err)
			assert.NoError(t, sqlite.NewNotificationRepository(database).Register(ctx, app.Device{ID: "device", UserID: user.ID, Token: "token", Environment: "sandbox"}))
			return sqlite.NewBroadcastRepository(database), user.ID
		},
	}
	for name, factory := range factories {
		t.Run(name, func(t *testing.T) { checkBroadcastStoreContract(t, factory) })
	}
}

func checkBroadcastStoreContract(t *testing.T, factory func(*testing.T) (app.BroadcastStore, string)) {
	store, user := factory(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	expires, err := store.Prepare(ctx, "broadcast", user, "hello", now)
	if err != nil || !expires.Equal(now.Add(5*time.Minute)) {
		t.Fatalf("prepare expires=%s err=%v", expires, err)
	}
	later, err := store.Prepare(ctx, "broadcast", user, "hello", now.Add(time.Minute))
	if err != nil || !later.Equal(expires) {
		t.Fatalf("retry expires=%s err=%v", later, err)
	}
	if _, err := store.Prepare(ctx, "broadcast", user, "different", now); !errors.Is(err, app.ErrBroadcastConflict) {
		t.Fatalf("conflict=%v", err)
	}
	deliveries, err := store.Deliveries(ctx, "broadcast")
	if err != nil || len(deliveries) != 1 || deliveries[0].Device.ID != "device" {
		t.Fatalf("deliveries=%+v err=%v", deliveries, err)
	}
	checkBroadcastClaimedOnce(t, store, ctx, now, deliveries)
}

func checkBroadcastClaimedOnce(t *testing.T, store app.BroadcastStore, ctx context.Context, now time.Time, deliveries []app.BroadcastDelivery) {
	const count = 12
	results := make(chan bool, count)
	errs := make(chan error, count)
	start := make(chan struct{})
	for range count {
		go func() {
			<-start
			claimed, err := store.Claim(ctx, deliveries[0].ID, now)
			results <- claimed
			errs <- err
		}()
	}
	close(start)
	wins := 0
	for range count {
		if <-results {
			wins++
		}
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if wins != 1 {
		t.Fatalf("claims=%d", wins)
	}
	assert.NoError(t, store.Finish(ctx, deliveries[0].ID, app.DeliveryRetry))
	claimed, err := store.Claim(ctx, deliveries[0].ID, now)
	if err != nil || !claimed {
		t.Fatalf("retry claimed=%v err=%v", claimed, err)
	}
}
