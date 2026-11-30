---
name: verify
description: Verify a Portly change end to end. Use before saying a change works or before committing.
---
1. `make check`. Fix failures, never skip tests.
2. Stop path, discovery or docker touched: `make e2e`, and `make docker-test` for docker.
3. OS-specific files touched: `make cross`.
4. Output touched: `go test ./internal/cli -update`, then review the golden diffs.
5. Run `bin/portly` and compare with `ss -ltn` (Linux), `lsof -nP -iTCP -sTCP:LISTEN` (macOS) or `netstat -ano` (Windows). To test stop, start your own throwaway server and stop only that.
6. Report what ran, real numbers, and what could not be verified on this machine (other OSes, ARM).
