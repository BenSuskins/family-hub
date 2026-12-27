package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/bensuskins/family-hub/internal/cleanup"

	billdomain "github.com/bensuskins/family-hub/internal/domain/bills"
)

const settingsKeyBillSplit = "bill_split"

type SQLiteBillRepository struct{ database *sql.DB }

func NewBillRepository(database *sql.DB) *SQLiteBillRepository {
	return &SQLiteBillRepository{database: database}
}

func (repository *SQLiteBillRepository) Book(ctx context.Context) (billdomain.Book, error) {
	book := billdomain.Book{Split: billdomain.Equal}
	err := withTransaction(ctx, repository.database, func(connection queryConnection) error {
		var err error
		if book.Bills, err = findBills(ctx, connection); err != nil {
			return err
		}
		if book.People, err = findBillPeople(ctx, connection); err != nil {
			return err
		}
		err = connection.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, settingsKeyBillSplit).Scan(&book.Split)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	return book, err
}

func findBills(ctx context.Context, connection queryConnection) ([]billdomain.Bill, error) {
	rows, err := connection.QueryContext(ctx, `SELECT id,name,category,amount_pence,period,due,COALESCE(user_id,'') FROM bills ORDER BY name COLLATE NOCASE,id`)
	if err != nil {
		return nil, err
	}
	defer cleanup.Close(rows)
	bills := []billdomain.Bill{}
	for rows.Next() {
		var bill billdomain.Bill
		if err := rows.Scan(&bill.ID, &bill.Name, &bill.Category, &bill.AmountPence, &bill.Period, &bill.Due, &bill.UserID); err != nil {
			return nil, err
		}
		bills = append(bills, bill)
	}
	return bills, rows.Err()
}

func findBillPeople(ctx context.Context, connection queryConnection) ([]billdomain.Person, error) {
	rows, err := connection.QueryContext(ctx, `SELECT user_id,pay_pence,period,share FROM bill_people ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer cleanup.Close(rows)
	people := []billdomain.Person{}
	for rows.Next() {
		var person billdomain.Person
		if err := rows.Scan(&person.UserID, &person.PayPence, &person.Period, &person.Share); err != nil {
			return nil, err
		}
		people = append(people, person)
	}
	return people, rows.Err()
}

func (repository *SQLiteBillRepository) InsertBill(ctx context.Context, bill billdomain.Bill) error {
	_, err := repository.database.ExecContext(ctx, `INSERT INTO bills (id,name,category,amount_pence,period,due,user_id) VALUES (?,?,?,?,?,?,NULLIF(?,''))`,
		bill.ID, bill.Name, bill.Category, bill.AmountPence, bill.Period, bill.Due, bill.UserID)
	return err
}

func (repository *SQLiteBillRepository) UpdateBill(ctx context.Context, bill billdomain.Bill) error {
	return changeOne(ctx, repository.database, billdomain.ErrNotFound, `UPDATE bills SET name=?,category=?,amount_pence=?,period=?,due=?,user_id=NULLIF(?,'') WHERE id=?`,
		bill.Name, bill.Category, bill.AmountPence, bill.Period, bill.Due, bill.UserID, bill.ID)
}

func (repository *SQLiteBillRepository) DeleteBill(ctx context.Context, id string) error {
	return changeOne(ctx, repository.database, billdomain.ErrNotFound, `DELETE FROM bills WHERE id=?`, id)
}

// SavePerson keeps the person's saved share when only their pay changes.
func (repository *SQLiteBillRepository) SavePerson(ctx context.Context, person billdomain.Person) error {
	return changeOne(ctx, repository.database, billdomain.ErrPerson, `INSERT INTO bill_people (user_id,pay_pence,period) SELECT id,?,? FROM users WHERE id=?
		ON CONFLICT(user_id) DO UPDATE SET pay_pence=excluded.pay_pence, period=excluded.period`, person.PayPence, person.Period, person.UserID)
}

func (repository *SQLiteBillRepository) RemovePerson(ctx context.Context, userID string) error {
	return withTransaction(ctx, repository.database, func(connection queryConnection) error {
		if err := changeOne(ctx, connection, billdomain.ErrPerson, `DELETE FROM bill_people WHERE user_id=?`, userID); err != nil {
			return err
		}
		if _, err := connection.ExecContext(ctx, `UPDATE bills SET user_id=NULL WHERE user_id=?`, userID); err != nil {
			return err
		}
		return saveBillSplit(ctx, connection, billdomain.Equal, nil)
	})
}

func (repository *SQLiteBillRepository) SaveSplit(ctx context.Context, split billdomain.Split, shares map[string]int) error {
	return withTransaction(ctx, repository.database, func(connection queryConnection) error {
		return saveBillSplit(ctx, connection, split, shares)
	})
}

func saveBillSplit(ctx context.Context, connection queryConnection, split billdomain.Split, shares map[string]int) error {
	if _, err := connection.ExecContext(ctx, `INSERT INTO settings (key,value) VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, settingsKeyBillSplit, split); err != nil {
		return err
	}
	if _, err := connection.ExecContext(ctx, `UPDATE bill_people SET share=0`); err != nil {
		return err
	}
	for userID, share := range shares {
		if err := changeOne(ctx, connection, billdomain.ErrPerson, `UPDATE bill_people SET share=? WHERE user_id=?`, share, userID); err != nil {
			return err
		}
	}
	return nil
}

// changeOne runs a statement that must change a row, and returns missing when it does not.
func changeOne(ctx context.Context, connection queryConnection, missing error, statement string, arguments ...any) error {
	result, err := connection.ExecContext(ctx, statement, arguments...)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return missing
	}
	return nil
}
