package ledger

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestScenarioIssueAndTransfer(t *testing.T) {
	l, clk := newTestLedger()
	var before []Entry
	check := func() {
		t.Helper()
		checkInvariants(t, l, before)
		before = l.Entries()
	}

	id, err := l.CreateFund("Growth", 100)
	must(t, "CreateFund(Growth, 100)", id, err, "fund-1")
	check()
	wantOwners(t, l, "fund-1", []Holding{{"fund-1", 100}})

	id, err = l.CreateInvestor("Alice")
	must(t, "CreateInvestor(Alice)", id, err, "inv-1")
	id, err = l.CreateInvestor("Bob")
	must(t, "CreateInvestor(Bob)", id, err, "inv-2")
	check()
	if inv, ok := l.Investor("inv-1"); !ok || inv != (Investor{"inv-1", "Alice"}) {
		t.Fatalf("Investor(inv-1) = %v, %v; want Alice", inv, ok)
	}

	n, err := l.Issue("fund-1", "inv-1", 60)
	must(t, "Issue(fund-1, inv-1, 60)", n, err, 1)
	check()
	wantOwners(t, l, "fund-1", []Holding{{"fund-1", 40}, {"inv-1", 60}})

	clk.now = t0.Add(time.Hour)
	n, err = l.Transfer("fund-1", "inv-1", "inv-2", 20)
	must(t, "Transfer(fund-1, inv-1, inv-2, 20)", n, err, 2)
	check()
	wantOwners(t, l, "fund-1", []Holding{{"fund-1", 40}, {"inv-1", 40}, {"inv-2", 20}})

	clk.now = t0.Add(2 * time.Hour)
	id, err = l.CreateFund("Income", 50)
	must(t, "CreateFund(Income, 50)", id, err, "fund-2")
	n, err = l.Issue("fund-2", "inv-2", 50)
	must(t, "Issue(fund-2, inv-2, 50)", n, err, 3) // entry IDs are global across funds
	check()
	wantOwners(t, l, "fund-2", []Holding{{"fund-2", 0}, {"inv-2", 50}})
	wantOwners(t, l, "fund-1", []Holding{{"fund-1", 40}, {"inv-1", 40}, {"inv-2", 20}})

	wantEntries := []Entry{
		{ID: 1, Type: "issue", FundID: "fund-1", From: "fund-1", To: "inv-1", Quantity: 60, RecordedAt: t0, RecordedBy: testOperator},
		{ID: 2, Type: "transfer", FundID: "fund-1", From: "inv-1", To: "inv-2", Quantity: 20, RecordedAt: t0.Add(time.Hour), RecordedBy: testOperator},
		{ID: 3, Type: "issue", FundID: "fund-2", From: "fund-2", To: "inv-2", Quantity: 50, RecordedAt: t0.Add(2 * time.Hour), RecordedBy: testOperator},
	}
	if got := l.Entries(); !equalEntries(got, wantEntries) {
		t.Fatalf("Entries() =\n%+v\nwant\n%+v", got, wantEntries)
	}
}

