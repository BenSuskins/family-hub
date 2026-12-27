package notifications

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type ChoreConfig interface {
	ChoreSettings(context.Context) (ChoreSettings, error)
}
type ReminderUsers interface {
	ReminderPeople(context.Context) ([]ReminderPerson, error)
}
type ReminderDevices interface {
	Devices(context.Context) ([]Device, error)
	Claim(context.Context, string, string, int, time.Time) (string, error)
	Finish(context.Context, string, bool) error
	Invalidate(context.Context, Device) error
	Prune(context.Context, string) error
}
type ReminderSender interface {
	Send(context.Context, Device, ChoreReminderSummary, string, time.Time) error
}

type reminderChoreReader interface {
	ReminderChores(context.Context) ([]ReminderChore, error)
}

type ChoreReminderService struct {
	settings ChoreConfig
	chores   reminderChoreReader
	devices  ReminderDevices
	sender   ReminderSender
	users    ReminderUsers
}

func NewChoreReminderService(
	settings ChoreConfig,
	chores reminderChoreReader,
	devices ReminderDevices,
	sender ReminderSender,
	users ...ReminderUsers,
) *ChoreReminderService {
	service := &ChoreReminderService{settings: settings, chores: chores, devices: devices, sender: sender}
	if len(users) > 0 {
		service.users = users[0]
	}
	return service
}

func (c *ChoreReminderService) Check(ctx context.Context, now time.Time) error {
	settings, err := c.settings.ChoreSettings(ctx)
	if err != nil {
		return err
	}
	if !settings.Enabled || c.sender == nil {
		return nil
	}
	location, err := time.LoadLocation(settings.Timezone)
	if err != nil {
		return err
	}
	local := now.In(location)
	if err := c.devices.Prune(ctx, local.AddDate(0, 0, -7).Format("2006-01-02")); err != nil {
		return err
	}
	var failures []error
	for index, clock := range settings.Times {
		scheduled, due, err := reminderDue(clock, now, local)
		if err != nil {
			return err
		}
		if !due {
			continue
		}
		slot := reminderSlot{index: index, now: now, local: local}
		failure, err := c.deliverSlot(ctx, slot, scheduled.Add(reminderWindow))
		if err != nil {
			return err
		}
		failures = append(failures, failure)
	}
	return errors.Join(failures...)
}

// deliverSlot returns failed sends separately from an error that must stop the run.
func (c *ChoreReminderService) deliverSlot(
	ctx context.Context,
	slot reminderSlot,
	expires time.Time,
) (failure, err error) {
	devices, err := c.devices.Devices(ctx)
	if err != nil {
		return nil, err
	}
	var failures []error
	for _, device := range devices {
		// Read again for each delivery so a retry sees completions from other devices.
		summary, err := c.summary(ctx, slot.local.Format("2006-01-02"))
		if err != nil {
			return nil, err
		}
		failure, err := c.deliver(ctx, device, summary, slot, expires)
		if err != nil {
			return nil, err
		}
		failures = append(failures, failure)
	}
	return errors.Join(failures...), nil
}

const reminderWindow = 5 * time.Minute

// reminderDue reports whether now falls in the window that opens at the clock time.
func reminderDue(clock string, now, local time.Time) (scheduled time.Time, due bool, err error) {
	parsed, err := time.Parse("15:04", clock)
	if err != nil {
		return time.Time{}, false, err
	}
	scheduled = time.Date(
		local.Year(),
		local.Month(),
		local.Day(),
		parsed.Hour(),
		parsed.Minute(),
		0,
		0,
		local.Location(),
	)
	// Skip wall-clock times that do not exist on the daylight saving change date.
	exists := scheduled.Format("15:04") == clock
	return scheduled, exists && !now.Before(scheduled) && now.Before(scheduled.Add(reminderWindow)), nil
}

