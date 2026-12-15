package ledger

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

const testOperator = "tester"

var t0 = time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)

// testClock is set by hand, so every recorded_at value is known in advance.
type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

func newTestLedger() (*Ledger, *testClock) {
	clk := &testClock{now: t0}
	return New(clk.Now, testOperator), clk
}

// checkInvariants asserts invariants 1-4. before is the ledger as it was before
// the last command, and must still be a prefix of the ledger now.
// Invariant 5 (all-or-nothing) is asserted by TestRules.
func checkInvariants(t *testing.T, l *Ledger, before []Entry) {
	t.Helper()
	entries := l.Entries()

	// 1. Conservation against the stored total_units, and 2. no negative holding.
	for _, f := range l.Funds() {
		holdings, err := l.Owners(f.ID)
		if err != nil {
			t.Errorf("Owners(%s): %v", f.ID, err)
			continue
		}
		sum := 0
		for _, h := range holdings {
			if h.Units < 0 {
				t.Errorf("invariant 2: %s holds %d units of %s", h.Holder, h.Units, f.ID)
			}
			sum += h.Units
		}
		if sum != f.TotalUnits {
			t.Errorf("invariant 1: %s holdings sum to %d, total_units is %d", f.ID, sum, f.TotalUnits)
		}
	}

	// 3. Append-only, each entry reversed at most once, no reversal reversed.
	if len(before) > len(entries) || !equalEntries(before, entries[:len(before)]) {
		t.Errorf("invariant 3: earlier entries were changed or removed\nbefore: %+v\nnow:    %+v", before, entries)
	}
	byID := make(map[int]Entry, len(entries))
	for _, e := range entries {
		byID[e.ID] = e
	}
	reversedBy := make(map[int]int)
	for _, e := range entries {
		if e.Type != "reversal" {
			continue
		}
		target, ok := byID[e.Reverses]
		if !ok {
			t.Errorf("invariant 3: entry %d reverses unknown entry %d", e.ID, e.Reverses)
			continue
		}
		if target.Type == "reversal" {
			t.Errorf("invariant 3: entry %d reverses reversal %d", e.ID, target.ID)
		}
		if prev, dup := reversedBy[e.Reverses]; dup {
			t.Errorf("invariant 3: entry %d is reversed by both %d and %d", e.Reverses, prev, e.ID)
		}
		reversedBy[e.Reverses] = e.ID
	}

	// 4. recorded_at never decreases in ledger order.
	for i := 1; i < len(entries); i++ {
		if entries[i].RecordedAt.Before(entries[i-1].RecordedAt) {
			t.Errorf("invariant 4: entry %d recorded at %v, before entry %d at %v",
				entries[i].ID, entries[i].RecordedAt, entries[i-1].ID, entries[i-1].RecordedAt)
		}
	}
}

// equalEntries compares element by element, so a nil and an empty ledger are equal.
func equalEntries(a, b []Entry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !reflect.DeepEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func wantOwners(t *testing.T, l *Ledger, fundID string, want []Holding) {
	t.Helper()
	got, err := l.Owners(fundID)
	if err != nil {
		t.Fatalf("Owners(%s): %v", fundID, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Owners(%s) = %v, want %v", fundID, got, want)
	}
}

func must[T comparable](t *testing.T, call string, got T, err error, want T) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", call, err)
	}
	if got != want {
		t.Fatalf("%s = %v, want %v", call, got, want)
	}
}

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

// baseState is fund-1 (100 units) with Alice holding 60 and Bob 0, plus
// fund-2 (10 units) with nothing issued.
func baseState(t *testing.T) *Ledger {
	t.Helper()
	l, _ := newTestLedger()
	id, err := l.CreateFund("Growth", 100)
	must(t, "base CreateFund(Growth, 100)", id, err, "fund-1")
	id, err = l.CreateFund("Income", 10)
	must(t, "base CreateFund(Income, 10)", id, err, "fund-2")
	id, err = l.CreateInvestor("Alice")
	must(t, "base CreateInvestor(Alice)", id, err, "inv-1")
	id, err = l.CreateInvestor("Bob")
	must(t, "base CreateInvestor(Bob)", id, err, "inv-2")
	n, err := l.Issue("fund-1", "inv-1", 60)
	must(t, "base Issue(fund-1, inv-1, 60)", n, err, 1)
	checkInvariants(t, l, nil)
	return l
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

	// Rejections, run against the state after the scenario. The first two would also
	// fail the balance check, so they confirm the entry checks come before it.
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

// clockAt is a time on 2026-01-01 UTC, the day plan 3's tests run on.
func clockAt(hour, min int) time.Time {
	return time.Date(2026, 1, 1, hour, min, 0, 0, time.UTC)
}

func wantHoldings(t *testing.T, call string, got []Holding, err error, want []Holding) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", call, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s = %v, want %v", call, got, want)
	}
}

// historySetup records fund-1 (100 units), fund-2 (10 units), inv-1 Alice,
// inv-2 Bob, and four entries:
//
//	1  09:00  issue 60 of fund-1 to Alice
//	2  10:00  transfer 20 of fund-1 from Alice to Bob
//	3  11:00  reverse entry 2
//	4  12:00  issue 5 of fund-2 to Bob
func historySetup(t *testing.T) (*Ledger, *testClock) {
	t.Helper()
	l, clk := newTestLedger()
	id, err := l.CreateFund("Growth", 100)
	must(t, "CreateFund(Growth, 100)", id, err, "fund-1")
	id, err = l.CreateFund("Income", 10)
	must(t, "CreateFund(Income, 10)", id, err, "fund-2")
	id, err = l.CreateInvestor("Alice")
	must(t, "CreateInvestor(Alice)", id, err, "inv-1")
	id, err = l.CreateInvestor("Bob")
	must(t, "CreateInvestor(Bob)", id, err, "inv-2")

	clk.now = clockAt(9, 0)
	n, err := l.Issue("fund-1", "inv-1", 60)
	must(t, "Issue(fund-1, inv-1, 60)", n, err, 1)
	clk.now = clockAt(10, 0)
	n, err = l.Transfer("fund-1", "inv-1", "inv-2", 20)
	must(t, "Transfer(fund-1, inv-1, inv-2, 20)", n, err, 2)
	clk.now = clockAt(11, 0)
	n, err = l.Reverse(2)
	must(t, "Reverse(2)", n, err, 3)
	clk.now = clockAt(12, 0)
	n, err = l.Issue("fund-2", "inv-2", 5)
	must(t, "Issue(fund-2, inv-2, 5)", n, err, 4)
	checkInvariants(t, l, nil)
	return l, clk
}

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
