package ledger

import (
	"reflect"
	"testing"
	"time"
)

const testOperator = "tester"

var t0 = time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

func newTestLedger() (*Ledger, *testClock) {
	clk := &testClock{now: t0}
	return New(clk.Now, testOperator), clk
}

func clockAt(hour, min int) time.Time {
	return time.Date(2026, 1, 1, hour, min, 0, 0, time.UTC)
}

// Fixtures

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

// Assertions

// checkInvariants asserts invariants 1-4. before is the ledger as it was before
// the last command and must still be a prefix of the ledger now. TestRules
// covers invariant 5.
func checkInvariants(t *testing.T, l *Ledger, before []Entry) {
	t.Helper()
	entries := l.Entries()

	// 1 and 2: holdings sum to total_units, and none is negative.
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

	// 3: append-only, each entry reversed at most once, no reversal reversed.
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

	// 4: recorded_at never decreases in ledger order.
	for i := 1; i < len(entries); i++ {
		if entries[i].RecordedAt.Before(entries[i-1].RecordedAt) {
			t.Errorf("invariant 4: entry %d recorded at %v, before entry %d at %v",
				entries[i].ID, entries[i].RecordedAt, entries[i-1].ID, entries[i-1].RecordedAt)
		}
	}
}

// equalEntries treats a nil and an empty ledger as equal.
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

func must[T comparable](t *testing.T, call string, got T, err error, want T) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", call, err)
	}
	if got != want {
		t.Fatalf("%s = %v, want %v", call, got, want)
	}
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

func wantHoldings(t *testing.T, call string, got []Holding, err error, want []Holding) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", call, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s = %v, want %v", call, got, want)
	}
}
