# Agent Rules

## CPU-SAFE RULES
- Never run locally: load, soak, E2E, browser, a11y or Redis drills, the full test suite, or `-race` across all packages.
- Run only the tests for the code you changed, one command at a time, e.g.:
  `GOMAXPROCS=2 nice -n 19 go test -p 1 ./internal/store -run <TestName> -count=1`
- Anything heavier goes to CI. Mark it `NOT VERIFIED` until it has really run.

## WORK RULES
- Do not commit, push or deploy without explicit user approval.
- Never weaken or delete tests. Never claim something passed without real output.
