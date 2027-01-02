package chores

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	choredomain "github.com/bensuskins/family-hub/internal/domain/chores"
)

var ErrAlreadyComplete = choredomain.ErrAlreadyResolved

type Dependencies struct {
	Chores      Repository
	Assignments AssignmentRepository
	Users       UserRepository
	// Series is optional. Without it, each chore carries its own rule.
	Series          SeriesRepository
	ParseRecurrence func(string) (choredomain.RecurrenceConfig, error)
	NewID           func() string
	Now             func() time.Time
	Timezone        func(context.Context) (string, error)
}

type Service struct {
	choreRepo       Repository
	assignmentRepo  AssignmentRepository
	userRepo        UserRepository
	seriesRepo      SeriesRepository
	parseRecurrence func(string) (choredomain.RecurrenceConfig, error)
	newID           func() string
	now             func() time.Time
	timezone        func(context.Context) (string, error)
}

func New(dependencies Dependencies) *Service {
	return &Service{
		choreRepo:       dependencies.Chores,
		assignmentRepo:  dependencies.Assignments,
		userRepo:        dependencies.Users,
		seriesRepo:      dependencies.Series,
		parseRecurrence: dependencies.ParseRecurrence,
		newID:           dependencies.NewID,
		now:             dependencies.Now,
		timezone:        dependencies.Timezone,
	}
}

func (s *Service) AssignNextUser(ctx context.Context, chore Chore) (Chore, error) {
	return s.assignNextUser(ctx, chore, chore.AssignedToUserID)
}

func (s *Service) assignNextUser(ctx context.Context, chore Chore, lastAssignedUserID *string) (Chore, error) {
	series := s.loadSeries(ctx, chore.SeriesID)

	candidates, err := s.findCandidates(ctx, chore.ID, series)
	if err != nil {
		return chore, err
	}

	if len(candidates) == 0 {
		return chore, errors.New("no users available for assignment")
	}

	// The series' cursor keeps the rotation going across every occurrence.
	if series != nil {
		lastAssignedUserID = series.RotationCursorUserID
	}

	chosenIndex := choredomain.RotationStart(candidates, lastAssignedUserID, chore.LastAssignedIndex)

	assigneeID := candidates[chosenIndex]

	if chore.AssignedToUserID != nil {
		if err := s.assignmentRepo.MarkReassigned(ctx, chore.ID); err != nil {
			return chore, fmt.Errorf("marking old assignment: %w", err)
		}
	}

	chore.AssignedToUserID = &assigneeID
	chore.LastAssignedIndex = chosenIndex

	_, err = s.assignmentRepo.Create(ctx, Assignment{
		ChoreID: chore.ID,
		UserID:  assigneeID,
		Status:  AssignmentStatusAssigned,
	})
	if err != nil {
		return chore, fmt.Errorf("creating assignment: %w", err)
	}

	if err := s.choreRepo.Update(ctx, chore); err != nil {
		return chore, fmt.Errorf("updating chore assignment: %w", err)
	}

	if series != nil {
		if err := s.seriesRepo.SetRotationCursor(ctx, series.ID, assigneeID); err != nil {
			return chore, fmt.Errorf("updating rotation cursor: %w", err)
		}
	}

	return chore, nil
}

func (s *Service) Complete(ctx context.Context, choreID, userID string) error {
	return s.resolve(ctx, choreID, userID, choredomain.StatusCompleted)
}

func (s *Service) Skip(ctx context.Context, choreID, userID string) error {
	return s.resolve(ctx, choreID, userID, choredomain.StatusSkipped)
}

func (s *Service) householdNow(ctx context.Context) (time.Time, error) {
	timezone, err := s.timezone(ctx)
	if err != nil {
		return time.Time{}, err
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return time.Time{}, err
	}
	return s.now().In(location), nil
}

func (s *Service) resolve(ctx context.Context, choreID, userID string, status choredomain.Status) error {
	now, err := s.householdNow(ctx)
	if err != nil {
		return err
	}
	return s.choreRepo.Transact(
		ctx,
		func(chores Repository, assignments AssignmentRepository, users UserRepository, definitions SeriesRepository) error {
			scoped := *s
			scoped.choreRepo = chores
			scoped.assignmentRepo = assignments
			scoped.userRepo = users
			scoped.seriesRepo = definitions
			task, err := chores.FindByID(ctx, choreID)
			if err != nil {
				return err
			}
			resolved, err := resolution(task.Status, userID, status, now)
			if err != nil {
				return err
			}
			definition, err := scoped.activeDefinition(ctx, task.SeriesID)
			if err != nil {
				return err
			}
			if err := scoped.recordResolution(ctx, &task, resolved, now); err != nil {
				return err
			}
			return scoped.createNextOccurrence(ctx, task, definition, now)
		},
	)
}

