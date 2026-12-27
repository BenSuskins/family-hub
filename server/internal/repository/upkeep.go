package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/bensuskins/family-hub/internal/cleanup"
	upkeepdomain "github.com/bensuskins/family-hub/internal/domain/upkeep"
)

const settingsKeyUpkeepReminders = "upkeep_reminders"

type SQLiteUpkeepRepository struct{ database *sql.DB }

func NewUpkeepRepository(database *sql.DB) *SQLiteUpkeepRepository {
	return &SQLiteUpkeepRepository{database: database}
}

func (repository *SQLiteUpkeepRepository) Book(ctx context.Context) (upkeepdomain.Book, error) {
	var book upkeepdomain.Book
	err := withTransaction(ctx, repository.database, func(connection queryConnection) error {
		var err error
		if book.Jobs, err = findUpkeepJobs(ctx, connection); err != nil {
			return err
		}
		if book.History, err = findUpkeepHistory(ctx, connection); err != nil {
			return err
		}
		book.Reminders, err = findUpkeepReminders(ctx, connection)
		return err
	})
	return book, err
}

func findUpkeepJobs(ctx context.Context, connection queryConnection) ([]upkeepdomain.Job, error) {
	rows, err := connection.QueryContext(ctx, `SELECT id,name,due_date,repeat_months,cost_pence,contact FROM upkeep_jobs WHERE finished=0 ORDER BY due_date,name COLLATE NOCASE,id`)
	if err != nil {
		return nil, err
	}
	defer cleanup.Close(rows)
	jobs := []upkeepdomain.Job{}
	for rows.Next() {
		var job upkeepdomain.Job
		if err := rows.Scan(&job.ID, &job.Name, &job.Due, &job.RepeatMonths, &job.CostPence, &job.Contact); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func findUpkeepHistory(ctx context.Context, connection queryConnection) ([]upkeepdomain.Entry, error) {
	rows, err := connection.QueryContext(ctx, `SELECT id,COALESCE(job_id,''),name,done_on,cost_pence FROM upkeep_history ORDER BY done_on DESC,sequence DESC`)
	if err != nil {
		return nil, err
	}
	defer cleanup.Close(rows)
	history := []upkeepdomain.Entry{}
	for rows.Next() {
		var entry upkeepdomain.Entry
		if err := rows.Scan(&entry.ID, &entry.JobID, &entry.Name, &entry.DoneOn, &entry.CostPence); err != nil {
			return nil, err
		}
		history = append(history, entry)
	}
	return history, rows.Err()
}

func findUpkeepReminders(ctx context.Context, connection queryConnection) (upkeepdomain.Reminders, error) {
	reminders := upkeepdomain.DefaultReminders
	var saved string
	err := connection.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, settingsKeyUpkeepReminders).Scan(&saved)
	if errors.Is(err, sql.ErrNoRows) {
		return reminders, nil
	}
	if err != nil {
		return reminders, err
	}
	return reminders, json.Unmarshal([]byte(saved), &reminders)
}

func (repository *SQLiteUpkeepRepository) SaveReminders(ctx context.Context, reminders upkeepdomain.Reminders) error {
	saved, err := json.Marshal(reminders)
	if err != nil {
		return err
	}
	_, err = repository.database.ExecContext(ctx, `INSERT INTO settings (key,value) VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, settingsKeyUpkeepReminders, string(saved))
	return err
}

func (repository *SQLiteUpkeepRepository) InsertJob(ctx context.Context, job upkeepdomain.Job) error {
	_, err := repository.database.ExecContext(ctx, `INSERT INTO upkeep_jobs (id,name,due_date,repeat_months,cost_pence,contact) VALUES (?,?,?,?,?,?)`,
		job.ID, job.Name, job.Due, job.RepeatMonths, job.CostPence, job.Contact)
	return err
}

func (repository *SQLiteUpkeepRepository) UpdateJob(ctx context.Context, job upkeepdomain.Job) error {
	return changeOne(ctx, repository.database, upkeepdomain.ErrNotFound, `UPDATE upkeep_jobs SET name=?,due_date=?,repeat_months=?,cost_pence=?,contact=? WHERE id=? AND finished=0`,
		job.Name, job.Due, job.RepeatMonths, job.CostPence, job.Contact, job.ID)
}

func (repository *SQLiteUpkeepRepository) DeleteJob(ctx context.Context, id string) error {
	return changeOne(ctx, repository.database, upkeepdomain.ErrNotFound, `DELETE FROM upkeep_jobs WHERE id=?`, id)
}

func (repository *SQLiteUpkeepRepository) Complete(ctx context.Context, entry upkeepdomain.Entry) error {
	return withTransaction(ctx, repository.database, func(connection queryConnection) error {
		recorded, err := isUpkeepEntryRecorded(ctx, connection, entry)
		if err != nil || recorded {
			return err
		}
		job := upkeepdomain.Job{ID: entry.JobID}
		err = connection.QueryRowContext(ctx, `SELECT name,due_date,repeat_months FROM upkeep_jobs WHERE id=? AND finished=0`, entry.JobID).Scan(&job.Name, &job.Due, &job.RepeatMonths)
		if errors.Is(err, sql.ErrNoRows) {
			return upkeepdomain.ErrNotFound
		}
		if err != nil {
			return err
		}
		next, err := job.NextDue(entry.DoneOn)
		if err != nil {
			return err
		}
		if _, err := connection.ExecContext(ctx, `INSERT INTO upkeep_history (id,job_id,name,done_on,cost_pence,previous_due) VALUES (?,?,?,?,?,?)`,
			entry.ID, job.ID, job.Name, entry.DoneOn, entry.CostPence, job.Due); err != nil {
			return err
		}
		if next == "" {
			_, err = connection.ExecContext(ctx, `UPDATE upkeep_jobs SET finished=1 WHERE id=?`, job.ID)
		} else {
			_, err = connection.ExecContext(ctx, `UPDATE upkeep_jobs SET due_date=? WHERE id=?`, next, job.ID)
		}
		return err
	})
}

func isUpkeepEntryRecorded(ctx context.Context, connection queryConnection, entry upkeepdomain.Entry) (bool, error) {
	var jobID string
	err := connection.QueryRowContext(ctx, `SELECT COALESCE(job_id,'') FROM upkeep_history WHERE id=?`, entry.ID).Scan(&jobID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, err
	case jobID != entry.JobID:
		return false, upkeepdomain.ErrConflict
	default:
		return true, nil
	}
}

func (repository *SQLiteUpkeepRepository) Undo(ctx context.Context, entryID string) error {
	return withTransaction(ctx, repository.database, func(connection queryConnection) error {
		if _, err := connection.ExecContext(ctx, `UPDATE upkeep_jobs SET finished=0, due_date=latest.previous_due
			FROM (SELECT id,job_id,previous_due FROM upkeep_history WHERE job_id=(SELECT job_id FROM upkeep_history WHERE id=?) ORDER BY sequence DESC LIMIT 1) AS latest
			WHERE upkeep_jobs.id=latest.job_id AND latest.id=?`, entryID, entryID); err != nil {
			return err
		}
		return changeOne(ctx, connection, upkeepdomain.ErrNotFound, `DELETE FROM upkeep_history WHERE id=?`, entryID)
	})
}
