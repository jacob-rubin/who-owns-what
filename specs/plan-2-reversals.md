# Plan 2: Reversals

## Goal
Add corrections as reversing entries. Reverse at most once, a reversal can't be reversed, reject if any holding would go negative, and reversing an issuance returns units to the fund.

## Files
- `internal/ledger/ledger.go`, `internal/ledger/errors.go`, `internal/ledger/ledger_test.go`.

## Red tests
**Scenario.** fund-1 with 100 units; inv-1 Alice, inv-2 Bob, inv-3 Carol. Entry 1 issues 60 to Alice, entry 2 transfers 20 from Alice to Bob, entry 3 transfers 15 from Bob to Carol. Holdings start at unissued 40, Alice 40, Bob 5, Carol 15. Run `checkInvariants` after every step.

| Step | Result | Holdings afterward |
|---|---|---|
| `Reverse(2)` | `ErrInsufficientUnits` (Bob holds 5, needs 20), entries unchanged | unissued 40, Alice 40, Bob 5, Carol 15 |
| `Reverse(3)` | entry 4 = `{4, reversal, fund-1, from inv-3, to inv-2, 15, reverses 3}` | unissued 40, Alice 40, Bob 20 |
| `Reverse(2)` | entry 5 = `{5, reversal, fund-1, from inv-2, to inv-1, 20, reverses 2}` | unissued 40, Alice 60 |
| `Reverse(1)` | entry 6 = `{6, reversal, fund-1, from inv-1, to fund-1, 60, reverses 1}` | unissued 100 |

**Rejections.** Run after the scenario. Each asserts the error and unchanged entries.

| Command | Error |
|---|---|
| `Reverse(3)` again | `ErrAlreadyReversed` |
| `Reverse(4)` | `ErrCannotReverseReversal` |
| `Reverse(99)` | `ErrUnknownEntry` |
| `Reverse(0)` | `ErrUnknownEntry` |

## Green notes
- `Reverse(entryID int) (int, error)`. The reversal copies the original's fund and quantity, swaps `from` and `to`, and sets `Reverses` to the original's ID.
- Check `ErrUnknownEntry`, then `ErrCannotReverseReversal`, then `ErrAlreadyReversed`, then the balance.
- The no-transfer-to-fund rule applies to `Transfer` only, so reversing an issuance is allowed.

## Done when
- `go test ./...` passes and `go vet ./...` is clean.
