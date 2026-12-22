package goals

import (
	"context"
	"slices"
	"time"

	domain "github.com/bensuskins/family-hub/internal/domain/goals"
)

type Query struct {
	ID              string
	IncludeArchived bool
	// EntriesFrom limits progress entries to periods ending on or after this day.
	EntriesFrom string
}

type Store interface {
	Transact(context.Context, func(Transaction) error) error
	// Preferences reports false when the person has not saved any.
	Preferences(context.Context, string) (domain.Preferences, bool, error)
	SavePreferences(context.Context, string, domain.Preferences) error
}

type Transaction interface {
	Find(context.Context, Query) ([]domain.Goal, error)
	Insert(context.Context, domain.Goal) error
	Update(context.Context, domain.Goal) error
	SavePeriod(context.Context, domain.Period) error
	Entry(context.Context, string) (domain.Entry, bool, error)
	InsertEntry(context.Context, domain.Entry) error
	DeleteEntry(context.Context, string) error
	QueueAssignment(context.Context, Assignment) error
}

// Assignment tells a person about a goal someone else gave them.
type Assignment struct {
	GoalID, UserID, AssignedByUserID string
	Expires                          time.Time
}

const assignmentLifetime = 24 * time.Hour

type Service struct {
	store Store
	// location must be resolved before a transaction starts: SQLite has one connection.
	location func(context.Context) (*time.Location, error)
	newID    func() string
	now      func() time.Time
}

func New(store Store, location func(context.Context) (*time.Location, error), newID func() string, now func() time.Time) *Service {
	return &Service{store: store, location: location, newID: newID, now: now}
}

// Clock is the moment and time zone a result was calculated for.
type Clock struct {
	Now      time.Time
	Location *time.Location
}

type Sharing string

const (
	Together Sharing = "together"
	Each     Sharing = "each"
)

type Draft struct {
	Goal       domain.Goal
	Sharing    Sharing
	StartsNext bool
}

type Edit struct {
	Title, Notes, Unit string
	Target, StartValue float64
	AssigneeIDs        []string
	Milestones         []domain.Milestone
	// Flower keeps its saved value when nil, because older apps leave it out.
	Flower *string
}

type Progress struct {
	EntryID, PeriodID, UserID, MilestoneID string
	Amount                                 float64
}

func (service *Service) transact(ctx context.Context, operation func(Transaction, Clock) error) (Clock, error) {
	location, err := service.location(ctx)
	if err != nil {
		return Clock{}, err
	}
	clock := Clock{Now: service.now(), Location: location}
	return clock, service.store.Transact(ctx, func(tx Transaction) error { return operation(tx, clock) })
}

func (service *Service) find(ctx context.Context, transaction Transaction, clock Clock, query Query) ([]domain.Goal, error) {
	query.EntriesFrom = openEntriesFrom(clock)
	goals, err := transaction.Find(ctx, query)
	if err != nil {
		return nil, err
	}
	for index, goal := range goals {
		advanced, changed := goal.Advance(clock.Now, clock.Location, service.newID)
		for _, period := range changed {
			if err := transaction.SavePeriod(ctx, period); err != nil {
				return nil, err
			}
		}
		goals[index] = advanced
	}
	return goals, nil
}

// openEntriesFrom covers every period that can still change. Older periods keep
// their stored result, so their entries are not needed.
func openEntriesFrom(clock Clock) string {
	return domain.FormatDay(clock.Now.In(clock.Location).AddDate(0, 0, -domain.GraceDays))
}

func (service *Service) findOne(ctx context.Context, tx Transaction, clock Clock, id string) (domain.Goal, error) {
	goals, err := service.find(ctx, tx, clock, Query{ID: id, IncludeArchived: true})
	if err != nil {
		return domain.Goal{}, err
	}
	if len(goals) == 0 {
		return domain.Goal{}, domain.ErrNotFound
	}
	return goals[0], nil
}

func (service *Service) List(ctx context.Context, includeArchived bool) (goals []domain.Goal, clock Clock, err error) {
	clock, err = service.transact(ctx, func(tx Transaction, clock Clock) error {
		goals, err = service.find(ctx, tx, clock, Query{IncludeArchived: includeArchived})
		return err
	})
	return goals, clock, err
}

func (service *Service) Get(ctx context.Context, id string) (goal domain.Goal, clock Clock, err error) {
	clock, err = service.transact(ctx, func(tx Transaction, clock Clock) error {
		goal, err = service.findOne(ctx, tx, clock, id)
		return err
	})
	return goal, clock, err
}

// Rollover closes finished periods and opens new ones. It is safe to repeat.
func (service *Service) Rollover(ctx context.Context) error {
	_, _, err := service.List(ctx, false)
	return err
}

