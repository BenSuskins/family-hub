package chores

import (
	"errors"
	"time"
)

var ErrAlreadyResolved = errors.New("chore is already completed")

type Status string

const (
	StatusPending    Status = "pending"
	StatusOverdue    Status = "overdue"
	StatusCompleted  Status = "completed"
	StatusSkipped    Status = "skipped"
	StatusSuperseded Status = "superseded"
)

type Resolution struct {
	status     Status
	userID     string
	resolvedAt time.Time
}

func Restore(status Status) Resolution     { return Resolution{status: status} }
func (r Resolution) Status() Status        { return r.status }
func (r Resolution) UserID() string        { return r.userID }
func (r Resolution) ResolvedAt() time.Time { return r.resolvedAt }
func (r Resolution) Complete(userID string, now time.Time) (Resolution, error) {
	return r.resolve(StatusCompleted, userID, now)
}

func (r Resolution) Skip(userID string, now time.Time) (Resolution, error) {
	return r.resolve(StatusSkipped, userID, now)
}

func (r Resolution) resolve(status Status, userID string, now time.Time) (Resolution, error) {
	if r.status != StatusPending && r.status != StatusOverdue {
		return Resolution{}, ErrAlreadyResolved
	}
	return Resolution{status: status, userID: userID, resolvedAt: now}, nil
}
