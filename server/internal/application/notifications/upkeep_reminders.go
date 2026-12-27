package notifications

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	upkeepReminderSlot = 4
	upkeepReminderHour = 9
)

// UpkeepSchedule is the family's reminder choice and the jobs still to do.
type UpkeepSchedule struct {
	Enabled  bool
	LeadDays int
	Jobs     []UpkeepJob
}

type UpkeepJob struct {
	Name, Due string
}

type UpkeepConfig interface {
	UpkeepSchedule(context.Context) (UpkeepSchedule, error)
	HouseholdLocation(context.Context) (*time.Location, error)
}

// UpkeepReminderService sends one notification when a job's lead time starts and another on the day it is due.
type UpkeepReminderService struct {
	config  UpkeepConfig
	devices ReminderDevices
	sender  MessageSender
}

func NewUpkeepReminderService(
	config UpkeepConfig,
	devices ReminderDevices,
	sender MessageSender,
) *UpkeepReminderService {
	return &UpkeepReminderService{config: config, devices: devices, sender: sender}
}

func (u *UpkeepReminderService) Check(ctx context.Context, now time.Time) error {
	if u.sender == nil {
		return nil
	}
	location, err := u.config.HouseholdLocation(ctx)
	if err != nil {
		return err
	}
	local := now.In(location)
	scheduled := time.Date(local.Year(), local.Month(), local.Day(), upkeepReminderHour, 0, 0, 0, location)
	expires := scheduled.Add(5 * time.Minute)
	if now.Before(scheduled) || !now.Before(expires) {
		return nil
	}
	schedule, err := u.config.UpkeepSchedule(ctx)
	if err != nil || !schedule.Enabled {
		return err
	}
	message, due := upkeepMessage(schedule, local)
	if !due {
		return nil
	}
	devices, err := u.devices.Devices(ctx)
	if err != nil {
		return err
	}
	return deliverToDevices(
		ctx,
		u.devices,
		devices,
		reminderSlot{index: upkeepReminderSlot, now: now, local: local},
		func(device Device, identifier string) error {
			if err := u.sender.SendMessage(ctx, device, message, identifier, expires); err != nil {
				return fmt.Errorf("upkeep reminder delivery %s: %w", identifier, err)
			}
			return nil
		},
	)
}

func upkeepMessage(schedule UpkeepSchedule, today time.Time) (PushMessage, bool) {
	reminderDate := today.AddDate(0, 0, schedule.LeadDays)
	dueOn := func(date time.Time) []string {
		var names []string
		for _, job := range schedule.Jobs {
			if job.Due == date.Format("2006-01-02") && !slices.Contains(names, job.Name) {
				names = append(names, job.Name)
			}
		}
		return names
	}
	body := ""
	if names := dueOn(today); len(names) > 0 {
		body = strings.Join(names, ", ") + " due today."
	}
	if names := dueOn(reminderDate); len(names) > 0 {
		if body != "" {
			body += " "
		}
		body += strings.Join(names, ", ") + " due on " + reminderDate.Format("Mon 2 Jan") + "."
	}
	return PushMessage{
		Title:    "Home upkeep",
		Body:     body,
		URL:      "familyhub://upkeep",
		ThreadID: "upkeep-reminders",
	}, body != ""
}
