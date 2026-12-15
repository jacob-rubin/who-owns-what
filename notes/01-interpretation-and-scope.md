# Section 1: Interpretation and scope (brainstorm decisions)

Working notes from the intent-doc brainstorm. These are the settled decisions, not the final doc text.

## Framing
- This is a **system of record**, an admin/operator tool, not an investor-facing app.
- It **records** trades that were agreed and signed elsewhere. It does not run, match or price them.
- Callers are operators entering facts. The system's job is to refuse any entry that would make the books wrong.

## In scope
- **Multiple funds.** Each fund has a fixed total number of units.
- **Investors**, created explicitly. The operator enters a name and the system generates the ID.
  - IDs are sequential and predictable (`inv-1`, `inv-2`; funds `fund-1`, ...) so the demo script and tests can refer to them. Funds also get generated IDs.
  - Investors are global: one investor can hold units in several funds, up to 100% of a fund.
  - Issuing or transferring to an investor that doesn't exist is an error.
- **The fund holds its own unissued units.** Issuance is a movement from the fund to an investor, so partial issuance is allowed.
- **Transfers** between investors.
- **Corrections** by appending a reversing entry. Nothing is ever edited or deleted.
- **Ownership view** ("who owns it"): lists every investor's holding plus the fund's own unissued row, so the rows always add up to the total.
- **History view**: `history <fund>` prints the fund's ledger entries (ID, type, from, to, quantity, recorded_at, recorded_by, and what it reverses). This makes "how it got there" visible to an operator.
- **Point-in-time view**: two explicit flags on `owners`, both the same replay with a different stopping point:
  - `owners <fund> --as-of <time>` uses *recorded* time.
  - `owners <fund> --as-of-entry <id>` means "as of right after entry <id>". It is deterministic in the demo and tests (a piped demo records everything in the same instant) and is a natural audit question ("what did the cap table look like before this mistaken transfer?").
- **Operator attribution**: `recorded_by` is set once when the REPL starts (`go run ./cmd/ledger -operator jacob`) and defaults to "unknown".
- Every entry is stamped with a free-text `recorded_by` and a timestamp.
- **Interface**: an interactive shell (REPL) on stdin. The walkthrough runs as `go run ./cmd/ledger -operator demo < examples/demo.txt`. State lives in memory.

## Rules decided so far
- Units are fungible.
- Operators cannot transfer units *to* the fund. Units return to the fund only by reversing an issuance.
- A reversal is rejected if it would make any balance negative. The operator has to undo later entries first, in reverse order.
- An entry can be reversed at most once. A reversal cannot itself be reversed: re-record the original entry instead.

## Out of scope (and why)
Jacob's final list (2026-12-15), in business terms:
- **Running trades.** Finding buyers and sellers and settling sales happen elsewhere. This system only records the result.
- **Pricing and payment.** The ledger records quantities only and has no source of price data.
- **Effective dates.** History uses the time an entry was recorded, not when the trade legally took effect. This is the "where it breaks first" item in section 6.
- **Concurrency.** The shell handles one operator at a time. Simultaneous writers are in section 6.

Covered elsewhere instead of out of scope:
- Share classes: an assumption (one class per fund).
- Distributions and tax documents: in section 3, as the reason the fund's "unissued" row must be skipped.
- Approvals (maker-checker): next step 2 in section 6.
- Persistence, database, HTTP: section 6 and the README ("state lives in memory").
- Auth: not in the doc. `recorded_by` gives attribution without access control.

## Build notes that come from this
- Use an injectable clock so `--as-of` can be tested without real time passing.
- Use sequential IDs so scripted runs are deterministic.