func resolution(
	current choredomain.Status,
	userID string,
	status choredomain.Status,
	now time.Time,
) (choredomain.Resolution, error) {
	state := choredomain.Restore(current)
	if status == choredomain.StatusCompleted {
		return state.Complete(userID, now)
	}
	return state.Skip(userID, now)
}

// activeDefinition returns nil when the chore has no series definition, and
// fails when the series has been deleted.
func (s *Service) activeDefinition(ctx context.Context, seriesID *string) (*Series, error) {
	if seriesID == nil {
		return nil, nil
	}
	definition, err := s.seriesRepo.FindByID(ctx, *seriesID)
	if err != nil {
		return nil, err
	}
	if definition != nil && definition.DeletedAt != nil {
		return nil, ErrAlreadyComplete
	}
	return definition, nil
}

func (s *Service) recordResolution(
	ctx context.Context,
	task *Chore,
	resolved choredomain.Resolution,
	now time.Time,
) error {
	resolvedAt, userID := resolved.ResolvedAt(), resolved.UserID()
	completed := resolved.Status() == choredomain.StatusCompleted
	task.Status = resolved.Status()
	task.ResolvedAt = &resolvedAt
	task.ResolvedByUserID = &userID
	if completed {
		task.CompletedAt = &now
		task.CompletedByUserID = &userID
	}
	if err := s.choreRepo.Update(ctx, *task); err != nil {
		return err
	}
	if err := s.assignmentRepo.MarkReassigned(ctx, task.ID); err != nil {
		return err
	}
	if !completed {
		return nil
	}
	_, err := s.assignmentRepo.Create(
		ctx,
		Assignment{ChoreID: task.ID, UserID: userID, Status: AssignmentStatusCompleted, CompletedAt: &now},
	)
	return err
}

func (s *Service) createNextOccurrence(ctx context.Context, task Chore, definition *Series, now time.Time) error {
	rule := applySeriesRule(task, definition)
	if definition != nil {
		rule.Name = definition.Name
		rule.Description = definition.Description
	}
	next, err := s.nextTaskDate(rule, now)
	if err != nil {
		return err
	}
	if next == nil || pastRecurrenceEnd(rule, *next) {
		return nil
	}
	if err := s.ensureSeriesID(ctx, &rule); err != nil {
		return err
	}
	remaining, err := s.remainingOccurrences(ctx, rule)
	if err != nil {
		return err
	}
	if remaining <= 0 {
		return nil
	}
	if definition != nil && task.AssignedToUserID != nil {
		if err := s.seriesRepo.SetRotationCursor(ctx, definition.ID, *task.AssignedToUserID); err != nil {
			return err
		}
	}
	created, err := s.choreRepo.Create(ctx, newChoreFromTemplate(rule, next, task.LastAssignedIndex))
	if err != nil {
		return err
	}
	if definition == nil {
		if err := s.copyEligibleAssignees(ctx, task.ID, created.ID); err != nil {
			return err
		}
	}
	_, err = s.assignNextUser(ctx, created, task.AssignedToUserID)
	return err
}

func (s *Service) nextTaskDate(task Chore, now time.Time) (*time.Time, error) {
	if task.RecurrenceType == choredomain.RecurrenceNone || task.RecurrenceType == "" {
		return nil, nil
	}
	config, err := s.parseRecurrence(task.RecurrenceValue)
	if err != nil {
		return nil, err
	}
	if task.RecurOnComplete {
		next := choredomain.AdvanceToNextOccurrence(now, task.RecurrenceType, config)
		return &next, nil
	}
	if task.DueDate == nil {
		task.DueDate = &now
	}
	date := *task.DueDate
	date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, now.Location())
	for iteration := 0; iteration < 36600; iteration++ {
		next := choredomain.AdvanceToNextOccurrence(date, task.RecurrenceType, config)
		if !next.After(date) {
			return nil, errors.New("recurrence does not advance")
		}
		date = next
		if date.Format("2006-01-02") > now.Format("2006-01-02") {
			return &date, nil
		}
	}
	return nil, errors.New("recurrence exceeds date limit")
}

// loadSeries returns nil when the chore has no series definition.
func (s *Service) loadSeries(ctx context.Context, seriesID *string) *Series {
	if s.seriesRepo == nil || seriesID == nil {
		return nil
	}
	series, err := s.seriesRepo.FindByID(ctx, *seriesID)
	if err != nil {
		slog.ErrorContext(ctx, "loading chore series", "series_id", *seriesID, "error", err)
		return nil
	}
	return series
}