func TestRules(t *testing.T) {
	createFund := func(name string, units int) func(*Ledger) error {
		return func(l *Ledger) error { _, err := l.CreateFund(name, units); return err }
	}
	createInvestor := func(name string) func(*Ledger) error {
		return func(l *Ledger) error { _, err := l.CreateInvestor(name); return err }
	}
	issue := func(fund, inv string, qty int) func(*Ledger) error {
		return func(l *Ledger) error { _, err := l.Issue(fund, inv, qty); return err }
	}
	transfer := func(fund, from, to string, qty int) func(*Ledger) error {
		return func(l *Ledger) error { _, err := l.Transfer(fund, from, to, qty); return err }
	}

	tests := []struct {
		name string
		run  func(*Ledger) error
		want error
	}{
		{"fund with zero units", createFund("X", 0), ErrInvalidTotalUnits},
		{"fund with negative units", createFund("X", -5), ErrInvalidTotalUnits},
		{"fund with empty name", createFund("", 10), ErrEmptyName},
		{"investor with empty name", createInvestor(""), ErrEmptyName},
		{"issue in unknown fund", issue("fund-9", "inv-1", 1), ErrUnknownFund},
		{"issue to unknown investor", issue("fund-1", "inv-9", 1), ErrUnknownInvestor},
		{"issue zero", issue("fund-1", "inv-1", 0), ErrInvalidQuantity},
		{"issue negative", issue("fund-1", "inv-1", -1), ErrInvalidQuantity},
		{"issue more than unissued", issue("fund-1", "inv-2", 41), ErrInsufficientUnits},
		{"self-transfer", transfer("fund-1", "inv-1", "inv-1", 10), ErrSelfTransfer},
		{"transfer to the fund", transfer("fund-1", "inv-1", "fund-1", 10), ErrTransferToFund},
		{"transfer from the fund", transfer("fund-1", "fund-1", "inv-2", 10), ErrTransferFromFund},
		{"transfer more than held", transfer("fund-1", "inv-1", "inv-2", 61), ErrInsufficientUnits},
		{"transfer from zero holding", transfer("fund-1", "inv-2", "inv-1", 1), ErrInsufficientUnits},
		{"transfer in fund with nothing issued", transfer("fund-2", "inv-1", "inv-2", 1), ErrInsufficientUnits},
		{"transfer from unknown investor", transfer("fund-1", "inv-9", "inv-2", 1), ErrUnknownInvestor},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := baseState(t)
			before, fundsBefore := l.Entries(), l.Funds()

			err := tc.run(l)
			if !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
			// Invariant 5: a rejected command leaves the ledger unchanged.
			if got := l.Entries(); !equalEntries(got, before) {
				t.Errorf("ledger changed on rejection\nbefore: %+v\nafter:  %+v", before, got)
			}
			if got := l.Funds(); !reflect.DeepEqual(got, fundsBefore) {
				t.Errorf("funds changed on rejection\nbefore: %+v\nafter:  %+v", fundsBefore, got)
			}
			checkInvariants(t, l, before)
		})
	}
}

func TestFailedCreateDoesNotUseID(t *testing.T) {
	l := baseState(t)

	if _, err := l.CreateFund("X", 0); !errors.Is(err, ErrInvalidTotalUnits) {
		t.Fatalf("CreateFund(X, 0): err = %v, want %v", err, ErrInvalidTotalUnits)
	}
	id, err := l.CreateFund("Venture", 30)
	must(t, "CreateFund(Venture, 30)", id, err, "fund-3")

	if _, err := l.CreateInvestor(""); !errors.Is(err, ErrEmptyName) {
		t.Fatalf("CreateInvestor(\"\"): err = %v, want %v", err, ErrEmptyName)
	}
	id, err = l.CreateInvestor("Carol")
	must(t, "CreateInvestor(Carol)", id, err, "inv-3")
}

