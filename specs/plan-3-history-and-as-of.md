# Plan 3: History and point-in-time owners

## Goal
Add `owners --as-of`, `--as-of-entry`, and `history` to the ledger, tested with the injectable clock.

## Files
- `internal/ledger/ledger.go`, `internal/ledger/errors.go`, `internal/ledger/ledger_test.go`.

## Red tests
**Setup.** A fake clock you set by hand. fund-1 (100 units), fund-2 (10 units), inv-1 Alice, inv-2 Bob. All times are 2026-01-01 UTC.

| Entry | Clock | Command |
|---|---|---|
| 1 | 09:00 | issue 60 of fund-1 to Alice |
| 2 | 10:00 | transfer 20 of fund-1 from Alice to Bob |
| 3 | 11:00 | reverse entry 2 |
| 4 | 12:00 | issue 5 of fund-2 to Bob |

**Point-in-time queries on fund-1.**

| Query | Expected |
|---|---|
| `OwnersAsOf` 08:59 | unissued 100 |
| `OwnersAsOf` 09:00 (inclusive) | unissued 40, Alice 60 |
| `OwnersAsOf` 10:30 | unissued 40, Alice 40, Bob 20 |
| `OwnersAsOf` 11:00 | unissued 40, Alice 60 |
| `OwnersAsOfEntry` 1 | unissued 40, Alice 60 |
| `OwnersAsOfEntry` 2 | unissued 40, Alice 40, Bob 20 |
| `OwnersAsOfEntry` 3 | unissued 40, Alice 60 |
| `OwnersAsOfEntry` 4 | `ErrEntryNotInFund` |
| `OwnersAsOfEntry` 99 | `ErrUnknownEntry` |
| `OwnersAsOf` / `OwnersAsOfEntry` on fund-9 | `ErrUnknownFund` |

**Same instant.** A new ledger where three fund-1 entries share one timestamp (issue 60 to Alice, transfer 20 to Bob, transfer 10 to Bob). `OwnersAsOf` that time shows unissued 40, Alice 30, Bob 30. `OwnersAsOfEntry(1)` shows unissued 40, Alice 60.

**Clock goes backward.** After entry 4, set the clock to 08:00 and issue 1 of fund-1 to Alice. The new entry's `RecordedAt` is 12:00, and `checkInvariants` passes.

**History.** `History(fund-1)` returns entries 1–3 in order with every field as recorded, and leaves out entry 4. A fund with no entries returns an empty list. `History(fund-9)` returns `ErrUnknownFund`.

## Green notes
- `OwnersAsOf(fundID string, t time.Time) ([]Holding, error)`: replays the fund's entries with `RecordedAt <= t`.
- `OwnersAsOfEntry(fundID string, entryID int) ([]Holding, error)`: replays the fund's entries with `ID <= entryID`. The entry must exist and belong to the fund.
- `History(fundID string) ([]Entry, error)`: the fund's entries in ledger order.
- `Owners`, `OwnersAsOf`, and `OwnersAsOfEntry` share the one replay function with different stopping points.
- When appending, `RecordedAt` is the later of the clock and the previous entry's `RecordedAt`, so invariant 4 holds even if the clock goes backward.

## Done when
- `go test ./...` passes and `go vet ./...` is clean.
