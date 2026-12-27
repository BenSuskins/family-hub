package contracttests

import (
	"context"
	"errors"
	"fmt"
	"testing"

	app "github.com/bensuskins/family-hub/internal/application/bills"
	userapp "github.com/bensuskins/family-hub/internal/application/users"
	domain "github.com/bensuskins/family-hub/internal/domain/bills"
	"github.com/bensuskins/family-hub/internal/repository"
	"github.com/bensuskins/family-hub/internal/testutil"
)

type billFixture struct {
	service   *app.Service
	ben, alex string
}

func newBillFixture(t *testing.T) *billFixture {
	t.Helper()
	database := testutil.NewTestDatabase(t)
	fixture := &billFixture{}
	for name, id := range map[string]*string{"ben": &fixture.ben, "alex": &fixture.alex} {
		user, err := repository.NewUserRepository(database).Create(context.Background(), userapp.User{OIDCSubject: name, Email: name + "@example.com", Name: name, Role: userapp.RoleMember})
		if err != nil {
			t.Fatal(err)
		}
		*id = user.ID
	}
	next := 0
	fixture.service = app.New(repository.NewBillRepository(database), func() string { next++; return fmt.Sprint("bill", next) })
	return fixture
}

func (fixture *billFixture) book(t *testing.T) domain.Book {
	t.Helper()
	book, err := fixture.service.Book(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return book
}

func (fixture *billFixture) addPeople(t *testing.T) {
	t.Helper()
	for _, person := range []domain.Person{{UserID: fixture.ben, PayPence: 265000, Period: domain.Monthly}, {UserID: fixture.alex, PayPence: 2820000, Period: domain.Yearly}} {
		if err := fixture.service.SavePay(context.Background(), person); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBillsStartEmptyWithAnEqualSplit(t *testing.T) {
	book := newBillFixture(t).book(t)
	if len(book.Bills) != 0 || len(book.People) != 0 || book.Split != domain.Equal {
		t.Fatalf("got %+v", book)
	}
}

func TestBillLifecycle(t *testing.T) {
	fixture, ctx := newBillFixture(t), context.Background()
	fixture.addPeople(t)
	shared, err := fixture.service.Create(ctx, domain.Bill{Name: " Water ", Category: "energy", AmountPence: 3800, Period: domain.Monthly, Due: 20})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.service.Create(ctx, domain.Bill{Name: "car insurance", Category: "insurance", AmountPence: 46800, Period: domain.Yearly, Due: 3, UserID: fixture.ben}); err != nil {
		t.Fatal(err)
	}
	shared.AmountPence, shared.UserID = 4000, fixture.alex
	if _, err := fixture.service.Update(ctx, shared); err != nil {
		t.Fatal(err)
	}
	bills := fixture.book(t).Bills
	if len(bills) != 2 || bills[0].UserID != fixture.ben || bills[1] != shared || shared.Name != "Water" {
		t.Fatalf("got %+v", bills)
	}
	if err := fixture.service.Delete(ctx, shared.ID); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.Delete(ctx, shared.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if _, err := fixture.service.Update(ctx, shared); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("update after delete: %v", err)
	}
}

func TestBillsBelongOnlyToPeopleWhoPay(t *testing.T) {
	fixture, ctx := newBillFixture(t), context.Background()
	if _, err := fixture.service.Create(ctx, domain.Bill{Name: "Phone", Category: "communications", AmountPence: 1400, Period: domain.Monthly, UserID: fixture.ben}); !errors.Is(err, domain.ErrPerson) {
		t.Fatalf("got %v", err)
	}
	if err := fixture.service.SavePay(ctx, domain.Person{UserID: "missing", Period: domain.Monthly}); !errors.Is(err, domain.ErrPerson) {
		t.Fatalf("got %v", err)
	}
}

func TestChangingPayKeepsTheCustomShare(t *testing.T) {
	fixture, ctx := newBillFixture(t), context.Background()
	fixture.addPeople(t)
	if err := fixture.service.SaveSplit(ctx, domain.Custom, map[string]int{fixture.ben: 60, fixture.alex: 40}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.SavePay(ctx, domain.Person{UserID: fixture.ben, PayPence: 300000, Period: domain.Monthly}); err != nil {
		t.Fatal(err)
	}
	book := fixture.book(t)
	if book.Split != domain.Custom || book.People[0].Share != 60 || book.People[0].PayPence != 300000 || book.People[1].Share != 40 {
		t.Fatalf("got %+v", book)
	}
}

func TestRemovingSomeoneSharesTheirBillsEqually(t *testing.T) {
	fixture, ctx := newBillFixture(t), context.Background()
	fixture.addPeople(t)
	if _, err := fixture.service.Create(ctx, domain.Bill{Name: "Phone", Category: "communications", AmountPence: 1400, Period: domain.Monthly, UserID: fixture.alex}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.SaveSplit(ctx, domain.Custom, map[string]int{fixture.ben: 60, fixture.alex: 40}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.RemovePerson(ctx, fixture.alex); err != nil {
		t.Fatal(err)
	}
	book := fixture.book(t)
	if len(book.People) != 1 || book.People[0].Share != 0 || book.Split != domain.Equal || book.Bills[0].UserID != "" {
		t.Fatalf("got %+v", book)
	}
	if err := fixture.service.RemovePerson(ctx, fixture.alex); !errors.Is(err, domain.ErrPerson) {
		t.Fatalf("second removal: %v", err)
	}
}