// Create returns one goal, or one per person when progress is separate.
func (service *Service) Create(ctx context.Context, draft Draft, userID string) ([]domain.Goal, Clock, error) {
	goal, err := draft.Goal.Normalize()
	if err != nil {
		return nil, Clock{}, err
	}
	if draft.Sharing != Together && draft.Sharing != Each {
		return nil, Clock{}, domain.ErrInvalid
	}
	goal.CreatedByUserID, goal.Paused, goal.Archived = userID, false, false
	created := []domain.Goal{}
	clock, err := service.transact(ctx, func(transaction Transaction, clock Clock) error {
		day := clock.Now.In(clock.Location)
		if draft.StartsNext {
			_, day = domain.Bounds(goal.Cadence, day)
		}
		for _, assignees := range draft.Sharing.owners(goal.AssigneeIDs) {
			item := service.newGoal(goal, assignees, clock.Now, day)
			if err := service.insert(ctx, transaction, clock, item, userID); err != nil {
				return err
			}
			created = append(created, item)
		}
		return nil
	})
	if err != nil {
		return nil, clock, err
	}
	return created, clock, nil
}

// owners lists the people on each goal to create.
func (sharing Sharing) owners(assignees []string) [][]string {
	if sharing != Each {
		return [][]string{assignees}
	}
	owners := make([][]string, 0, len(assignees))
	for _, id := range assignees {
		owners = append(owners, []string{id})
	}
	return owners
}

func (service *Service) newGoal(template domain.Goal, assignees []string, now, day time.Time) domain.Goal {
	goal := template
	goal.ID, goal.AssigneeIDs, goal.CreatedAt = service.newID(), assignees, now
	goal.Milestones = slices.Clone(template.Milestones)
	for index := range goal.Milestones {
		goal.Milestones[index].ID = service.newID()
	}
	goal.Periods = []domain.Period{goal.NewPeriod(service.newID(), day)}
	return goal
}

func (service *Service) insert(ctx context.Context, transaction Transaction, clock Clock, goal domain.Goal, userID string) error {
	if err := transaction.Insert(ctx, goal); err != nil {
		return err
	}
	if err := transaction.SavePeriod(ctx, goal.Periods[0]); err != nil {
		return err
	}
	return service.queueAssignments(ctx, transaction, clock, goal, nil, userID)
}

// queueAssignments skips people who already had the goal or gave it to themselves.
func (service *Service) queueAssignments(ctx context.Context, tx Transaction, clock Clock, goal domain.Goal, previous []string, assignedBy string) error {
	for _, id := range goal.AssigneeIDs {
		if id == assignedBy || slices.Contains(previous, id) {
			continue
		}
		if err := tx.QueueAssignment(ctx, Assignment{GoalID: goal.ID, UserID: id, AssignedByUserID: assignedBy, Expires: clock.Now.Add(assignmentLifetime)}); err != nil {
			return err
		}
	}
	return nil
}

func (service *Service) change(ctx context.Context, identifier string, operation func(Transaction, Clock, domain.Goal) error) (goal domain.Goal, clock Clock, err error) {
	clock, err = service.transact(ctx, func(transaction Transaction, clock Clock) error {
		current, err := service.findOne(ctx, transaction, clock, identifier)
		if err != nil {
			return err
		}
		if current.Archived {
			return domain.ErrNotFound
		}
		if err := operation(transaction, clock, current); err != nil {
			return err
		}
		goal, err = service.findOne(ctx, transaction, clock, identifier)
		return err
	})
	return goal, clock, err
}

// Update edits the goal. A new target applies to the latest period only, so a
// period in its grace window keeps the target people were working towards.
// Removed milestones are the exception: an unfinished period cannot need them.
func (service *Service) Update(ctx context.Context, identifier string, edit Edit, userID string) (domain.Goal, Clock, error) {
	return service.change(ctx, identifier, func(transaction Transaction, clock Clock, goal domain.Goal) error {
		previous := goal.AssigneeIDs
		goal, err := service.applyEdit(goal, edit)
		if err != nil {
			return err
		}
		if err := transaction.Update(ctx, goal); err != nil {
			return err
		}
		if err := service.queueAssignments(ctx, transaction, clock, goal, previous, userID); err != nil {
			return err
		}
		// Read again because removing a milestone removes its progress.
		goals, err := transaction.Find(ctx, Query{ID: identifier, EntriesFrom: openEntriesFrom(clock)})
		if err != nil {
			return err
		}
		if len(goals) == 0 {
			return domain.ErrNotFound
		}
		return retarget(ctx, transaction, clock, goal, goals[0].Periods)
	})
}

// applyEdit keeps the identifiers of milestones the goal already had.
func (service *Service) applyEdit(goal domain.Goal, edit Edit) (domain.Goal, error) {
	known := map[string]bool{}
	for _, milestone := range goal.Milestones {
		known[milestone.ID] = true
	}
	goal.Title, goal.Notes, goal.Unit = edit.Title, edit.Notes, edit.Unit
	goal.Target, goal.StartValue = edit.Target, edit.StartValue
	goal.AssigneeIDs = edit.AssigneeIDs
	if edit.Flower != nil {
		goal.Flower = *edit.Flower
	}
	goal.Milestones = slices.Clone(edit.Milestones)
	goal, err := goal.Normalize()
	if err != nil {
		return goal, err
	}
	for index, milestone := range goal.Milestones {
		if known[milestone.ID] {
			delete(known, milestone.ID)
		} else {
			goal.Milestones[index].ID = service.newID()
		}
	}
	return goal, nil
}