// applySeriesRule returns the chore with its series' rule, end and timing.
// Historical task names and owners remain unchanged.
func applySeriesRule(chore Chore, series *Series) Chore {
	if series == nil {
		return chore
	}
	chore.RecurrenceType = series.RecurrenceType
	chore.RecurrenceValue = series.RecurrenceValue
	chore.RecurOnComplete = series.RecurOnComplete
	chore.RecurrenceUntil = series.RecurrenceUntil
	chore.RecurrenceCount = series.RecurrenceCount
	chore.DueTime = series.DueTime
	chore.CategoryID = series.CategoryID
	return chore
}

// findCandidates lists who can be assigned. The series' pool wins over the
// chore's own, so that an edit applies to every occurrence.
func (s *Service) findCandidates(ctx context.Context, choreID string, series *Series) ([]string, error) {
	var eligibleIDs []string
	if series != nil {
		eligibleIDs = series.EligibleAssignees
	} else {
		ids, err := s.choreRepo.EligibleAssignees(ctx, choreID)
		if err != nil {
			return nil, fmt.Errorf("getting eligible assignees: %w", err)
		}
		eligibleIDs = ids
	}

	allUsers, err := s.userRepo.FindCandidateIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("finding users: %w", err)
	}

	var candidates []string
	if len(eligibleIDs) == 0 {
		candidates = slices.Clone(allUsers)
	} else {
		eligibleSet := make(map[string]bool, len(eligibleIDs))
		for _, id := range eligibleIDs {
			eligibleSet[id] = true
		}

		for _, userID := range allUsers {
			if eligibleSet[userID] {
				candidates = append(candidates, userID)
			}
		}
	}

	// Rotation must be independent of query plan and display name.
	slices.Sort(candidates)
	return candidates, nil
}

func (s *Service) copyEligibleAssignees(ctx context.Context, sourceChoreID, targetChoreID string) error {
	eligibleIDs, err := s.choreRepo.EligibleAssignees(ctx, sourceChoreID)
	if err != nil {
		return fmt.Errorf("getting eligible assignees for recurrence: %w", err)
	}
	if len(eligibleIDs) > 0 {
		if err := s.choreRepo.SetEligibleAssignees(ctx, targetChoreID, eligibleIDs); err != nil {
			return fmt.Errorf("copying eligible assignees: %w", err)
		}
	}
	return nil
}

func (s *Service) ensureSeriesID(ctx context.Context, chore *Chore) error {
	if chore.SeriesID != nil {
		// A series row must exist before chores.series_id can reference it (FK).
		return s.ensureSeriesRow(ctx, *chore)
	}
	chore.SeriesID = &chore.ID
	if err := s.ensureSeriesRow(ctx, *chore); err != nil {
		return err
	}
	return s.choreRepo.Update(ctx, *chore)
}

// ensureSeriesRow creates the chore's series definition when it does not exist.
func (s *Service) ensureSeriesRow(ctx context.Context, chore Chore) error {
	if s.seriesRepo == nil || chore.SeriesID == nil {
		return nil
	}
	existing, err := s.seriesRepo.FindByID(ctx, *chore.SeriesID)
	if err != nil {
		return fmt.Errorf("checking series row: %w", err)
	}
	if existing != nil {
		return nil
	}
	definition := definitionFor(chore)
	definition.RotationCursorUserID = chore.AssignedToUserID
	_, err = s.seriesRepo.Create(ctx, definition)
	if err != nil {
		return fmt.Errorf("creating series row: %w", err)
	}
	return nil
}

// definitionFor copies the repeating parts of a chore, which must have a series ID.
func definitionFor(chore Chore) Series {
	return Series{
		ID:              *chore.SeriesID,
		Name:            chore.Name,
		Description:     chore.Description,
		CreatedByUserID: chore.CreatedByUserID,
		CategoryID:      chore.CategoryID,
		DueTime:         chore.DueTime,
		RecurrenceType:  chore.RecurrenceType,
		RecurrenceValue: chore.RecurrenceValue,
		RecurOnComplete: chore.RecurOnComplete,
		RecurrenceUntil: chore.RecurrenceUntil,
		RecurrenceCount: chore.RecurrenceCount,
	}
}

