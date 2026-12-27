package bills

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeBill(t *testing.T) {
	valid := Bill{Name: "  Council tax ", Category: "housing", AmountPence: 18600, Period: Monthly, Due: 31}
	bill, err := valid.Normalize()
	if err != nil || bill.Name != "Council tax" {
		t.Fatalf("got %+v, %v", bill, err)
	}
	for name, change := range map[string]func(*Bill){
		"blank name":        func(bill *Bill) { bill.Name = "  " },
		"long name":         func(bill *Bill) { bill.Name = strings.Repeat("é", 101) },
		"unknown category":  func(bill *Bill) { bill.Category = "pets" },
		"no amount":         func(bill *Bill) { bill.AmountPence = 0 },
		"huge amount":       func(bill *Bill) { bill.AmountPence = maximumPence + 1 },
		"unknown period":    func(bill *Bill) { bill.Period = "weekly" },
		"day out of range":  func(bill *Bill) { bill.Due = 32 },
		"month over twelve": func(bill *Bill) { bill.Period = Yearly; bill.Due = 13 },
	} {
		t.Run(name, func(t *testing.T) {
			bill := valid
			change(&bill)
			if _, err := bill.Normalize(); !errors.Is(err, ErrInvalid) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestValidatePay(t *testing.T) {
	if err := (Person{Period: Yearly}).Validate(); err != nil {
		t.Fatalf("no pay: %v", err)
	}
	for _, person := range []Person{{PayPence: -1, Period: Monthly}, {PayPence: 1, Period: "weekly"}} {
		if err := person.Validate(); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%+v: got %v", person, err)
		}
	}
}

func TestCheckSplit(t *testing.T) {
	book := Book{People: []Person{{UserID: "ben"}, {UserID: "alex"}}}
	for _, test := range []struct {
		name   string
		split  Split
		shares map[string]int
		valid  bool
	}{
		{"equal", Equal, nil, true},
		{"income", ByIncome, nil, true},
		{"custom", Custom, map[string]int{"ben": 60, "alex": 40}, true},
		{"one pays all", Custom, map[string]int{"ben": 100, "alex": 0}, true},
		{"someone missing", Custom, map[string]int{"ben": 100}, false},
		{"stranger", Custom, map[string]int{"ben": 60, "sam": 40}, false},
		{"wrong total", Custom, map[string]int{"ben": 60, "alex": 30}, false},
		{"negative", Custom, map[string]int{"ben": 110, "alex": -10}, false},
		{"unknown", "half", nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := book.CheckSplit(test.split, test.shares); (err == nil) != test.valid {
				t.Fatalf("got %v", err)
			}
		})
	}
}
