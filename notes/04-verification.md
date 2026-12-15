# Section 4: Verification (brainstorm decisions)

Working notes from the intent-doc brainstorm. These are the settled decisions, not the final doc text.

## Rule tests (automated)
- Table-driven Go tests with a row per validation rule: the issue and transfer rules in one table, the reversal rules in a second table after the reversal scenario, and the reversal that would go negative as a scenario step. The rules: negative balance, a reversal that would go negative, double reversal, reversing a reversal, operator transfer to the fund, self-transfer, unknown fund or holder, quantity <= 0, total_units <= 0.
- Each row asserts (1) the specific error, and (2) the ledger is unchanged (same length, same entries). Point (2) proves the all-or-nothing invariant on every rejection.

## Invariant checks (automated)
- One helper, `checkInvariants(t, ledger, before)`, asserts invariants 1–4: per-fund conservation, no negative holdings, append-only with reverse-once, and `recorded_at` never decreasing. The rule tests cover invariant 5 (all-or-nothing).
- It runs after every step of hand-written scenarios. **Scenarios only, no randomized sequences** (Jacob's choice, for determinism).
- Scenario tests also assert **hard-coded expected holdings** (for example Alice = 60, Bob = 40). This gives an oracle independent of the replay function, so a replay bug can't pass its own check. Conservation is checked against `total_units`, which is stored and not derived.
- An injectable clock is used for `--as-of` tests.
- Limitation to state honestly: coverage is limited to the scripted sequences. Randomized or fuzz testing goes in "what comes next."

## By hand
- The Alice / Bob / Carol walkthrough in `examples/demo.txt`: create a fund and investors, issue to Alice, Alice transfers to Bob, Bob transfers to Carol, `owners --as-of-entry` an entry in the middle, a reversal of Alice to Bob that is rejected because Bob already sold, then reversals in the correct order, with `history` shown at the end so the reversal entries are visible.
- Run it with `go run ./cmd/ledger < examples/demo.txt` and read the output. The same script is the README walkthrough.
