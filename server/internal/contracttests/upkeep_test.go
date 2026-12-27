package contracttests

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	app "github.com/bensuskins/family-hub/internal/application/upkeep"
	domain "github.com/bensuskins/family-hub/internal/domain/upkeep"
	"github.com/bensuskins/family-hub/internal/testutil"
)

func newUpkeepService(t *testing.T) *app.Service {
	t.Helper()
	location, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	next := 0
	return app.New(sqlite.NewUpkeepRepository(testutil.NewTestDatabase(t)),
		func(context.Context) (*time.Location, error) { return location, nil },
		func() string { next++; return fmt.Sprint("job", next) },
		// Already 1 July in London.
		func() time.Time { return time.Date(2026, 6, 30, 23, 30, 0, 0, time.UTC) })
}

func upkeepBook(t *testing.T, service *app.Service) domain.Book {
	t.Helper()
	book, err := service.Book(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return book
}

func addUpkeepJob(t *testing.T, service *app.Service, job domain.Job) domain.Job {
	t.Helper()
	created, err := service.Create(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func mustComplete(t *testing.T, service *app.Service, entry domain.Entry) {
	t.Helper()
	if err := service.Complete(context.Background(), entry); err != nil {
		t.Fatal(err)
	}
}

func TestCompletingUpkeepMovesItOnOnce(t *testing.T) {
	service, ctx := newUpkeepService(t), context.Background()
	job := addUpkeepJob(t, service, domain.Job{Name: "Boiler service", Due: "2026-06-20", RepeatMonths: 12, CostPence: 9500})
	entry := domain.Entry{ID: "first", JobID: job.ID, DoneOn: "2026-07-01", CostPence: 9000}
	for range 2 {
		mustComplete(t, service, entry)
	}
	book := upkeepBook(t, service)
	if len(book.History) != 1 || book.History[0].Name != "Boiler service" || book.History[0].CostPence != 9000 || book.Jobs[0].Due != "2027-07-01" || book.Jobs[0].CostPence != 9500 {
		t.Fatalf("got %+v", book)
	}
	other := addUpkeepJob(t, service, domain.Job{Name: "Car MOT", Due: "2026-08-01"})
	if err := service.Complete(ctx, domain.Entry{ID: "first", JobID: other.ID, DoneOn: "2026-07-01"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("reused ID: %v", err)
	}
	if err := service.Complete(ctx, domain.Entry{ID: "future", JobID: job.ID, DoneOn: "2026-07-02"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("future: %v", err)
	}
	if err := service.Complete(ctx, domain.Entry{ID: "missing", JobID: "missing", DoneOn: "2026-07-01"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

func TestUndoingUpkeep(t *testing.T) {
	service, ctx := newUpkeepService(t), context.Background()
	job := addUpkeepJob(t, service, domain.Job{Name: "Test smoke alarms", Due: "2026-01-01", RepeatMonths: 6})
	mustComplete(t, service, domain.Entry{ID: "older", JobID: job.ID, DoneOn: "2026-01-02"})
	mustComplete(t, service, domain.Entry{ID: "newer", JobID: job.ID, DoneOn: "2026-06-30"})

	if err := service.Undo(ctx, "older"); err != nil {
		t.Fatal(err)
	}
	if due := upkeepBook(t, service).Jobs[0].Due; due != "2026-12-30" {
		t.Fatalf("removing an older entry changed the due date to %s", due)
	}
	if err := service.Undo(ctx, "newer"); err != nil {
		t.Fatal(err)
	}
	book := upkeepBook(t, service)
	if len(book.History) != 0 || book.Jobs[0].Due != "2026-07-02" {
		t.Fatalf("got %+v", book)
	}
	if err := service.Undo(ctx, "newer"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("second undo: %v", err)
	}
}

func TestOneOffUpkeepFinishesAndCanReturn(t *testing.T) {
	service, ctx := newUpkeepService(t), context.Background()
	job := addUpkeepJob(t, service, domain.Job{Name: "Fridge warranty", Due: "2026-07-10"})
	mustComplete(t, service, domain.Entry{ID: "done", JobID: job.ID, DoneOn: "2026-07-01"})
	if jobs := upkeepBook(t, service).Jobs; len(jobs) != 0 {
		t.Fatalf("got %+v", jobs)
	}
	if err := service.Undo(ctx, "done"); err != nil {
		t.Fatal(err)
	}
	if jobs := upkeepBook(t, service).Jobs; len(jobs) != 1 || jobs[0].Due != "2026-07-10" {
		t.Fatalf("got %+v", jobs)
	}
}

func TestDeletingUpkeepKeepsItsHistory(t *testing.T) {
	service, ctx := newUpkeepService(t), context.Background()
	job := addUpkeepJob(t, service, domain.Job{Name: "Chimney sweep", Due: "2026-07-01", RepeatMonths: 12})
	mustComplete(t, service, domain.Entry{ID: "done", JobID: job.ID, DoneOn: "2026-07-01", CostPence: 6000})
	if err := service.Delete(ctx, job.ID); err != nil {
		t.Fatal(err)
	}
	book := upkeepBook(t, service)
	if len(book.Jobs) != 0 || len(book.History) != 1 || book.History[0].JobID != "" {
		t.Fatalf("got %+v", book)
	}
	if err := service.Undo(ctx, "done"); err != nil {
		t.Fatal(err)
	}
}

func TestUpkeepReminderChoice(t *testing.T) {
	service, ctx := newUpkeepService(t), context.Background()
	if reminders := upkeepBook(t, service).Reminders; reminders != domain.DefaultReminders {
		t.Fatalf("got %+v", reminders)
	}
	if err := service.SaveReminders(ctx, domain.Reminders{LeadDays: 30}); err != nil {
		t.Fatal(err)
	}
	if reminders := upkeepBook(t, service).Reminders; reminders.Enabled || reminders.LeadDays != 30 {
		t.Fatalf("got %+v", reminders)
	}
	if err := service.SaveReminders(ctx, domain.Reminders{LeadDays: 3}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("got %v", err)
	}
}
