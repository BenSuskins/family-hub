// Package bills holds the rules for household bills and the pay that covers them.
package bills

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Period says how often an amount is paid.
type Period string

const (
	Monthly Period = "monthly"
	Yearly  Period = "yearly"
)

// Split says how people divide the bills they share.
type Split string

const (
	Equal    Split = "equal"
	ByIncome Split = "income"
	Custom   Split = "custom"
)

// Categories are the groups that a bill can belong to.
var Categories = []string{"housing", "energy", "communications", "insurance", "transport", "subscriptions", "other"}

const (
	maximumName  = 100
	maximumPence = 100_000_000
)

var (
	ErrNotFound = errors.New("bill not found")
	ErrPerson   = errors.New("person not found")
	ErrInvalid  = errors.New("invalid bill")
)

// Bill is a regular payment. An empty UserID means the bill is shared.
type Bill struct {
	ID, Name, Category string
	AmountPence        int
	Period             Period
	// Due is the day of the month for a monthly bill, or the month for a yearly one. 0 means not set.
	Due    int
	UserID string
}

// Person is someone who pays the household's bills, with their take-home pay.
type Person struct {
	UserID   string
	PayPence int
	Period   Period
	// Share is a percentage. Only the custom split uses it.
	Share int
}

// Book is everything needed to work out a breakdown.
type Book struct {
	Bills  []Bill
	People []Person
	Split  Split
}

// Normalize trims and checks a bill.
func (bill Bill) Normalize() (Bill, error) {
	bill.Name = strings.TrimSpace(bill.Name)
	if bill.Name == "" || utf8.RuneCountInString(bill.Name) > maximumName {
		return Bill{}, fmt.Errorf("%w: name must have 1 to %d characters", ErrInvalid, maximumName)
	}
	if !slices.Contains(Categories, bill.Category) {
		return Bill{}, fmt.Errorf("%w: unknown category", ErrInvalid)
	}
	if bill.AmountPence <= 0 || bill.AmountPence > maximumPence {
		return Bill{}, fmt.Errorf("%w: amount must be between 1 and %d pence", ErrInvalid, maximumPence)
	}
	latest, err := bill.Period.latestDue()
	if err != nil {
		return Bill{}, err
	}
	if bill.Due < 0 || bill.Due > latest {
		return Bill{}, fmt.Errorf("%w: due must be between 0 and %d", ErrInvalid, latest)
	}
	return bill, nil
}

// Validate checks a person's pay. No pay is allowed.
func (person Person) Validate() error {
	if person.PayPence < 0 || person.PayPence > maximumPence {
		return fmt.Errorf("%w: pay must be between 0 and %d pence", ErrInvalid, maximumPence)
	}
	_, err := person.Period.latestDue()
	return err
}

func (period Period) latestDue() (int, error) {
	switch period {
	case Monthly:
		return 31, nil
	case Yearly:
		return 12, nil
	default:
		return 0, fmt.Errorf("%w: period must be monthly or yearly", ErrInvalid)
	}
}

// HasPerson reports whether someone pays the household's bills.
func (book Book) HasPerson(userID string) bool {
	return slices.ContainsFunc(book.People, func(person Person) bool { return person.UserID == userID })
}

// CheckSplit checks a split against the people in the book. Custom shares must name everyone and add up to 100.
func (book Book) CheckSplit(split Split, shares map[string]int) error {
	switch split {
	case Equal, ByIncome:
		return nil
	case Custom:
	default:
		return fmt.Errorf("%w: split must be equal, income or custom", ErrInvalid)
	}
	total := 0
	for userID, share := range shares {
		if share < 0 || !book.HasPerson(userID) {
			return fmt.Errorf("%w: shares must belong to people who pay the bills", ErrInvalid)
		}
		total += share
	}
	if len(shares) != len(book.People) || total != 100 {
		return fmt.Errorf("%w: shares must cover everyone and add up to 100", ErrInvalid)
	}
	return nil
}
