# Plan 1: Funds, investors, issue, transfer

## Goal
Create the ledger core in `internal/ledger`: funds, investors, issuance, transfers, and owners by replay. Add the `checkInvariants` test helper and the table-driven rule tests. See `notes/02-data-model-and-invariants.md` for the rules.

## Files
- Setup: install Go (`brew install go`), create `go.mod` with module `github.com/jacob-rubin/who-owns-what`, and delete the empty `src/` directory.
- `internal/ledger/ledger.go`: types, constructor, commands, replay.
- `internal/ledger/errors.go`: sentinel errors.
- `internal/ledger/ledger_test.go`: `checkInvariants`, the scenario test, the rule table.

## Red tests
`checkInvariants(t, l, before []Entry)` asserts, using the stored `total_units`:
1. Each fund's holdings (unissued row included) sum to `total_units`.
2. No holding is negative.
3. `before` is a prefix of `l.Entries()`. Each entry is reversed at most once, and no reversal is reversed.
4. `recorded_at` never decreases in ledger order.

Invariant 5 (all-or-nothing) is asserted by the rule table.

**Scenario.** fund-1 "Growth" with 100 units, inv-1 Alice, inv-2 Bob, operator "tester". Run `checkInvariants` after every step and compare holdings to these hard-coded values:

| Step | Returns | Holdings afterward |
|---|---|---|
| `CreateFund("Growth", 100)` | `fund-1` | unissued 100 |
| `CreateInvestor("Alice")`, `CreateInvestor("Bob")` | `inv-1`, `inv-2` | |
| `Issue(fund-1, inv-1, 60)` | entry 1 = `{1, issue, fund-1, from fund-1, to inv-1, 60, clock time, "tester", reverses 0}` | unissued 40, Alice 60 |
| `Transfer(fund-1, inv-1, inv-2, 20)` | entry 2 | unissued 40, Alice 40, Bob 20 |
| `CreateFund("Income", 50)`, `Issue(fund-2, inv-2, 50)` | `fund-2`, entry 3 (entry IDs are global) | fund-2: unissued 0, Bob 50. fund-1 unchanged. |

**Rule table.** The base state for every row is fund-1 (100 units) with Alice holding 60 and Bob holding 0, plus fund-2 (10 units, nothing issued). Each row asserts `errors.Is(err, want)` and that `l.Entries()` is deep-equal to the entries before the command.

| Command | Error |
|---|---|
| `CreateFund("X", 0)` | `ErrInvalidTotalUnits` |
| `CreateFund("X", -5)` | `ErrInvalidTotalUnits` |
| `CreateFund("", 10)` | `ErrEmptyName` |
| `CreateInvestor("")` | `ErrEmptyName` |
| `Issue(fund-9, inv-1, 1)` | `ErrUnknownFund` |
| `Issue(fund-1, inv-9, 1)` | `ErrUnknownInvestor` |
| `Issue(fund-1, inv-1, 0)` | `ErrInvalidQuantity` |
| `Issue(fund-1, inv-1, -1)` | `ErrInvalidQuantity` |
| `Issue(fund-1, inv-2, 41)` | `ErrInsufficientUnits` |
| `Transfer(fund-1, inv-1, inv-1, 10)` | `ErrSelfTransfer` |
| `Transfer(fund-1, inv-1, fund-1, 10)` | `ErrTransferToFund` |
| `Transfer(fund-1, fund-1, inv-2, 10)` | `ErrTransferFromFund` |
| `Transfer(fund-1, inv-1, inv-2, 61)` | `ErrInsufficientUnits` |
| `Transfer(fund-1, inv-2, inv-1, 1)` | `ErrInsufficientUnits` |
| `Transfer(fund-2, inv-1, inv-2, 1)` | `ErrInsufficientUnits` |
| `Transfer(fund-1, inv-9, inv-2, 1)` | `ErrUnknownInvestor` |

**IDs.** After the base state, a failed `CreateFund("X", 0)` doesn't use up an ID: the next successful `CreateFund` returns `fund-3`.

## Green notes
- `New(clock func() time.Time, operator string) *Ledger`
- `CreateFund(name string, totalUnits int) (string, error)`, `CreateInvestor(name string) (string, error)`
- `Issue(fundID, investorID string, qty int) (int, error)`, `Transfer(fundID, from, to string, qty int) (int, error)`
- `Owners(fundID string) ([]Holding, error)`: the fund's unissued row first (always shown), then investors with a non-zero holding in ID order.
- `Entries() []Entry` returns a copy. `Investor(id string) (Investor, bool)` lets the REPL look up names.
- `Holding{Holder string; Units int}`. `Entry{ID int; Type string; FundID, From, To string; Quantity int; RecordedAt time.Time; RecordedBy string; Reverses int}`.
- Holdings are never stored. One replay function folds a fund's entries into holder → units. Each command validates against that replay before appending.
- `ErrInsufficientUnits` is wrapped with detail, e.g. `insufficient units: inv-2 holds 15 in fund-1, needs 25`.
- A transfer to any `fund-` ID returns `ErrTransferToFund`. A transfer from a `fund-` ID returns `ErrTransferFromFund`, because units leave a fund only through `Issue`.

## Done when
- `go test ./...` passes and `go vet ./...` is clean.
