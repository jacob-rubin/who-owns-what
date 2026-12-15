package ledger

import "errors"

// Sentinel errors returned by ledger commands. Callers match them with errors.Is;
// some are wrapped with detail (for example ErrInsufficientUnits).
var (
	ErrEmptyName         = errors.New("name must not be empty")
	ErrInvalidTotalUnits = errors.New("total units must be greater than 0")
	ErrInvalidQuantity   = errors.New("quantity must be greater than 0")
	ErrUnknownFund       = errors.New("unknown fund")
	ErrUnknownInvestor   = errors.New("unknown investor")
	ErrSelfTransfer      = errors.New("cannot transfer to the same holder")
	ErrTransferToFund    = errors.New("cannot transfer units to a fund; reverse the issuance instead")
	ErrTransferFromFund  = errors.New("cannot transfer units out of a fund; use issue")
	ErrInsufficientUnits = errors.New("insufficient units")

	ErrUnknownEntry          = errors.New("unknown entry")
	ErrEntryNotInFund        = errors.New("entry is not in this fund")
	ErrCannotReverseReversal = errors.New("a reversal cannot be reversed; re-record the original entry instead")
	ErrAlreadyReversed       = errors.New("entry has already been reversed")
)
