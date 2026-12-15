# Intent Document

## 1. Interpretation and scope

This is a **system of record**, not an investor-facing app. Trades are agreed and signed elsewhere; operators *record* them here, and the system refuses any entry that would make the books wrong. It must answer "who owns what," now and at a past point, with an auditable account of how it got there.

**In scope:** setting up funds and investors; recording units sold by a fund and units changing hands between investors; correcting a mistaken record without erasing it; answering who owns a fund today or at an earlier point, and how it got there; knowing who recorded each change and when.

**Assumptions:** each fund has a fixed number of identical, whole units of a single class; units the fund hasn't sold yet still belong to the fund; an investor can own units in several funds; for historical ownership, a change counts from the time it is recorded.

**Out of scope:** running trades (finding buyers and sellers, settling sales); pricing and payment (as only quantities are recorded); effective dates (when a trade legally took effect, not when it was recorded); concurrency (several operators recording at once).

## 2. Data model and invariants

| Record | Fields | Meaning |
| --- | --- | --- |
| Fund | `id`, `name`, `total_units` | A fixed supply of units, all unissued at creation. |
| Investor | `id`, `name` | Can own units in any fund; names may repeat. |
| Entry | `id`, `type`, `fund_id`, `from`, `to`, `quantity`, `recorded_at`, `recorded_by`, `reversed_entry_id` | One movement of units from one fund.  |

An `issue` moves units from the fund to an investor, a `transfer` between investors, and a `reversal` from the original recipient back to the sender, with `reversed_entry_id` naming the original entry.

**The ledger is append-only:** entries are never edited or deleted, and holdings are never stored. To derive them, replay a fund's entries in order, subtracting from each sender and adding to each recipient; the fund's remainder is "unissued." `--as-of` stops at a recorded time (inclusive) and `--as-of-entry` after a named entry of that fund.

**Invariants**:

1. **Conservation:** for each fund, holdings (including the unissued row) sum to exactly `total_units`.
2. No holding is ever negative.
3. The ledger is append-only. Entries are never edited or deleted, and each entry is reversed at most once.
4. `recorded_at` never decreases in ledger order, which `--as-of` relies on.
5. Every command is all-or-nothing: a rejected command leaves the ledger unchanged.

**Validation rules** (checks that protect the invariants): names are non-empty and quantities positive; the fund and both holders must exist; no self-transfers; transfers can't move units out of a fund (that's an issuance) or into one, so units return only by reversing an issuance; a reversal can't be reversed, and is rejected if it would make a holding negative.

## 3. Key decisions

**Derive holdings by replay instead of storing balances.** Stored balances with an audit log beside them can drift apart, with nothing proving they agree; full event sourcing (projections, snapshots) is more machinery than this needs. Replay gives one source of truth, and point-in-time queries come free. *Cost:* each query replays the shared ledger, O(n) in entries across all funds, until snapshots are added.

**The fund holds its unissued units.** The alternative was an `issued` counter. As a holder, the fund makes issuance the same movement as a transfer, reversing an issuance an ordinary reversal, and conservation one sum. *Cost:* anything looping over holders (investor counts, tax documents, pro-rata distributions) must skip the fund's "unissued" row, or a distribution gets split over total rather than issued units.

**Corrections are reversing entries.** Editing or deleting entries destroys the audit trail; a cascading undo is hard to explain to compliance. A reversal points at the original and is rejected if it would make a balance negative. If A sends B 20 units and B passes 15 to C, reversing A's transfer fails until B's is reversed. *Cost:* fixing an old mistake can mean unwinding later trades by hand.

**Point-in-time queries use recorded time.** Distributions go to holders on a record date and tax documents use year-end holdings, so past ownership matters. Storing an effective date per entry instead would bring backdating rules beyond this scope. *Cost:* a trade entered late appears late in history (see §6). `--as-of-entry` gives a deterministic stopping point for audits, tests and the demo.

## 4. Verification

- **Rule tests:** table-driven tests run each rejected command and check the specific error and that entries are unchanged (failed creations also must not use up an ID).
- **Invariant checks:** a `checkInvariants` helper asserts invariants 1–4 at checkpoints in hand-written scenarios, and the rule tests cover invariant 5. Because the helper shares the replay code, scenarios also assert **hard-coded expected holdings** (e.g., Alice 40, Bob 20, unissued 40) as an independent check. An injectable clock makes time-based tests deterministic.
- **By hand:** I ran the README walkthrough (`examples/demo.txt`) and checked its output: a corrected duplicate transfer, two refused commands that change nothing, and an `--as-of-entry` view. A test pins that output.
- **Limitation:** coverage is limited to scripted sequences; I chose readable, hand-verified scenarios over randomized testing to fit the time box.

## 5. AI usage

Before writing code, I used Claude as a design sparring partner: it challenged my answers and offered options, and I made the decisions. It was most useful for edge cases: undoing a transfer whose units were already sold on, a conflict between "no transfers to the fund" and reversing an issuance, and an in-memory CLI losing its state between runs. I overrode it on a balance cache (unnecessary), IDs (generated, not operator-typed) and testing (scenarios, not randomized), and corrected it when it misread "units tied to their fund" as share classes. For the code I worked red-green-refactor in stages: AI wrote failing tests, I checked their expected values against these rules before any implementation existed, and I reviewed every diff.

## 6. What comes next

**Where it breaks first: messy corrections.** Reversing a whole entry is the only fix. A wrong quantity can't be reversed once some of those units have been resold, so the operator must unwind the later trades first. A duplicate investor (names can repeat) splits holdings across two IDs with no way to merge them, and creating a fund or investor isn't recorded in the ledger at all. Operators will patch these with fake transfers, which quietly breaks the promise that the trail shows how ownership really got there.

**Next, in order:**

1. Richer corrections as ledger entries: amending a quantity, merging duplicate investors, and recording fund and investor setup.
2. Effective dates (bitemporal): `--as-of` replays by *recorded* time, so a February trade entered in April makes "who owned this on March 1" wrong. This needs explicit rules for backdated entries.
3. Approvals (maker-checker), so no single operator can record a trade alone.
4. Persistence and concurrency: the shell is single-threaded by design, but as a service two writers could both pass validation against the same balance and oversell, which needs a database with transactions or optimistic locking.
