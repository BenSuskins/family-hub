package storedsettings

import (
	"context"
	"testing"

	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	"github.com/bensuskins/family-hub/internal/testutil"
)

func TestBinScheduleAdapterReadsLegacyValuesWithoutRewriting(t *testing.T) {
	settings := sqlite.NewSettingsRepository(testutil.NewTestDatabase(t))
	ctx := context.Background()
	legacy := `{"collections":null,"enabled":true,"uploaded_at":"legacy","extra":"keep"}`
	if err := settings.Set(ctx, binScheduleSetting, legacy); err != nil {
		t.Fatal(err)
	}
	schedule, err := NewBinScheduleAdapter(settings).Load(ctx)
	if err != nil || !schedule.Enabled || schedule.UploadedAt != "legacy" || schedule.Collections == nil || len(schedule.Collections) != 0 {
		t.Fatalf("load %+v, %v", schedule, err)
	}
	stored, err := settings.Get(ctx, binScheduleSetting)
	if err != nil || stored != legacy {
		t.Fatalf("legacy record rewritten: %q %v", stored, err)
	}
	if err := settings.Set(ctx, binScheduleSetting, "{"); err != nil {
		t.Fatal(err)
	}
	if _, err := NewBinScheduleAdapter(settings).Load(ctx); err == nil {
		t.Fatal("invalid stored JSON accepted")
	}
}
