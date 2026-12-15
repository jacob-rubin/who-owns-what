# who-owns-what

Before writing code, read the spec: `INTENT.md` (what the ledger does and why) and `specs/implementation.md` (layout, command syntax, stages). The exact rules are in `notes/02-data-model-and-invariants.md`.

- Go, standard library only, in memory.
- Work one stage at a time, following its exec plan in `specs/`, red-green-refactor:
  1. Red: write the stage's failing tests and run them to confirm they fail. Stop so Jacob can review the expected values against the rules.
  2. Green: once Jacob approves the tests, write the implementation that makes them pass.
  3. Refactor with the tests still passing, then stop so Jacob can review the diff before the next stage.
- Don't change a decision in `INTENT.md`, `specs/`, or `notes/` without asking Jacob.
