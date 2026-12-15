package ledger

import (
	"fmt"
	"slices"
	"time"
)

// Owners returns a fund's current holdings: the unissued row first, then each
// investor with a non-zero holding in ID order.
func (l *Ledger) Owners(fundID string) ([]Holding, error) {
	f, err := l.lookupFund(fundID)
	if err != nil {
		return nil, err
	}
	return ownerList(f, l.holdings(f, nil)), nil
}

// OwnersAsOf returns a fund's holdings counting only entries recorded at or before t.
func (l *Ledger) OwnersAsOf(fundID string, t time.Time) ([]Holding, error) {
	f, err := l.lookupFund(fundID)
	if err != nil {
		return nil, err
	}
	// recorded_at never decreases, so replay can stop at the first later entry.
	return ownerList(f, l.holdings(f, func(e Entry) bool { return e.RecordedAt.After(t) })), nil
}

// OwnersAsOfEntry returns a fund's holdings right after entryID, which must
// belong to the fund.
func (l *Ledger) OwnersAsOfEntry(fundID string, entryID int) ([]Holding, error) {
	f, err := l.lookupFund(fundID)
	if err != nil {
		return nil, err
	}
	e, err := l.lookupEntry(entryID)
	if err != nil {
		return nil, err
	}
	if e.FundID != f.ID {
		return nil, fmt.Errorf("%w: entry %d is in %s, not %s", ErrEntryNotInFund, entryID, e.FundID, f.ID)
	}
	return ownerList(f, l.holdings(f, func(e Entry) bool { return e.ID > entryID })), nil
}

// History returns a fund's entries in ledger order.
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

// Replay

// holdings replays a fund's entries into a map from holder to units, stopping
// at the first entry where stop returns true. A nil stop replays everything.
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
