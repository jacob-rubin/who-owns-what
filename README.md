# who-owns-what

An in-memory system of record for fund ownership: operators record issuances, transfers and reversals, and the ledger answers who owns what, now or at a past point, with the full history behind it. [INTENT.md](INTENT.md) explains the design and its trade-offs.

## Requirements

Go 1.22 or later. There are no other dependencies; the code uses only the standard library.

## Build, run, test

```sh
go build ./...
go run ./cmd/ledger -operator demo < examples/demo.txt   # the walkthrough below
go run ./cmd/ledger -operator jacob                      # interactive shell; Ctrl-D to quit
go test ./...
```

`-operator` sets `recorded_by` on every entry in the session (default `unknown`). State lives in memory and is gone when the program exits.

## Commands

| Command | Prints |
|---|---|
| `create-fund <name> <total_units>` | the fund ID, like `fund-1` |
| `create-investor <name>` | the investor ID, like `inv-1` |
| `issue <fund_id> <investor_id> <qty>` | `entry N` |
| `transfer <fund_id> <from_investor_id> <to_investor_id> <qty>` | `entry N` |
| `reverse <entry_id>` | `entry N (reverses M)` |
| `owners <fund_id> [--as-of <RFC3339> \| --as-of-entry <entry_id>]` | holdings, with the fund's unissued row and a total |
| `history <fund_id>` | the fund's entries in order |

Funds and investors are referred to by the IDs that `create-fund` and `create-investor` print, since names can repeat: `issue Growth Alice 10` fails with `error: unknown fund: Growth`.

Names are one word: `create-investor Alice` works and `create-investor Alice Smith` is a usage error. Quantities and unit counts are whole numbers greater than 0. Blank lines and lines starting with `#` are ignored. A rejected command prints `error: <reason>` and changes nothing.

## Walkthrough

In [the demo](examples/demo.txt), Alice sells Bob 20 Growth units and buys 15 Income units from Carol. The operator accidentally records Carol’s transfer twice and corrects the duplicate with one reversal. Two mistaken commands are then refused without changing anything: reversing the duplicate a second time, and a transfer of more Growth units than Bob holds. Compare the final ownership tables for Growth and Income, then look back at Income after entry 3, before Alice bought in.

```
> create-fund Growth 100
fund-1
> create-fund Income 200
fund-2
> create-investor Alice
inv-1
> create-investor Bob
inv-2
> create-investor Carol
inv-3
> issue fund-1 inv-1 60
entry 1
> issue fund-2 inv-2 80
entry 2
> issue fund-2 inv-3 60
entry 3
> transfer fund-1 inv-1 inv-2 20
entry 4
> transfer fund-2 inv-3 inv-1 15
entry 5
> transfer fund-2 inv-3 inv-1 15
entry 6
> reverse 6
entry 7 (reverses 6)
> reverse 6
error: entry has already been reversed: entry 6 was reversed by entry 7
> transfer fund-1 inv-2 inv-3 25
error: insufficient units: inv-2 holds 20 in fund-1, needs 25
> owners fund-1
HOLDER  NAME      UNITS
fund-1  unissued  40
inv-1   Alice     40
inv-2   Bob       20
TOTAL             100
> owners fund-2
HOLDER  NAME      UNITS
fund-2  unissued  60
inv-1   Alice     15
inv-2   Bob       80
inv-3   Carol     45
TOTAL             200
> owners fund-2 --as-of-entry 3
HOLDER  NAME      UNITS
fund-2  unissued  60
inv-2   Bob       80
inv-3   Carol     60
TOTAL             200
> history fund-2
ID  TYPE      FROM    TO     UNITS  RECORDED_AT           BY    REVERSED_ENTRY_ID
2   issue     fund-2  inv-2  80     2026-01-01T09:00:00Z  demo
3   issue     fund-2  inv-3  60     2026-01-01T09:00:00Z  demo
5   transfer  inv-3   inv-1  15     2026-01-01T09:00:00Z  demo
6   transfer  inv-3   inv-1  15     2026-01-01T09:00:00Z  demo
7   reversal  inv-1   inv-3  15     2026-01-01T09:00:00Z  demo  6
```

This output is [examples/demo-output.txt](examples/demo-output.txt), which `go test ./...` checks with the clock fixed at 2026-01-01T09:00:00Z. A real run shows the current time in `RECORDED_AT`.
