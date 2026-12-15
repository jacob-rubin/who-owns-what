# Section 6: What comes next (brainstorm decisions)

Working notes from the intent-doc brainstorm. These are the settled decisions, not the final doc text.

## Where it breaks first: effective dates
- `--as-of` replays by *recorded* time. A trade entered late shows up late in history, so "who owned fund-1 on March 1" can silently return the wrong holders.
- That is exactly the question behind distributions (record dates) and tax documents (year-end), which the brief names as the reason ownership matters.
- It's a correctness failure, not a missing feature, and none of the tests would catch it, because they test the recorded-time behavior the system promises.

## Build next, in order
(The order is proposed; Jacob confirmed the items.)
1. **Effective dates (bitemporal).** Store both when a trade legally happened and when it was recorded. Decide the rules for backdated entries, which can invalidate later balances.
2. **Approvals (maker-checker).** Today one operator can record anything. A second person should approve each entry before it counts.
3. **Concurrency and persistence.** Stated plainly: the REPL is single-threaded by design, so nothing runs concurrently today. As a service, two writers could both pass validation against the same balance and oversell. The fix is a database with transactions or optimistic locking, which also brings persistence (everything is lost on exit today).

## Also worth a line
- Replay cost is O(n) per command; fix with snapshots.
- The distribution trap: holder loops must skip the fund row, and pro-rata uses issued units, not total.
- Atomic multi-leg trades, share classes, randomized or fuzz testing of invariants.
