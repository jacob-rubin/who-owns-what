# Implementation spec

This is the implementation side of the spec: constraints, layout, command syntax, and stages. `INTENT.md` covers what the ledger does and why. The exact rules are in `notes/02-data-model-and-invariants.md`, and the testing approach is in `notes/04-verification.md`. Where something here is proposed rather than decided, change it with Jacob, not silently.

## Constraints
- Go, standard library only. No database, no HTTP. Everything is in memory.
- Generated IDs are sequential: `fund-1`, `inv-1`. Ledger entry IDs are integers starting at 1, global across funds.
- Inject the clock into the ledger, so tests control `recorded_at`.

## Layout
- `internal/ledger/`: all domain rules and the replay. No I/O. This is where the tests live.
- `cmd/ledger/`: the REPL. It reads commands line by line from stdin, prints results, and on error prints `error: <reason>` and continues. The `-operator <name>` flag sets `recorded_by` (default "unknown").
- `examples/demo.txt`: the Alice / Bob / Carol walkthrough, also used in the README.

## Command syntax (proposed)
```
create-fund <name> <total_units>         → prints fund id (fund-1)
create-investor <name>                   → prints investor id (inv-1)
issue <fund> <investor> <qty>            → prints entry id
transfer <fund> <from> <to> <qty>        → prints entry id
reverse <entry_id>                       → prints entry id of the reversal
owners <fund> [--as-of <RFC3339> | --as-of-entry <id>]
history <fund>
```
- Names containing spaces should be quoted or kept to one word. Pick one approach and document it in the README.
- `owners` lists every holder, with the fund's own row labeled "unissued", and the rows sum to `total_units`.

## Stages
Build in this order. `AGENTS.md` describes the workflow for each stage. Each stage has an exec plan in `specs/plan-N-*.md`; stages 4 and 5 share plan 4.
1. Funds, investors, issue, transfer, and the `checkInvariants` helper. Table-driven rule tests assert the specific error and an unchanged ledger.
2. Reversals: reverse at most once, a reversal can't be reversed, reject if any holding would go negative, and reversing an issuance returns units to the fund.
3. `owners --as-of`, `--as-of-entry`, and `history`, using the injectable clock.
4. The REPL in `cmd/ledger` and `examples/demo.txt`. Run it: `go run ./cmd/ledger -operator demo < examples/demo.txt`.
5. The README: build, run, test (`go test ./...`), and the walkthrough with its output.

## Done when
- `go test ./...` passes and `go vet ./...` is clean.
- The demo runs end to end with one command.
- The past-tense claims in INTENT.md sections 4 and 5 are actually true. If not, flag them to Jacob.
