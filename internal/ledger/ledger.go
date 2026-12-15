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

// Entry types.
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

// Entry is one ledger row: one quantity of one fund moved between two holders.
type Entry struct {
	ID         int
	Type       string // "issue", "transfer" or "reversal"
	FundID     string
	From       string
	To         string
	Quantity   int
	RecordedAt time.Time
	RecordedBy string
	Reverses   int // ID of the reversed entry; reversals only
}

// Holding is a holder's derived balance in one fund. The fund's own row
// (Holder == fund ID) holds its unissued units.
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

// CreateFund adds a fund holding all of its units unissued and returns its ID.
func (l *Ledger) CreateFund(name string, totalUnits int) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", ErrEmptyName
	}
	if totalUnits <= 0 {
		return "", fmt.Errorf("%w: got %d", ErrInvalidTotalUnits, totalUnits)
	}
	f := Fund{ID: fundPrefix + strconv.Itoa(len(l.funds)+1), Name: name, TotalUnits: totalUnits}
	l.funds = append(l.funds, f)
	return f.ID, nil
}

// CreateInvestor adds an investor and returns its ID.
func (l *Ledger) CreateInvestor(name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", ErrEmptyName
	}
	inv := Investor{ID: investorPrefix + strconv.Itoa(len(l.investors)+1), Name: name}
	l.investors = append(l.investors, inv)
	return inv.ID, nil
}

// Issue moves qty unissued units of the fund to the investor and returns the entry ID.
func (l *Ledger) Issue(fundID, investorID string, qty int) (int, error) {
	f, err := l.lookupFund(fundID)
	if err != nil {
		return 0, err
	}
	if _, ok := l.Investor(investorID); !ok {
		return 0, fmt.Errorf("%w: %s", ErrUnknownInvestor, investorID)
	}
	return l.move(typeIssue, f, f.ID, investorID, qty, 0)
}

// Transfer moves qty units of the fund between two investors and returns the entry ID.
// Units leave a fund only through Issue and return to it only by reversing an issuance.
func (l *Ledger) Transfer(fundID, from, to string, qty int) (int, error) {
	f, err := l.lookupFund(fundID)
	if err != nil {
		return 0, err
	}
	switch {
	case strings.HasPrefix(from, fundPrefix):
		return 0, fmt.Errorf("%w: %s", ErrTransferFromFund, from)
	case strings.HasPrefix(to, fundPrefix):
		return 0, fmt.Errorf("%w: %s", ErrTransferToFund, to)
	case from == to:
		return 0, fmt.Errorf("%w: %s", ErrSelfTransfer, from)
	}
	for _, id := range []string{from, to} {
		if _, ok := l.Investor(id); !ok {
			return 0, fmt.Errorf("%w: %s", ErrUnknownInvestor, id)
		}
	}
	return l.move(typeTransfer, f, from, to, qty, 0)
}

// Reverse appends an entry that moves entryID's units back from its To to its
// From, and returns the new entry's ID. Each entry can be reversed once, a
// reversal can't be reversed, and the holder giving the units back must still
// hold them. Reversing an issuance returns the units to the fund.
func (l *Ledger) Reverse(entryID int) (int, error) {
	if entryID < 1 || entryID > len(l.entries) {
		return 0, fmt.Errorf("%w: %d", ErrUnknownEntry, entryID)
	}
	orig := l.entries[entryID-1]
	if orig.Type == typeReversal {
		return 0, fmt.Errorf("%w: entry %d reverses entry %d", ErrCannotReverseReversal, orig.ID, orig.Reverses)
	}
	for _, e := range l.entries {
		if e.Reverses == orig.ID {
			return 0, fmt.Errorf("%w: entry %d was reversed by entry %d", ErrAlreadyReversed, orig.ID, e.ID)
		}
	}
	f, err := l.lookupFund(orig.FundID)
	if err != nil {
		return 0, err
	}
	return l.move(typeReversal, f, orig.To, orig.From, orig.Quantity, orig.ID)
}

// move checks the quantity against from's replayed holding, then appends one entry.
// Every check happens before the append, so a rejected command changes nothing.
// reverses is the ID of the entry being reversed, or 0.
func (l *Ledger) move(typ string, f Fund, from, to string, qty, reverses int) (int, error) {
	if qty <= 0 {
		return 0, fmt.Errorf("%w: got %d", ErrInvalidQuantity, qty)
	}
	if held := l.holdings(f, nil)[from]; held < qty {
		return 0, fmt.Errorf("%w: %s holds %d in %s, needs %d", ErrInsufficientUnits, from, held, f.ID, qty)
	}
	// Round(0) drops Go's monotonic clock reading, so comparisons use wall time,
	// the same time an --as-of query compares against. The clamp keeps
	// recorded_at from decreasing (invariant 4) if the clock goes backward.
	now := l.clock().Round(0)
	if n := len(l.entries); n > 0 && now.Before(l.entries[n-1].RecordedAt) {
		now = l.entries[n-1].RecordedAt
	}
	e := Entry{
		ID:         len(l.entries) + 1,
		Type:       typ,
		FundID:     f.ID,
		From:       from,
		To:         to,
		Quantity:   qty,
		RecordedAt: now,
		RecordedBy: l.operator,
		Reverses:   reverses,
	}
	l.entries = append(l.entries, e)
	return e.ID, nil
}