func newChoreFromTemplate(template Chore, dueDate *time.Time, lastAssignedIndex int) Chore {
	return Chore{
		Name:              template.Name,
		Description:       template.Description,
		CreatedByUserID:   template.CreatedByUserID,
		CategoryID:        template.CategoryID,
		SeriesID:          template.SeriesID,
		LastAssignedIndex: lastAssignedIndex,
		DueDate:           dueDate,
		DueTime:           template.DueTime,
		RecurrenceType:    template.RecurrenceType,
		RecurrenceValue:   template.RecurrenceValue,
		RecurOnComplete:   template.RecurOnComplete,
		RecurrenceUntil:   template.RecurrenceUntil,
		RecurrenceCount:   template.RecurrenceCount,
		Status:            choredomain.StatusPending,
	}
}

func (s *Service) SyncSeriesDefinition(ctx context.Context, chore Chore, eligibleIDs []string) error {
	if s.seriesRepo == nil || chore.SeriesID == nil {
		return nil
	}
	seriesID := *chore.SeriesID

	existing, err := s.seriesRepo.FindByID(ctx, seriesID)
	if err != nil {
		return fmt.Errorf("loading series for sync: %w", err)
	}

	if err := s.saveDefinition(ctx, definitionFor(chore), existing, chore.AssignedToUserID); err != nil {
		return err
	}

	if err := s.seriesRepo.SetEligibleAssignees(ctx, seriesID, eligibleIDs); err != nil {
		return fmt.Errorf("setting series eligible assignees: %w", err)
	}
	return nil
}

func (s *Service) saveDefinition(ctx context.Context, definition Series, existing *Series, owner *string) error {
	if existing == nil {
		definition.RotationCursorUserID = owner
		if _, err := s.seriesRepo.Create(ctx, definition); err != nil {
			return fmt.Errorf("creating series definition: %w", err)
		}
		return nil
	}
	definition.CreatedAt = existing.CreatedAt
	definition.RotationCursorUserID = existing.RotationCursorUserID
	definition.DeletedAt = existing.DeletedAt
	if err := s.seriesRepo.Update(ctx, definition); err != nil {
		return fmt.Errorf("updating series definition: %w", err)
	}
	return nil
}

// Retain the series definition for the audit trail.
func (s *Service) DeleteSeriesDefinition(ctx context.Context, seriesID string) error {
	if s.seriesRepo == nil {
		return nil
	}
	return s.seriesRepo.MarkDeleted(ctx, seriesID)
}

func (s *Service) UpdateOverdue(ctx context.Context) error {
	overdueChores, err := s.choreRepo.FindOverdue(ctx, s.now())
	if err != nil {
		return fmt.Errorf("finding overdue chores: %w", err)
	}

	for _, chore := range overdueChores {
		// FindOverdue also returns chores that are already marked.
		if chore.Status == choredomain.StatusOverdue {
			continue
		}
		if err := s.choreRepo.MarkOverdue(ctx, chore.ID); err != nil {
			return fmt.Errorf("updating overdue chore %s: %w", chore.ID, err)
		}
	}

	return nil
}

func (s *Service) Create(ctx context.Context, task Chore, eligible []string) (Chore, error) {
	var created Chore
	err := s.choreRepo.Transact(
		ctx,
		func(chores Repository, assignments AssignmentRepository, users UserRepository, definitions SeriesRepository) error {
			scoped := *s
			scoped.choreRepo = chores
			scoped.assignmentRepo = assignments
			scoped.userRepo = users
			scoped.seriesRepo = definitions
			identifier := s.newID()
			task.ID = identifier
			task.SeriesID = &identifier
			task.LastAssignedIndex = -1
			if err := scoped.SyncSeriesDefinition(ctx, task, eligible); err != nil {
				return err
			}
			var err error
			created, err = chores.Create(ctx, task)
			if err != nil {
				return err
			}
			created, err = scoped.AssignNextUser(ctx, created)
			return err
		},
	)
	return created, err
}

func (s *Service) UpdateDefinition(ctx context.Context, task Chore, eligible []string) error {
	return s.choreRepo.Transact(
		ctx,
		func(chores Repository, assignments AssignmentRepository, users UserRepository, definitions SeriesRepository) error {
			scoped := *s
			scoped.choreRepo = chores
			scoped.seriesRepo = definitions
			if err := scoped.SyncSeriesDefinition(ctx, task, eligible); err != nil {
				return err
			}
			current, err := chores.FindAll(
				ctx,
				Filter{
					SeriesID: task.SeriesID,
					Statuses: []choredomain.Status{choredomain.StatusPending, choredomain.StatusOverdue},
				},
			)
			if err != nil {
				return err
			}
			for _, item := range current {
				item.Name = task.Name
				item.Description = task.Description
				item.CategoryID = task.CategoryID
				item.DueTime = task.DueTime
				if err := chores.Update(ctx, item); err != nil {
					return err
				}
			}
			return nil
		},
	)
}