func retarget(ctx context.Context, transaction Transaction, clock Clock, goal domain.Goal, periods []domain.Period) error {
	last := len(periods) - 1
	for _, period := range periods[:last] {
		if goal.Measure != domain.Milestones || period.State != domain.Active || period.Target <= goal.Target || !clock.Now.Before(period.ClosesAt(clock.Location)) {
			continue
		}
		period.Target = goal.Target
		if err := transaction.SavePeriod(ctx, period.Recalculate(goal.Measure, clock.Now)); err != nil {
			return err
		}
	}
	latest := periods[last]
	if !clock.Now.Before(latest.ClosesAt(clock.Location)) {
		return nil
	}
	latest.Target, latest.StartValue = goal.Target, goal.StartValue
	return transaction.SavePeriod(ctx, latest.Recalculate(goal.Measure, clock.Now))
}

func (service *Service) Archive(ctx context.Context, id string) error {
	_, _, err := service.change(ctx, id, func(tx Transaction, _ Clock, goal domain.Goal) error {
		goal.Archived = true
		return tx.Update(ctx, goal)
	})
	return err
}

// SetPaused pauses or resumes a repeating goal. A completed period stays completed.
func (service *Service) SetPaused(ctx context.Context, id string, paused bool) (domain.Goal, Clock, error) {
	return service.change(ctx, id, func(transaction Transaction, _ Clock, goal domain.Goal) error {
		if !goal.Repeating {
			return domain.ErrInvalid
		}
		if goal.Paused == paused {
			return nil
		}
		goal.Paused = paused
		if err := transaction.Update(ctx, goal); err != nil {
			return err
		}
		latest := goal.Periods[len(goal.Periods)-1]
		switch {
		case paused && latest.State == domain.Active:
			latest.State = domain.Paused
		case !paused && latest.State == domain.Paused:
			latest.State = domain.Active
		default:
			return nil
		}
		return transaction.SavePeriod(ctx, latest)
	})
}

// Log records progress. Repeating a request with the same identifier is a no-op.
func (service *Service) Log(ctx context.Context, goalID string, progress Progress) (domain.Goal, Clock, error) {
	return service.change(ctx, goalID, func(transaction Transaction, clock Clock, goal domain.Goal) error {
		index := slices.IndexFunc(goal.Periods, func(period domain.Period) bool { return period.ID == progress.PeriodID })
		if index < 0 {
			return domain.ErrClosed
		}
		period := goal.Periods[index]
		existing, found, err := transaction.Entry(ctx, progress.EntryID)
		if err != nil {
			return err
		}
		if found {
			if existing.PeriodID == period.ID && existing.UserID == progress.UserID {
				return nil
			}
			return domain.ErrConflict
		}
		entry, err := goal.NewEntry(period, domain.Entry{ID: progress.EntryID, UserID: progress.UserID, Amount: progress.Amount, MilestoneID: progress.MilestoneID}, clock.Now, clock.Location)
		if err != nil {
			return err
		}
		if err := transaction.InsertEntry(ctx, entry); err != nil {
			return err
		}
		period.Entries = append(slices.Clone(period.Entries), entry)
		return transaction.SavePeriod(ctx, period.Recalculate(goal.Measure, clock.Now))
	})
}

func (service *Service) Undo(ctx context.Context, goalID, entryID, userID string) (domain.Goal, Clock, error) {
	return service.change(ctx, goalID, func(transaction Transaction, clock Clock, goal domain.Goal) error {
		if !goal.AssignedTo(userID) {
			return domain.ErrNotAssignee
		}
		for _, period := range goal.Periods {
			index := slices.IndexFunc(period.Entries, func(entry domain.Entry) bool { return entry.ID == entryID })
			if index < 0 {
				continue
			}
			if period.State == domain.Paused || !period.Open(clock.Now, clock.Location) {
				return domain.ErrClosed
			}
			if err := transaction.DeleteEntry(ctx, entryID); err != nil {
				return err
			}
			period.Entries = slices.Delete(slices.Clone(period.Entries), index, index+1)
			return transaction.SavePeriod(ctx, period.Recalculate(goal.Measure, clock.Now))
		}
		return domain.ErrNotFound
	})
}

func (service *Service) Preferences(ctx context.Context, userID string) (domain.Preferences, error) {
	preferences, found, err := service.store.Preferences(ctx, userID)
	if err != nil {
		return domain.Preferences{}, err
	}
	if !found {
		return domain.DefaultPreferences(), nil
	}
	return preferences, nil
}

func (service *Service) SavePreferences(ctx context.Context, userID string, preferences domain.Preferences) error {
	if err := preferences.Validate(); err != nil {
		return err
	}
	return service.store.SavePreferences(ctx, userID, preferences)
}
