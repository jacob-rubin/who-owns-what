# Section 3: Key decisions (brainstorm decisions)

Working notes from the intent-doc brainstorm. These are the settled decisions, not the final doc text.

## 1. Derive holdings by replaying the ledger, instead of storing balances
- **Chosen:** an append-only ledger is the only state. Holdings are computed by replaying a fund's entries every time. "Owners now" and `--as-of` are the same function.
- **Alternatives:**
  - Store balances and keep an audit log next to them. The log can drift from the balances, and nothing proves it doesn't.
  - Ledger plus a cached balance map, updated with each append. AI suggested this at first; Jacob rejected it as overkill. It creates two representations that must agree.
  - Full event sourcing with projections and snapshots. Replay gets the core benefit without the machinery.
- **Cost accepted:** every command replays that fund's history, which is O(n) in its entries. Fine at take-home scale. This is a "where it breaks first" item, fixed with snapshots.
- **Label:** "append-only ledger, holdings derived by replay." It's event sourcing in spirit, but the doc avoids the term so nobody asks about projections.

## 2. The fund holds its own unissued units
- **Chosen:** at creation the fund holds `total_units`. Issuance is a movement from the fund to an investor.
- **Alternative:** an `issued` counter on the fund, with investors as the only holders. Holder lists are naturally investors-only, but issuance needs its own code path and conservation spans two places (investor holdings + unissued = total).
- **Why:** there's one movement path and one balance check, reversing an issuance is just a reversal, and conservation is a single sum.
- **Cost accepted:** anything that loops over holders must skip the fund. Otherwise investor counts are off, tax documents go to the fund, and pro-rata distributions get split over *total* rather than *issued* units, which is a silent money bug.
- **Mitigation:** holders are marked by kind (`fund-` / `inv-` prefixes), the fund's row is labeled "unissued" in output, and the distribution trap goes in "what comes next."

## 3. Corrections by appending reversing entries
- **Chosen:** a reversal entry points at the original (`reverses`). It is rejected if it would make any holding negative. Each entry can be reversed at most once, and reversals can't be reversed.
- **Alternatives:** edit or delete entries, which destroys the audit trail. Or cascading undo of everything downstream, which is magic, hard to explain to compliance, and a lot of code.
- **Cost accepted:** fixing an old mistake can mean unwinding later trades by hand, in reverse order. It's safe but tedious for operators.

## 4. `--as-of` uses recorded time
- **Chosen:** `owners <fund> --as-of <time>` replays the entries recorded up to that time.
- **Alternatives:** no history query, which loses the brief's distribution and tax use cases. Or an effective date on every entry (bitemporal), which is the most correct but raises backdating questions and doesn't fit in 2 to 3 hours.
- **Cost accepted:** a trade entered late shows up late in history. "Who owned it on March 1" is wrong if a February 28 trade was entered in April. This is a "where it breaks first" item.

## Mentioned elsewhere, not key decisions
- The in-memory REPL vs. a file-backed CLI or an HTTP API is a tooling choice, so it gets one line in scope.
- One unit class per fund vs. share classes is a scope cut, covered in section 1 and "what comes next."
