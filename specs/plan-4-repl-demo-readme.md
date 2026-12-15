# Plan 4: REPL, demo, and README

## Goal
Wrap the ledger in a REPL on stdin, write the Alice / Bob / Carol demo, and write the README. This covers stages 4 and 5.

## Files
- `cmd/ledger/main.go`, `cmd/ledger/main_test.go`.
- `examples/demo.txt` and `examples/demo-output.txt` (the golden output).
- `README.md`.

## Red tests
**REPL cases.** Each runs through `run` with a fixed clock and checks the exact output.

| Input | Output |
|---|---|
| `create-fund Growth 100` | `fund-1` |
| `create-fund Growth Fund 100` | `error: usage: create-fund <name> <total_units>` |
| `issue fund-1 inv-1 ten` | `error: quantity must be a whole number` |
| `frobnicate` | `error: unknown command "frobnicate"` |
| `owners fund-1 --as-of yesterday` | `error: --as-of needs an RFC3339 time, like 2026-01-01T00:00:00Z` |
| `owners fund-1 --as-of 2026-01-01T00:00:00Z --as-of-entry 1` | `error: usage: owners <fund> [--as-of <RFC3339> \| --as-of-entry <id>]` |
| blank line, `# comment` | no output |
| a valid command after an error | runs normally |

**Demo.** `TestDemo` runs `examples/demo.txt` with the clock fixed at 2026-01-01T09:00:00Z and operator "demo", and compares the output to `examples/demo-output.txt`. The demo and its key results:

| Command | Output |
|---|---|
| `create-fund Growth 100` | `fund-1` |
| `create-investor Alice` / `Bob` / `Carol` | `inv-1` / `inv-2` / `inv-3` |
| `issue fund-1 inv-1 60` | `entry 1` |
| `transfer fund-1 inv-1 inv-2 25` | `entry 2` |
| `transfer fund-1 inv-2 inv-3 10` | `entry 3` |
| `owners fund-1` | unissued 40, Alice 35, Bob 15, Carol 10, TOTAL 100 |
| `owners fund-1 --as-of-entry 2` | unissued 40, Alice 35, Bob 25, TOTAL 100 |
| `reverse 2` | `error: insufficient units: inv-2 holds 15 in fund-1, needs 25` |
| `reverse 3` | `entry 4 (reverses 3)` |
| `reverse 2` | `entry 5 (reverses 2)` |
| `owners fund-1` | unissued 40, Alice 60, TOTAL 100 |
| `history fund-1` | entries 1–5 |

## Green notes
- `run(in io.Reader, out io.Writer, l *ledger.Ledger, interactive bool) error`. `main` parses `-operator` (default "unknown"), uses `time.Now`, and sets `interactive` when stdin is a terminal (`os.ModeCharDevice`).
- Read lines with `bufio.Scanner` and split with `strings.Fields`. Names are one word, so an extra word is a usage error. Skip blank lines and lines starting with `#`.
- Interactive input gets a `> ` prompt. Piped input echoes each command as `> <line>`, so the demo output reads as a transcript.
- Output: `create-fund` and `create-investor` print the ID. `issue` and `transfer` print `entry N`. `reverse` prints `entry N (reverses M)`.
- `owners` uses `text/tabwriter` with columns `HOLDER  NAME  UNITS`. The fund's row has the name "unissued", and a `TOTAL` row comes last.
- `history` uses `text/tabwriter` with columns `ID  TYPE  FROM  TO  UNITS  RECORDED_AT  BY  REVERSES`. Times are RFC3339 in UTC, and `REVERSES` is blank except on reversals.
- Errors print `error: <reason>` to stdout, and the loop continues. A read error from stdin goes to stderr and exits 1.
- README: a two-line description linking to `INTENT.md`, the Go prerequisite, build (`go build ./...`), run, test (`go test ./...`), a command reference that says names are one word, and the walkthrough using `examples/demo-output.txt`, with a note that a real run shows the current time in `RECORDED_AT`.

## Done when
- `go test ./...` passes and `go vet ./...` is clean.
- `go run ./cmd/ledger -operator demo < examples/demo.txt` matches `examples/demo-output.txt` apart from timestamps.
- The past-tense claims in INTENT.md sections 4 and 5 are true. If not, flag them to Jacob.
