package notifications

import (
	"errors"
	"time"
)

var (
	ErrDeviceOwnership   = errors.New("device belongs to another user")
	ErrBroadcastConflict = errors.New("broadcast identifier already used")
)

type Device struct {
	ID, UserID, Token, Environment string
	APITokenHash                   *string
}

type BroadcastResult struct {
	Accepted, Failed int
}

type ChoreSettings struct {
	Enabled  bool
	Times    [2]string
	Timezone string
}

type ReminderPerson struct {
	ID, Name string
}

type ReminderChore struct {
	ID, Name           string
	DueDate            *time.Time
	AssignedToUserID   *string
	Overdue, Completed bool
}

type BinSchedule struct {
	Enabled     bool
	Collections []BinCollection
}

type BinCollection struct {
	Date, Name string
}
