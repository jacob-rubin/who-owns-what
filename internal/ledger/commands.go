package ledger

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CreateFund adds a fund with all of its units unissued and returns its ID.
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

// Issue moves qty unissued units of a fund to an investor and returns the entry ID.
func (l *Ledger) Issue(fundID, investorID string, qty int) (int, error) {
	f, err := l.lookupFund(fundID)
	if err != nil {
		return 0, err
	}
	if err := l.requireInvestor(investorID); err != nil {
		return 0, err
	}
	return l.move(typeIssue, f, f.ID, investorID, qty, 0)
}

// Transfer moves qty units of a fund between two investors and returns the
// entry ID. Units leave a fund only through Issue and return only through Reverse.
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
		if err := l.requireInvestor(id); err != nil {
			return 0, err
		}
	}
	return l.move(typeTransfer, f, from, to, qty, 0)
}

// Reverse records an entry that moves entryID's units back to where they came
// from and returns the new entry's ID. An entry can be reversed once, and a
// reversal can't be reversed.
func (l *Ledger) Reverse(entryID int) (int, error) {
	orig, err := l.lookupEntry(entryID)
	if err != nil {
		return 0, err
	}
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

// move appends one entry after checking that from holds at least qty. Every
// check runs before the append, so a rejected command changes nothing.
func (l *Ledger) move(typ string, f Fund, from, to string, qty, reverses int) (int, error) {
	if qty <= 0 {
		return 0, fmt.Errorf("%w: got %d", ErrInvalidQuantity, qty)
	}
	if held := l.holdings(f, nil)[from]; held < qty {
		return 0, fmt.Errorf("%w: %s holds %d in %s, needs %d", ErrInsufficientUnits, from, held, f.ID, qty)
	}
	e := Entry{
		ID:         len(l.entries) + 1,
		Type:       typ,
		FundID:     f.ID,
		From:       from,
		To:         to,
		Quantity:   qty,
		RecordedAt: l.nextTimestamp(),
		RecordedBy: l.operator,
		Reverses:   reverses,
	}
	l.entries = append(l.entries, e)
	return e.ID, nil
}

// nextTimestamp drops the clock's monotonic reading, so entries compare by wall
// time like --as-of queries do, and never goes earlier than the last entry
// (invariant 4), even if the clock moves backward.
func (l *Ledger) nextTimestamp() time.Time {
	now := l.clock().Round(0)
	if n := len(l.entries); n > 0 && now.Before(l.entries[n-1].RecordedAt) {
		return l.entries[n-1].RecordedAt
	}
	return now
}