func (c *ChoreReminderService) deliver(
	ctx context.Context,
	device Device,
	summary ChoreReminderSummary,
	slot reminderSlot,
	expires time.Time,
) (failure, err error) {
	identifier, err := c.devices.Claim(ctx, device.ID, slot.local.Format("2006-01-02"), slot.index, slot.now)
	if err != nil || identifier == "" {
		return nil, err
	}
	var sendError error
	if summary.Count > 0 {
		sendError = c.sender.Send(ctx, device, summary, identifier, expires)
	}
	retry, invalidDevice := pushOutcome(sendError)
	if invalidDevice {
		failure = c.devices.Invalidate(ctx, device)
	}
	if sendError != nil {
		failure = errors.Join(failure, fmt.Errorf("reminder delivery %s: %w", identifier, sendError))
	}
	return failure, c.devices.Finish(ctx, identifier, retry)
}

func (c *ChoreReminderService) summary(ctx context.Context, today string) (ChoreReminderSummary, error) {
	chores, err := c.chores.ReminderChores(ctx)
	if err != nil {
		return ChoreReminderSummary{}, err
	}
	names, err := c.names(ctx)
	if err != nil {
		return ChoreReminderSummary{}, err
	}
	sort.SliceStable(chores, func(first, second int) bool {
		return chores[first].remindBefore(chores[second], today)
	})
	summary := ChoreReminderSummary{}
	for _, chore := range chores {
		if chore.Completed || !chore.dueBy(today) {
			continue
		}
		summary.Count++
		name := "Unassigned"
		if chore.AssignedToUserID != nil && names[*chore.AssignedToUserID] != "" {
			name = names[*chore.AssignedToUserID]
		}
		summary.Tasks = append(summary.Tasks, ChoreReminderTask{Assignee: name, Name: chore.Name})
	}
	return summary, nil
}

func (c *ChoreReminderService) names(ctx context.Context) (map[string]string, error) {
	names := map[string]string{}
	if c.users == nil {
		return names, nil
	}
	people, err := c.users.ReminderPeople(ctx)
	if err != nil {
		return nil, err
	}
	for _, person := range people {
		names[person.ID] = person.Name
	}
	return names, nil
}

// Chore due dates store calendar dates, rather than instants in the household timezone.
func (r ReminderChore) dueBy(today string) bool {
	return r.Overdue || r.DueDate == nil || r.DueDate.Format("2006-01-02") <= today
}

func (r ReminderChore) overdueOn(today string) bool {
	return r.Overdue || r.DueDate != nil && r.DueDate.Format("2006-01-02") < today
}

// remindBefore orders overdue chores first, then by due date, name and ID.
func (r ReminderChore) remindBefore(other ReminderChore, today string) bool {
	if r.overdueOn(today) != other.overdueOn(today) {
		return r.overdueOn(today)
	}
	if r.DueDate != nil && other.DueDate != nil && !r.DueDate.Equal(*other.DueDate) {
		return r.DueDate.Before(*other.DueDate)
	}
	if r.Name != other.Name {
		return r.Name < other.Name
	}
	return r.ID < other.ID
}

type ChoreReminderTask struct {
	Assignee string
	Name     string
}
type ChoreReminderSummary struct {
	Count int
	Tasks []ChoreReminderTask
}

func (c ChoreReminderSummary) Message() PushMessage {
	assignees := []string{}
	tasksByAssignee := map[string][]string{}
	for _, task := range c.Tasks {
		assignee := strings.Join(strings.Fields(task.Assignee), " ")
		if _, exists := tasksByAssignee[assignee]; !exists {
			assignees = append(assignees, assignee)
		}
		tasksByAssignee[assignee] = append(tasksByAssignee[assignee], strings.Join(strings.Fields(task.Name), " "))
	}
	parts := make([]string, 0, len(assignees))
	for _, assignee := range assignees {
		parts = append(parts, assignee+": "+strings.Join(tasksByAssignee[assignee], ", "))
	}
	body := strings.Join(parts, "\n")
	return PushMessage{Title: "Chore reminder", Body: body, URL: "familyhub://today", ThreadID: "chore-reminders"}
}