// holdings replays the fund's entries into holder → units, stopping at the
// first entry for which stop returns true; a nil stop replays everything.
// Before any entry, the fund holds all of its units.
func (l *Ledger) holdings(f Fund, stop func(Entry) bool) map[string]int {
	h := map[string]int{f.ID: f.TotalUnits}
	for _, e := range l.entries {
		if stop != nil && stop(e) {
			break
		}
		if e.FundID == f.ID {
			h[e.From] -= e.Quantity
			h[e.To] += e.Quantity
		}
	}
	return h
}

// Owners returns the fund's current holdings: the unissued row first, then
// investors with a non-zero holding in ID order.
func (l *Ledger) Owners(fundID string) ([]Holding, error) {
	f, err := l.lookupFund(fundID)
	if err != nil {
		return nil, err
	}
	return ownerList(f, l.holdings(f, nil)), nil
}

// OwnersAsOf returns the fund's holdings from replaying its entries recorded
// at or before t. Stopping at the first later entry is correct because
// recorded_at never decreases in ledger order.
func (l *Ledger) OwnersAsOf(fundID string, t time.Time) ([]Holding, error) {
	f, err := l.lookupFund(fundID)
	if err != nil {
		return nil, err
	}
	return ownerList(f, l.holdings(f, func(e Entry) bool { return e.RecordedAt.After(t) })), nil
}

// OwnersAsOfEntry returns the fund's holdings from replaying its entries up to
// and including entryID, which must belong to the fund.
func (l *Ledger) OwnersAsOfEntry(fundID string, entryID int) ([]Holding, error) {
	f, err := l.lookupFund(fundID)
	if err != nil {
		return nil, err
	}
	if entryID < 1 || entryID > len(l.entries) {
		return nil, fmt.Errorf("%w: %d", ErrUnknownEntry, entryID)
	}
	if e := l.entries[entryID-1]; e.FundID != f.ID {
		return nil, fmt.Errorf("%w: entry %d is in %s, not %s", ErrEntryNotInFund, entryID, e.FundID, f.ID)
	}
	return ownerList(f, l.holdings(f, func(e Entry) bool { return e.ID > entryID })), nil
}

// ownerList turns replayed holdings into the unissued row followed by
// investors with a non-zero holding in ID order.
func ownerList(f Fund, h map[string]int) []Holding {
	var investors []Holding
	for holder, units := range h {
		if holder != f.ID && units != 0 {
			investors = append(investors, Holding{Holder: holder, Units: units})
		}
	}
	// Sort by number so inv-2 comes before inv-10.
	slices.SortFunc(investors, func(a, b Holding) int {
		na, _ := seq(a.Holder, investorPrefix)
		nb, _ := seq(b.Holder, investorPrefix)
		return na - nb
	})
	return append([]Holding{{Holder: f.ID, Units: h[f.ID]}}, investors...)
}

// History returns the fund's entries in ledger order.
func (l *Ledger) History(fundID string) ([]Entry, error) {
	f, err := l.lookupFund(fundID)
	if err != nil {
		return nil, err
	}
	history := []Entry{}
	for _, e := range l.entries {
		if e.FundID == f.ID {
			history = append(history, e)
		}
	}
	return history, nil
}

// Entries returns a copy of the ledger in order.
func (l *Ledger) Entries() []Entry {
	return slices.Clone(l.entries)
}

// Funds returns a copy of all funds in ID order.
func (l *Ledger) Funds() []Fund {
	return slices.Clone(l.funds)
}

// Investor looks up an investor by ID.
func (l *Ledger) Investor(id string) (Investor, bool) {
	n, ok := seq(id, investorPrefix)
	if !ok || n > len(l.investors) {
		return Investor{}, false
	}
	return l.investors[n-1], true
}

func (l *Ledger) lookupFund(id string) (Fund, error) {
	n, ok := seq(id, fundPrefix)
	if !ok || n > len(l.funds) {
		return Fund{}, fmt.Errorf("%w: %s", ErrUnknownFund, id)
	}
	return l.funds[n-1], nil
}

// seq parses the N in a generated ID like "fund-N". It rejects anything that
// isn't the prefix followed by a canonical positive number, such as "fund-01".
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
