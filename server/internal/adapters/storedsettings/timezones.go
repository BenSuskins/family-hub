package storedsettings

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bensuskins/family-hub/internal/application/calendar"
	"github.com/bensuskins/family-hub/internal/application/commute"
)

type CalendarLocation struct{ settings Store }

func NewCalendarLocation(settings Store) CalendarLocation {
	return CalendarLocation{settings: settings}
}

func (adapter CalendarLocation) Location(ctx context.Context) (*time.Location, error) {
	name, err := homeTimezone(ctx, adapter.settings)
	if errors.Is(err, errHomeRecord) {
		return nil, fmt.Errorf("%w: %w", calendar.ErrViewLocationDecode, err)
	}
	if err != nil {
		return nil, err
	}
	// LoadLocation reads an empty name as UTC.
	return time.LoadLocation(name)
}

type DisplayCommuteTimezone struct{ settings Store }

func NewDisplayCommuteTimezone(settings Store) *DisplayCommuteTimezone {
	return &DisplayCommuteTimezone{settings}
}

func (adapter *DisplayCommuteTimezone) Timezone(ctx context.Context) commute.DisplayTimezone {
	name, err := homeTimezone(ctx, adapter.settings)
	if errors.Is(err, errHomeRecord) {
		return commute.DisplayTimezone{DecodeError: err}
	}
	return commute.DisplayTimezone{Value: name, ReadError: err}
}
