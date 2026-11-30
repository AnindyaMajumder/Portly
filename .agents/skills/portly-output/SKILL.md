---
name: portly-output
description: Review checklist for Portly's terminal output, JSON, help and errors. Use after changing internal/cli or anything users see.
---
# Rules
- stdout is data, stderr is diagnostics. `--json` prints exactly one valid document, even on error.
- JSON schema, reason codes and exit codes are frozen within 1.x. Schema first, then `internal/domain/reason.go`, `resources/json.md` and `internal/cli/messages.go`.
- Every error says what to do next.
- Process-derived text is cleaned with `textsafe` and secrets are masked.
- After an output change run `go test ./internal/cli -update` and review every golden file that changed.

# Review method
Build, then run list, lookup, help, bad input, narrow widths, pipes, `NO_COLOR`, `TERM=dumb` and `--json`. Never stop anything you did not start. Check: is the answer visible at a glance, does each error say what to do next, is JSON always one valid document, do help examples work as typed? Report the exact command, the output, and better wording.