func TestReversals(t *testing.T) {
	l, clk := newTestLedger()
	var before []Entry
	check := func() {
		t.Helper()
		checkInvariants(t, l, before)
		before = l.Entries()
	}
	at := func(hours int) { clk.now = t0.Add(time.Duration(hours) * time.Hour) }

	id, err := l.CreateFund("Growth", 100)
	must(t, "CreateFund(Growth, 100)", id, err, "fund-1")
	id, err = l.CreateInvestor("Alice")
	must(t, "CreateInvestor(Alice)", id, err, "inv-1")
	id, err = l.CreateInvestor("Bob")
	must(t, "CreateInvestor(Bob)", id, err, "inv-2")
	id, err = l.CreateInvestor("Carol")
	must(t, "CreateInvestor(Carol)", id, err, "inv-3")

	at(0)
	n, err := l.Issue("fund-1", "inv-1", 60)
	must(t, "Issue(fund-1, inv-1, 60)", n, err, 1)
	at(1)
	n, err = l.Transfer("fund-1", "inv-1", "inv-2", 20)
	must(t, "Transfer(fund-1, inv-1, inv-2, 20)", n, err, 2)
	at(2)
	n, err = l.Transfer("fund-1", "inv-2", "inv-3", 15)
	must(t, "Transfer(fund-1, inv-2, inv-3, 15)", n, err, 3)
	check()
	wantOwners(t, l, "fund-1", []Holding{{"fund-1", 40}, {"inv-1", 40}, {"inv-2", 5}, {"inv-3", 15}})

	// Bob already passed 15 of entry 2's 20 units on to Carol, so entry 3 must be reversed first.
	at(3)
	_, err = l.Reverse(2)
	if !errors.Is(err, ErrInsufficientUnits) {
		t.Fatalf("Reverse(2): err = %v, want %v", err, ErrInsufficientUnits)
	}
	if got, want := err.Error(), "insufficient units: inv-2 holds 5 in fund-1, needs 20"; got != want {
		t.Errorf("Reverse(2): error text = %q, want %q", got, want)
	}
	if got := l.Entries(); !equalEntries(got, before) {
		t.Fatalf("ledger changed on rejection\nbefore: %+v\nafter:  %+v", before, got)
	}
	check()
	wantOwners(t, l, "fund-1", []Holding{{"fund-1", 40}, {"inv-1", 40}, {"inv-2", 5}, {"inv-3", 15}})

	n, err = l.Reverse(3)
	must(t, "Reverse(3)", n, err, 4)
	check()
	wantOwners(t, l, "fund-1", []Holding{{"fund-1", 40}, {"inv-1", 40}, {"inv-2", 20}})

	at(4)
	n, err = l.Reverse(2)
	must(t, "Reverse(2)", n, err, 5)
	check()
	wantOwners(t, l, "fund-1", []Holding{{"fund-1", 40}, {"inv-1", 60}})

	// Reversing an issuance returns the units to the fund.
	at(5)
	n, err = l.Reverse(1)
	must(t, "Reverse(1)", n, err, 6)
	check()
	wantOwners(t, l, "fund-1", []Holding{{"fund-1", 100}})

	wantReversals := []Entry{
		{ID: 4, Type: "reversal", FundID: "fund-1", From: "inv-3", To: "inv-2", Quantity: 15, RecordedAt: t0.Add(3 * time.Hour), RecordedBy: testOperator, Reverses: 3},
		{ID: 5, Type: "reversal", FundID: "fund-1", From: "inv-2", To: "inv-1", Quantity: 20, RecordedAt: t0.Add(4 * time.Hour), RecordedBy: testOperator, Reverses: 2},
		{ID: 6, Type: "reversal", FundID: "fund-1", From: "inv-1", To: "fund-1", Quantity: 60, RecordedAt: t0.Add(5 * time.Hour), RecordedBy: testOperator, Reverses: 1},
	}
	if got := l.Entries(); len(got) != 6 || !equalEntries(got[3:], wantReversals) {
		t.Fatalf("Entries() =\n%+v\nwant entries 4-6 =\n%+v", got, wantReversals)
	}

	// The first two would also fail the balance check, so they confirm the
	// entry checks run before it.
	rejections := []struct {
		name    string
		entryID int
		want    error
	}{
		{"reverse entry 3 again", 3, ErrAlreadyReversed},
		{"reverse a reversal", 4, ErrCannotReverseReversal},
		{"unknown entry", 99, ErrUnknownEntry},
		{"entry zero", 0, ErrUnknownEntry},
	}
	for _, tc := range rejections {
		t.Run(tc.name, func(t *testing.T) {
			before := l.Entries()
			_, err := l.Reverse(tc.entryID)
			if !errors.Is(err, tc.want) {
				t.Errorf("Reverse(%d): err = %v, want %v", tc.entryID, err, tc.want)
			}
			if got := l.Entries(); !equalEntries(got, before) {
				t.Errorf("ledger changed on rejection\nbefore: %+v\nafter:  %+v", before, got)
			}
			checkInvariants(t, l, before)
		})
	}
}

func TestClockGoesBackward(t *testing.T) {
	l, clk := historySetup(t)
	before := l.Entries()

	clk.now = clockAt(8, 0)
	n, err := l.Issue("fund-1", "inv-1", 1)
	must(t, "Issue(fund-1, inv-1, 1)", n, err, 5)

	want := Entry{ID: 5, Type: "issue", FundID: "fund-1", From: "fund-1", To: "inv-1", Quantity: 1, RecordedAt: clockAt(12, 0), RecordedBy: testOperator}
	if got := l.Entries(); len(got) != 5 || !reflect.DeepEqual(got[4], want) {
		t.Fatalf("Entries() =\n%+v\nwant entry 5 = %+v", got, want)
	}
	checkInvariants(t, l, before)
}
