# Section 5: AI usage (brainstorm notes, from the actual conversation)

Working notes from the intent-doc brainstorm. They record what actually happened; Jacob picks what goes in the doc.

## How it was used
- Claude was used as a sparring partner for the design, not as a writer. Jacob set the rules: ask one or two questions at a time, challenge assumptions, give options with trade-offs, and write nothing until he says so.
- Jacob gave the answers and made the decisions. AI pushed back, offered alternatives, and recorded the decisions as notes.

## Where AI helped
- **Framing.** It caught that Jacob's first answers contradicted each other ("for buyers and sellers" vs. "an admin tool") and tied the framing to the brief's wording: a system of record that *records* trades and doesn't run them.
- **Edge cases in undo.** With A→B and then B→C, reversing A→B would make B negative. This led to "reject reversals that would go negative," "reverse at most once," and "no reversing a reversal."
- **Rule conflicts.** "No transfers to the fund" would have blocked reversing an issuance. Resolved as: units return to the fund only by reversing an issuance.
- **Build-feasibility traps.** An in-memory CLI loses its state between commands, which is why the interface became a REPL on stdin. It also pointed out that `--as-of` needs an injectable clock to be testable, and that the IDs need to be predictable for scripted runs.
- **Concepts explained on request.** The difference between event sourcing and an append-only ledger. Why point-in-time ownership matters (distribution record dates, year-end tax documents). The recorded-time vs. effective-time gap.
- **Data model and invariants.** It used from/to instead of buyer/seller, added the `reverses` field, split invariants from validation rules, and added the missing conservation invariant (per-fund holdings sum to `total_units`) and the "recorded_at never decreases" rule.
- **Costs of decisions.** It spelled out the cost of the fund holding its own units: holder loops must skip the fund, or distributions are split over total rather than issued units.
- **Testing weak spots.** The invariant checker uses the same replay function as the code under test, so hard-coded expected holdings are needed as an independent check.

## Where Jacob overrode or corrected it
- **Cache.** AI proposed an append-only ledger plus a cached balance map. Jacob asked why a cache was needed at all and rejected it as overkill. Holdings are derived by replay, which removed an invariant and simplified `--as-of`.
- **Generated IDs.** AI recommended operator-typed investor IDs for readable demo scripts. Jacob chose operator-entered names with system-generated IDs. AI then adapted: the IDs should be sequential so scripts stay deterministic.
- **Units per fund.** AI misread Jacob's "shares with an identifier" as share classes and argued against them. Jacob clarified that he meant units must be tied to the fund they came from, which `fund_id` on each entry already covers. (Wording caution: units are fungible *within* a fund. Avoid "not everything is fungible," which contradicts section 2.)
- **Test strategy.** AI recommended seeded random sequence tests. Jacob chose hand-written scenarios only. AI pointed out that seeded tests are deterministic too, so the honest reason is time vs. coverage. Jacob kept his choice with that justification.
- **Pacing.** AI pressed to settle the storage design (history as source of truth vs. balances plus a log) during the scope discussion. Jacob deferred it until the data model section, where he made the call. (Minor.)
- **Scope beyond AI's minimal suggestions.** Jacob chose multiple funds and an explicit "create investor" command.

## Code
- Plan: AI writes an execution plan for each part of the code. Jacob reviews it, and AI executes it in stages.
- Checking AI code: red-green-refactor at each stage. AI writes the failing tests first. Jacob reviews them, checking the expected values against the section 2 rules and invariants, and confirms they fail (red). Only then does AI write the implementation (green), followed by a refactor. Jacob also reads the implementation diff so he can explain any line.
- Add real corrections from the build here as they happen.
