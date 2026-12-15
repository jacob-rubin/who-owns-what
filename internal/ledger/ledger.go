// Package ledger is the system of record for who owns which units of which fund.
// The append-only list of entries is the only state; holdings are derived by
// replaying a fund's entries.
package ledger

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	fundPrefix     = "fund-"
	investorPrefix = "inv-"
)

const (
	typeIssue    = "issue"
	typeTransfer = "transfer"
	typeReversal = "reversal"
)

// Fund is a fund with a fixed number of units, set at creation.
type Fund struct {
	ID         string
	Name       string
	TotalUnits int
}

// Investor can hold units in any number of funds.
type Investor struct {
	ID   string
	Name string
}

// Entry is one ledger row: a quantity of one fund moved between two holders.
// Type is "issue", "transfer" or "reversal". Reverses is set only on reversals.
type Entry struct {
	ID         int
	Type       string
	FundID     string
	From       string
	To         string
	Quantity   int
	RecordedAt time.Time
	RecordedBy string
	Reverses   int
}

// Holding is a holder's derived balance in one fund. The fund's own row holds
// its unissued units.
type Holding struct {
	Holder string
	Units  int
}

// Ledger holds funds, investors and the append-only entry list in memory.
// IDs are sequential, so fund-N is funds[N-1] and inv-N is investors[N-1].
type Ledger struct {
	clock     func() time.Time
	operator  string
	funds     []Fund
	investors []Investor
	entries   []Entry
}

// New returns an empty ledger that stamps entries with clock() and operator.
func New(clock func() time.Time, operator string) *Ledger {
	return &Ledger{clock: clock, operator: operator}
}

// Funds returns a copy of all funds in ID order.
func (l *Ledger) Funds() []Fund {
	return slices.Clone(l.funds)
}

// Entries returns a copy of every entry in ledger order.
func (l *Ledger) Entries() []Entry {
	return slices.Clone(l.entries)
}

// Lookups

// Investor looks up an investor by ID.
func (l *Ledger) Investor(id string) (Investor, bool) {
	n, ok := seq(id, investorPrefix)
	if !ok || n > len(l.investors) {
		return Investor{}, false
	}
	return l.investors[n-1], true
}

func (l *Ledger) requireInvestor(id string) error {
	if _, ok := l.Investor(id); !ok {
		return fmt.Errorf("%w: %s", ErrUnknownInvestor, id)
	}
	return nil
}

func (l *Ledger) lookupFund(id string) (Fund, error) {
	n, ok := seq(id, fundPrefix)
	if !ok || n > len(l.funds) {
		return Fund{}, fmt.Errorf("%w: %s", ErrUnknownFund, id)
	}
	return l.funds[n-1], nil
}

func (l *Ledger) lookupEntry(id int) (Entry, error) {
	if id < 1 || id > len(l.entries) {
		return Entry{}, fmt.Errorf("%w: %d", ErrUnknownEntry, id)
	}
	return l.entries[id-1], nil
}

// seq parses the N in an ID like "fund-N". It rejects non-canonical forms such
// as "fund-01", so each fund and investor has exactly one valid ID.
func seq(id, prefix string) (int, bool) {
	s, ok := strings.CutPrefix(id, prefix)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || strconv.Itoa(n) != s {
		return 0, false
	}
	return n, true
}
