package ledger

import (
	"errors"
	"testing"
	"time"
)

func TestPointInTimeOwners(t *testing.T) {
	l, _ := historySetup(t)
	asOf := func(fund string, at time.Time) func() ([]Holding, error) {
		return func() ([]Holding, error) { return l.OwnersAsOf(fund, at) }
	}
	asOfEntry := func(fund string, entryID int) func() ([]Holding, error) {
		return func() ([]Holding, error) { return l.OwnersAsOfEntry(fund, entryID) }
	}

	tests := []struct {
		name    string
		query   func() ([]Holding, error)
		want    []Holding
		wantErr error
	}{
		{"as of 08:59", asOf("fund-1", clockAt(8, 59)), []Holding{{"fund-1", 100}}, nil},
		{"as of 09:00 is inclusive", asOf("fund-1", clockAt(9, 0)), []Holding{{"fund-1", 40}, {"inv-1", 60}}, nil},
		{"as of 10:30", asOf("fund-1", clockAt(10, 30)), []Holding{{"fund-1", 40}, {"inv-1", 40}, {"inv-2", 20}}, nil},
		{"as of 11:00", asOf("fund-1", clockAt(11, 0)), []Holding{{"fund-1", 40}, {"inv-1", 60}}, nil},
		{"as of entry 1", asOfEntry("fund-1", 1), []Holding{{"fund-1", 40}, {"inv-1", 60}}, nil},
		{"as of entry 2", asOfEntry("fund-1", 2), []Holding{{"fund-1", 40}, {"inv-1", 40}, {"inv-2", 20}}, nil},
		{"as of entry 3", asOfEntry("fund-1", 3), []Holding{{"fund-1", 40}, {"inv-1", 60}}, nil},
		{"as of another fund's entry", asOfEntry("fund-1", 4), nil, ErrEntryNotInFund},
		{"as of unknown entry", asOfEntry("fund-1", 99), nil, ErrUnknownEntry},
		{"as of entry zero", asOfEntry("fund-1", 0), nil, ErrUnknownEntry},
		{"as of time in unknown fund", asOf("fund-9", clockAt(12, 0)), nil, ErrUnknownFund},
		{"as of entry in unknown fund", asOfEntry("fund-9", 1), nil, ErrUnknownFund},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.query()
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Errorf("err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			wantHoldings(t, tc.name, got, err, tc.want)
		})
	}
}

func TestPointInTimeSameInstant(t *testing.T) {
	l, clk := newTestLedger()
	id, err := l.CreateFund("Growth", 100)
	must(t, "CreateFund(Growth, 100)", id, err, "fund-1")
	id, err = l.CreateInvestor("Alice")
	must(t, "CreateInvestor(Alice)", id, err, "inv-1")
	id, err = l.CreateInvestor("Bob")
	must(t, "CreateInvestor(Bob)", id, err, "inv-2")

	clk.now = clockAt(9, 0)
	n, err := l.Issue("fund-1", "inv-1", 60)
	must(t, "Issue(fund-1, inv-1, 60)", n, err, 1)
	n, err = l.Transfer("fund-1", "inv-1", "inv-2", 20)
	must(t, "Transfer(fund-1, inv-1, inv-2, 20)", n, err, 2)
	n, err = l.Transfer("fund-1", "inv-1", "inv-2", 10)
	must(t, "Transfer(fund-1, inv-1, inv-2, 10)", n, err, 3)
	checkInvariants(t, l, nil)

	got, err := l.OwnersAsOf("fund-1", clockAt(9, 0))
	wantHoldings(t, "OwnersAsOf(fund-1, 09:00)", got, err, []Holding{{"fund-1", 40}, {"inv-1", 30}, {"inv-2", 30}})
	got, err = l.OwnersAsOfEntry("fund-1", 1)
	wantHoldings(t, "OwnersAsOfEntry(fund-1, 1)", got, err, []Holding{{"fund-1", 40}, {"inv-1", 60}})
}

func TestHistory(t *testing.T) {
	l, _ := historySetup(t)

	got, err := l.History("fund-1")
	if err != nil {
		t.Fatalf("History(fund-1): %v", err)
	}
	want := []Entry{
		{ID: 1, Type: "issue", FundID: "fund-1", From: "fund-1", To: "inv-1", Quantity: 60, RecordedAt: clockAt(9, 0), RecordedBy: testOperator},
		{ID: 2, Type: "transfer", FundID: "fund-1", From: "inv-1", To: "inv-2", Quantity: 20, RecordedAt: clockAt(10, 0), RecordedBy: testOperator},
		{ID: 3, Type: "reversal", FundID: "fund-1", From: "inv-2", To: "inv-1", Quantity: 20, RecordedAt: clockAt(11, 0), RecordedBy: testOperator, Reverses: 2},
	}
	if !equalEntries(got, want) {
		t.Fatalf("History(fund-1) =\n%+v\nwant\n%+v", got, want)
	}

	id, err := l.CreateFund("Empty", 5)
	must(t, "CreateFund(Empty, 5)", id, err, "fund-3")
	got, err = l.History("fund-3")
	if err != nil || len(got) != 0 {
		t.Fatalf("History(fund-3) = %+v, %v; want no entries", got, err)
	}

	if _, err := l.History("fund-9"); !errors.Is(err, ErrUnknownFund) {
		t.Fatalf("History(fund-9): err = %v, want %v", err, ErrUnknownFund)
	}
}
