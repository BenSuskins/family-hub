package notifications

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

type GoalCheckInSchedule struct {
	Enabled bool
	// Weekday uses Apple's numbering: 1 is Sunday.
	Weekday int
	Time    string
}

type CheckInGoal struct {
	Title    string
	Progress string
	Complete bool
}

type GoalCheckIns interface {
	CheckInSchedule(context.Context, string) (GoalCheckInSchedule, error)
	// CheckInGoals returns the person's goals that are open for progress.
	CheckInGoals(context.Context, string) ([]CheckInGoal, error)
	HouseholdLocation(context.Context) (*time.Location, error)
}

const (
	goalCheckInSlot   = 3
	goalCheckInWindow = 5 * time.Minute
	goalsInMessage    = 3
)

// GoalCheckInService sends each person their own goals at the time they chose.
type GoalCheckInService struct {
	goals   GoalCheckIns
	devices ReminderDevices
	sender  MessageSender
}

func NewGoalCheckInService(goals GoalCheckIns, devices ReminderDevices, sender MessageSender) *GoalCheckInService {
	return &GoalCheckInService{goals: goals, devices: devices, sender: sender}
}

func (service *GoalCheckInService) Check(ctx context.Context, now time.Time) error {
	if service.sender == nil {
		return nil
	}
	location, err := service.goals.HouseholdLocation(ctx)
	if err != nil {
		return err
	}
	local := now.In(location)
	if err := service.devices.Prune(ctx, local.AddDate(0, 0, -7).Format("2006-01-02")); err != nil {
		return err
	}
	devices, err := service.devices.Devices(ctx)
	if err != nil {
		return err
	}
	people := []string{}
	devicesByPerson := map[string][]Device{}
	for _, device := range devices {
		if _, known := devicesByPerson[device.UserID]; !known {
			people = append(people, device.UserID)
		}
		devicesByPerson[device.UserID] = append(devicesByPerson[device.UserID], device)
	}
	var failures []error
	for _, person := range people {
		schedule, err := service.goals.CheckInSchedule(ctx, person)
		if err != nil {
			failures = append(failures, fmt.Errorf("goal check-in schedule: %w", err))
			continue
		}
		expires, due := schedule.due(local)
		if !due {
			continue
		}
		goals, err := service.goals.CheckInGoals(ctx, person)
		if err != nil {
			failures = append(failures, fmt.Errorf("goal check-in: %w", err))
			continue
		}
		if len(goals) == 0 {
			continue
		}
		message := GoalCheckInMessage(goals)
		for _, device := range devicesByPerson[person] {
			if err := service.deliver(ctx, device, message, local, expires); err != nil {
				failures = append(failures, err)
			}
		}
	}
	return errors.Join(failures...)
}

func (schedule GoalCheckInSchedule) due(local time.Time) (expires time.Time, due bool) {
	clock, err := time.Parse("15:04", schedule.Time)
	if err != nil || !schedule.Enabled || int(local.Weekday())+1 != schedule.Weekday {
		return time.Time{}, false
	}
	scheduled := time.Date(local.Year(), local.Month(), local.Day(), clock.Hour(), clock.Minute(), 0, 0, local.Location())
	expires = scheduled.Add(goalCheckInWindow)
	return expires, !local.Before(scheduled) && local.Before(expires)
}

func (service *GoalCheckInService) deliver(ctx context.Context, device Device, message PushMessage, local, expires time.Time) error {
	identifier, err := service.devices.Claim(ctx, device.ID, local.Format("2006-01-02"), goalCheckInSlot, local)
	if err != nil || identifier == "" {
		return err
	}
	var failure error
	retry := false
	if err := service.sender.SendMessage(ctx, device, message, identifier, expires); err != nil {
		failure = fmt.Errorf("goal check-in delivery %s: %w", identifier, err)
		retry = true
		var pushError *PushError
		if errors.As(err, &pushError) {
			retry = pushError.Retry
			if pushError.InvalidDevice {
				failure = errors.Join(failure, service.devices.Invalidate(ctx, device))
			}
		}
	}
	return errors.Join(failure, service.devices.Finish(ctx, identifier, retry))
}

func GoalCheckInMessage(goals []CheckInGoal) PushMessage {
	open := []CheckInGoal{}
	for _, goal := range goals {
		if !goal.Complete {
			open = append(open, goal)
		}
	}
	message := PushMessage{Title: "Goals check-in", URL: "familyhub://goals/check-in", ThreadID: "goal-check-ins"}
	if len(open) == 0 {
		message.Body = "You’ve hit every goal. Take a moment to enjoy it."
		return message
	}
	lines := []string{}
	for _, goal := range open[:min(len(open), goalsInMessage)] {
		line := strings.Join(strings.Fields(goal.Title), " ")
		if goal.Progress != "" {
			line += ": " + goal.Progress
		}
		lines = append(lines, line)
	}
	if extra := len(open) - goalsInMessage; extra > 0 {
		lines = append(lines, fmt.Sprintf("and %d more", extra))
	}
	message.Body = strings.Join(lines, "\n")
	return message
}
