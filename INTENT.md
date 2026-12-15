# who-owns-what: Intent Document

## 1. Interpretation and scope

This is a **system of record**, not an investor-facing app. Trades are agreed and signed elsewhere. Operators *record* them here, and the system refuses any entry that would make the books wrong. It must answer "who owns what," now and at a past point, along with an auditable account of how it got there.

**In scope.** Multiple funds with fixed unit counts. Investors are global and can hold units in many funds. Actions: issuance, transfers and reversals. Views: current ownership, ownership at a point in time, and ledger history. The interface is an in-memory interactive shell (REPL) on stdin, so the walkthrough runs as one command: `go run ./cmd/ledger -operator demo < examples/demo.txt`.

**Assumptions.**
- Units are fungible within a fund: every unit of a fund is identical, and there is one class per fund. Units are whole numbers.
- Price isn't modeled. The ledger records quantity only, and payment is a different system's job.
- There is no auth, but every entry records who entered it (`recorded_by`, set once per session with `-operator`) and when (`recorded_at`).
- IDs are generated and sequential (`fund-1`, `inv-1`), so scripted runs are deterministic. Investor names may repeat.

**Out of scope.** Price and cost basis, auth and approvals, persistence, a database, an HTTP API, share classes, and effective-dated trades (see §6).

## 2. Data model and invariants

- **Fund**: `id`, `name`, `total_units` (> 0, fixed at creation).
- **Investor**: `id`, `name`.
- **Entry** (append-only): `id`, `type` (issue | transfer | reversal), `fund_id`, `from`, `to`, `quantity` (> 0), `recorded_at`, `recorded_by`, `reverses` (on reversals only).

The fund holds its own unissued units, so an issuance is a movement whose `from` is the fund. Each entry moves one quantity of one fund between two holders. **Holdings are never stored.** They are derived by replaying a fund's entries into (holder → quantity). "Owners now," `--as-of <time>` and `--as-of-entry <id>` are the same replay with different stopping points.

**Invariants** (true of the state at all times):
1. **Conservation:** for each fund, holdings (including the fund's unissued row) sum to exactly `total_units`.
2. No holding is ever negative.
3. The ledger is append-only. Entries are never edited or deleted, and each entry is reversed at most once.
4. `recorded_at` never decreases in ledger order, which `--as-of` relies on.
5. Every command is all-or-nothing: a rejected command leaves the ledger unchanged.

**Validation rules** (command checks that protect the invariants): the fund and both holders must exist; no self-transfers; operators can't transfer units *to* the fund, so units return to it only by reversing an issuance; a reversal can't be reversed; a reversal that would make any holding negative is rejected.

## 3. Key decisions

**Derive holdings by replay instead of storing balances.** Stored balances with an audit log next to them can drift apart, with nothing to prove they agree. Full event sourcing with projections and snapshots is more machinery than this needs. With replay there is exactly one source of truth, and point-in-time queries come for free. *Cost:* every command replays the fund's history, which is O(n) in its entries.

**The fund holds its unissued units.** The alternative was an `issued` counter on the fund. With the fund as a holder, issuance uses the same path as a transfer, reversing an issuance is an ordinary reversal, and conservation is one sum. *Cost:* the fund appears in holder lists. Anything that loops over holders (investor counts, tax documents, pro-rata distributions) must skip it, or it will, for example, split a distribution over total units instead of issued units. That row is labeled "unissued" in the output.

**Corrections are reversing entries.** Editing or deleting entries destroys the audit trail, and a cascading undo is hard to explain to compliance. A reversal points at the original entry, and it is rejected if it would make any balance negative. For example, if A→B was followed by B→C, the operator must reverse B→C first. *Cost:* correcting an old mistake can mean unwinding later trades by hand.

**Point-in-time queries use recorded time.** Distributions go to holders on a record date and tax documents use year-end holdings, so ownership in the past matters. The alternatives were no history query, or storing an effective date on every entry, which raises backdating rules that don't fit this scope. *Cost:* a trade entered late appears late in history (see §6). `--as-of-entry` gives a deterministic stopping point for audits ("the cap table just before this entry"), for tests, and for the demo.

## 4. Verification

- **Rule tests:** a table-driven Go test with one row per validation rule. Each row asserts the specific error and that the ledger is unchanged afterward (same length, same entries), which checks invariant 5 on every rejection.
- **Invariant checks:** a `checkInvariants` helper asserts invariants 1–4 after every step of hand-written scenarios, and the rule tests cover invariant 5. Because the helper uses the same replay code as the system, scenarios also assert **hard-coded expected holdings** (e.g., Alice = 60, Bob = 40) as an independent check, and conservation is checked against the stored `total_units`. An injectable clock makes the time-based tests deterministic.
- **By hand:** `examples/demo.txt` (also the README walkthrough) issues to Alice, transfers Alice→Bob and then Bob→Carol, queries `--as-of-entry` partway through, attempts a reversal of Alice→Bob that is rejected because Bob already sold, then reverses in the correct order and prints `history`. I ran it and read the output.
- **Limitation:** coverage is limited to scripted sequences. I chose readable, hand-verified scenarios over randomized sequence testing to fit the time box.

## 5. AI usage

Before writing code, I used Claude as a design sparring partner: it challenged my answers and offered options, and I made the decisions. It was most useful for edge cases. It caught the problem of undoing a transfer whose units were already sold on, a conflict between "no transfers to the fund" and reversing an issuance, and the fact that an in-memory CLI loses its state between runs. I overrode it on a balance cache (I rejected it as unnecessary), on IDs (I chose generated over operator-typed), and on testing (I chose scenarios over randomized tests). I also corrected it when it misread my "units tied to their fund" as share classes. For the code I worked red-green-refactor in stages. AI wrote the failing tests first, I checked their expected values against the rules above before any implementation existed, and I reviewed each implementation diff.

## 6. What comes next

**Where it breaks first: effective dates.** `--as-of` replays by *recorded* time, so a February trade entered in April makes "who owned this on March 1" silently wrong. That is exactly the question behind distributions and tax documents, and no current test would catch it, because the tests check the recorded-time behavior the system promises.

**Next, in order:**
1. Effective dates (bitemporal), with explicit rules for backdated entries.
2. Approvals (maker-checker), so that no single operator can record a trade alone.
3. Persistence and concurrency. The REPL is single-threaded by design. As a service, two writers could both pass validation against the same balance and oversell. The fix is a database with transactions or optimistic locking.

Also: snapshots once replay cost matters, atomic multi-leg trades, share classes, and randomized or fuzz testing of the invariants.
