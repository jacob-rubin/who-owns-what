# Section 2: Data model and invariants (brainstorm decisions)

Working notes from the intent-doc brainstorm. These are the settled decisions, not the final doc text.

## Vocabulary
- Use the brief's word, **units**, not "shares."
- Use **from/to**, not buyer/seller. The ledger doesn't model sales or price.

## Entities
- **Fund**: `id` (generated, `fund-1`, ...), `name`, `total_units` (a whole number > 0, fixed at creation).
- **Investor**: `id` (generated, `inv-1`, ...), `name`. Names may repeat. Investors are global and can hold units in many funds.
- **Entry** (ledger row): `id` (sequential), `type` (issue | transfer | reversal), `fund_id`, `from`, `to`, `quantity` (whole number > 0), `recorded_at`, `recorded_by`, `reverses` (the ID of the reversed entry, on reversals only).
  - One entry covers exactly one fund, one from, one to and one quantity.
  - An issuance has `from` = the fund. The prefixed IDs tell fund holders apart from investor holders.
  - Moving units in two funds means two independent entries. Atomic multi-leg trades go in "what comes next."
- **Holdings**: derived, never stored. They are computed by replaying the fund's ledger entries, as (fund, holder) → quantity. "Owners now" and `--as-of` are the same replay, stopping at now or at the given time.
- There is no separate Share entity. The Fund is the "type of unit," and `fund_id` on each entry says which fund's units moved.
- Units are fungible within a fund. Assume a single class; share classes go in "what comes next."

## Invariants (always true of the state)
1. For each fund, the sum of holdings (including the fund's own unissued row) equals `total_units`. This is conservation.
2. No holding is ever negative.
3. The ledger is append-only: entries are never edited or deleted, and each entry is reversed at most once.
4. `recorded_at` never decreases in ledger order. The `--as-of` query depends on this.
5. Every command is all-or-nothing: if it fails, nothing in the state changes.

## Validation rules (checks on commands)
- `quantity` and `total_units` are whole numbers > 0.
- The fund and both holders must exist.
- Transfers to yourself (`from == to`) are rejected.
- No operator-entered transfer may send units to the fund. Units return to the fund only by reversing an issuance.
- A reversal cannot itself be reversed.
- A reversal is rejected if it would make any holding negative.
