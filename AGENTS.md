# AGENTS.md

Instructions for anyone working on Portly: people, and coding agents of any kind. Read this file first.

Portly is a zero-config CLI that shows what uses local TCP and UDP ports, which project owns each one, and stops the owner safely. It is a production tool. A wrong stop ends someone else's process, so safety rules come before features.

## Setup and commands

You need Go 1.27.4 or later, `make`, and a C compiler such as gcc for the race detector. Docker is only needed for the container tests.

- `make hooks` turns on the repository's git hooks once per clone (commit subject check, `make check` before code commits)
- `make build` builds `bin/portly`
- `make check` is the quick gate: format, vet for every OS, architecture rules, unit tests with `-race`, build
- `make check-all` adds staticcheck, govulncheck, fuzzing, e2e, Docker, distro and performance tests
- `go test ./internal/modules/stopper -run TestRefusals/shared_by_strangers -v` runs one test
- `make help` lists every target

[CONTRIBUTING.md](CONTRIBUTING.md) has the code layout, the test matrix and recipes. [resources/ARCHITECTURE.md](resources/ARCHITECTURE.md) is the design and its reasons. Read it before changing behaviour. When a change alters the design, update it in the same commit: the current design and why, not its history.

## Project map

Read this before exploring. It is enough to find the right file for most changes.

**Commands users run:** `portly` lists listening TCP ports and bound UDP endpoints. `portly 8000` or `portly 8000/udp` inspects ports. `portly stop 8000` shows the exact targets, asks, then stops gracefully; `--yes` skips the prompt, `--force` may kill after a failed graceful stop, `--expect <plan id>` stops only the targets inspected earlier. `portly update` replaces the binary. `--json` works on every command.

**Layers**, imports pointing down only:

| Path | Job | Start reading at |
|---|---|---|
| `cmd/portly/` | wires modules, sets the exit status | `main.go` |
| `internal/cli/` | Cobra commands, table and detail rendering, JSON document, prompts, error messages | `cli.go`, `stop.go`, `messages.go`, golden files in `testdata/` |
| `internal/app/` | use cases: `List`, `Inspect`, `Plan` and `Execute` a stop, `CheckUpdate` and `Update`; the only place modules meet | `report.go`, `stop.go`, `app.go` |
| `internal/domain/` | types, identity comparison, reason codes and exit statuses, pure rules; imports no Portly code | `stop.go`, `identity.go`, `reason.go` |
| `internal/modules/discovery/` | sockets and processes per OS: `/proc` on Linux, `lsof` and `netstat` on macOS, IP Helper on Windows | `source_<os>.go`, `*_parse.go` |
| `internal/modules/project/` | which project a process belongs to, from manifests, with evidence and confidence | `detect.go` |
| `internal/modules/docker/` | stdlib client for the local Docker and Podman API | `list.go`, `stop.go`, `endpoint.go` |
| `internal/modules/stopper/` | pure stop policy (`Decide`), revalidation, executors per OS, verification, plan id, evidence gates | `policy.go`, `run.go`, `verify.go`, `gate_<os>.go` |
| `internal/modules/updater/` | finds, verifies and installs releases | `updater.go` |
| `internal/platform/textsafe/` | `Clean` strips terminal escapes, `MaskArgs` hides secrets | `textsafe.go` |
| `tests/arch/` | layer, library, signal-call and comment rules as tests | `rules.go` |
| `tests/e2e/` | real listeners and real stops of servers the tests start, Docker, gates, budgets | `stop_test.go` |
| `schema/portly.v1.schema.json` | the frozen JSON contract | |

**Stop path:** `cli` parses ports into a `domain.StopRequest` → `app.Plan` takes a `Snapshot` and asks `stopper.Decide`, which returns a `domain.StopPlan` of `StopTarget`s and refusals, grouped by target → `cli` shows the targets, other affected endpoints and child processes, and asks → `app.Execute` calls `stopper.Run` per target, which pins the process, takes a new snapshot, decides again, compares with the plan, re-reads identity and socket, checks the pin is alive, signals, then verifies → each target ends in a `domain.Outcome` (`stopped`, `draining`, `still_listening`, `restarted`, `taken_over`, `pending`, `unknown`).

**Words used in the code:**
- *Snapshot*: one view of sockets and processes, with completeness per endpoint (`complete`, `partial`, `unavailable`).
- *Process, socket and ownership identity* are separate. A port number alone identifies none of them.
- *Family*: a verified parent and workers sharing one socket (gunicorn, node cluster). *Reloader*: a parent that restarts its child (Django, Flask).
- *Forwarder*: a process that relays a port for something else (docker-proxy, rootlessport, sshd, VM managers). Always refused.
- *Supervised*: restarted by systemd, launchd or a process manager. Refused.
- *Pin*: a handle (pidfd on Linux) that keeps the process identity fixed until the signal.
- *Approval*: single-use `domain.Approval`; only `stopper` creates one.
- *Plan id*: hash of the targets, checked by `--expect`.
- *Evidence gate*: stop is enabled on an OS only after real-server tests passed there (`gate_<os>.go`, `make gate`). The `portly_evidence` build tag opens gates for tests only and is never released.
- *Reason code*: stable refusal name in `domain/reason.go`, mapped to an exit status.

**Exit statuses:** 0 ok (a free port too), 1 internal error, 2 bad usage, 3 nothing listening, 4 permission denied or owner unresolved, 5 refused, 6 confirmation required or cancelled, 7 signalled but not `stopped`, 8 several ports with different outcomes.

**Platforms:** Linux amd64 and arm64 stop native processes and Docker containers. macOS and Windows stop single owners; Windows has no graceful stop, so only `--force` ends a process there. Podman is list only everywhere.

## Playbooks

Load the playbook before the work, not after. Each is a plain markdown file in [Agent Skills](https://agentskills.io) format.

| Before you | Read |
|---|---|
| touch stop, discovery, docker, project, textsafe or any parser, file open, exec or signal | [.agents/skills/portly-security](.agents/skills/portly-security/SKILL.md) |
| add a package, file, interface, dependency, command or OS-specific code | [.agents/skills/portly-architecture](.agents/skills/portly-architecture/SKILL.md) |
| edit `_linux`, `_darwin`, `_windows` or `_unix` files | [.agents/skills/portly-platform](.agents/skills/portly-platform/SKILL.md) |
| change terminal output, JSON, help or errors | [.agents/skills/portly-output](.agents/skills/portly-output/SKILL.md) |
| say a change works, or commit it | [.agents/skills/verify](.agents/skills/verify/SKILL.md) |
| prepare a release | [.agents/skills/release-check](.agents/skills/release-check/SKILL.md) |

The security, architecture, platform and output playbooks end with a review method. Run it on your own change before you hand it over. If your tool can start a separate reviewer, give it the playbook and the diff, not your conclusions.

## Scope
- Do what was asked, nothing more. A docs, harness or planning request means no source code changes.
- Agree on a plan before large changes. Approval covers only the steps that were approved.

## Code
- Every function and method, tests included, starts with a 1-2 line comment saying what it does. No comment is longer than 2 lines. `tests/arch` enforces both.
- Names explain intent. Early returns. One job per function, about 50 lines at most.
- No `utils`, `helpers` or `common` packages. No global mutable state.
- Wrap an error once, with context. Never log and return.
- OS code only in `_linux`, `_darwin`, `_windows` and `_unix` files.
- Interfaces live with the consumer, and only when tests or several implementations need one.
- Tests use the standard library `testing` package only.

## Architecture
- Imports point inward: `cmd -> cli -> app -> modules -> domain`. Modules never import each other. `tests/arch` enforces it.
- Cobra and Lip Gloss only in `cli`. No terminal UI framework.
- Discovery describes, policy decides, executors act, and only on an approved, revalidated `StopTarget`.
- gopsutil only in `discovery`, never on Linux, never for sockets.
- No new dependency, config file, daemon, database, cgo or Docker SDK without discussing it in an issue first.
- `resources/ARCHITECTURE.md` is public design documentation. It never mentions agents, tools or this harness.

## Safety invariants
1. Force kill only with `--force`, after a graceful stop was delivered and the target still holds the port, or none exists, with a second confirmation and all checks rerun. Graceful container stop always uses `t=-1`; if rejected, report unsupported, never retry without it.
2. Never signal an unvalidated PID: pin, new snapshot, policy again, compare with the plan, re-read process identity and the same socket, check the pin is alive, signal. Nothing slow after the re-read.
3. Never guess among owners. Ambiguous, unresolved, protected, supervised or forwarder means refuse. Missing evidence that could change the target means refuse. Names and project confidence never grant permission.
4. `--yes` skips only prompts and never implies `--force`. `--force` and `--expect` skip no check.
5. A bare port means TCP. UDP needs `/udp`.
6. Never run sudo. Print the command.
7. Success only after the target is gone, its socket is gone, and the port is free twice, 1 s apart.
8. Never read other processes' environment variables.
9. Process-derived text is hostile: sanitize for terminals, mask secrets everywhere.
10. Never guess a project name without evidence.
11. One plan per stop command, grouped by target. Show every other endpoint and child process affected. A target refused under one named port is not stopped through another.
12. A container is stopped only through an engine proven local, never the one Portly runs in.
13. Printed commands quote or omit process-derived names.
14. Stop is refused on an OS whose evidence gate has not passed.

Every invariant needs a test that allows, one that refuses, and one where state changes in between.

## Output contract
- stdout is data, stderr is diagnostics. `--json` prints exactly one document, even on error.
- JSON schema, reason codes and exit codes are a frozen 1.x contract. Change `schema/portly.v1.schema.json` before the code. Adding is allowed, changing or removing is not.
- Every error says what to do next.

## Testing
- Every package ships unit tests, in the same commit as its code.
- Every safety rule gets three tests: one that allows, one that refuses, and one where state changes in between.
- Never stop or change real processes or containers. Only ones the test started. The machine you run on belongs to someone.
- GoReleaser only through `make snapshot`. Don't install tools or download dependencies without asking.

## Never run
These touch things outside the test's own processes or publish something. Print the command for a person instead.

- `sudo` anything
- `kill`, `pkill`, `killall`, or `bin/portly stop` on a port you did not open yourself
- `docker stop`, `docker kill`, `docker rm`, `docker system prune`, or the Podman equivalents
- `goreleaser release` without `--snapshot`
- `git push`, `git tag`, or anything that publishes, unless a maintainer asks for that exact step

## Test before every commit

Never commit untested code. Run what your change needs, read the output, fix failures. Never skip, delete or weaken a test to make it pass.

| You changed | Run before committing |
|---|---|
| any Go file, `go.mod`, `go.sum` or `Makefile` | `make check`, always |
| stopper, discovery, app stop, or docker | also `make e2e`, and `make docker-test` for docker |
| an `_<os>.go` file | also `make cross` |
| output, help, errors or JSON | also `go test ./internal/cli -update`, then read every changed golden file |
| a parser | also `make fuzz` |
| the stop policy | also `make cover` (the policy needs 100%) |
| docs only | nothing, but check that every command and path you mention exists |

If a test needs something this machine lacks (macOS, Windows, ARM, Docker), say so under "Not verified" in the pull request instead of claiming it passed.

## Commits

One logical change per commit, committed as you go, never one big commit at the end. Code and its tests go in the same commit.

Format: `<type>: <what changed>`. Subject line only, lower case after the colon, no full stop, at most 80 characters. No body and no trailers (`Co-Authored-By`, `Signed-off-by` and the like).

| Type | Use for | Example |
|---|---|---|
| `feat` | new behaviour users see | `feat: enable single-process stops on macos and windows` |
| `fix` | wrong behaviour corrected | `fix: match package names to the release files` |
| `test` | tests only | `test: cover the windows inherited socket rule` |
| `refactor` | same behaviour, better code | `refactor: fix staticcheck findings` |
| `perf` | faster or smaller, same behaviour | none yet, same format |
| `docs` | documentation, harness, changelog | `docs: release 0.8.6` |
| `build` | Makefile, GoReleaser, scripts, dependencies | `build: add git hooks for commit subject and make check` |
| `ci` | GitHub workflows | `ci: fix the windows cmd version check` |
| `chore` | anything else | `chore: update gitignore` |

Never commit `CLAUDE.md`, `.claude/` or other personal tool files. They are git-ignored on purpose. `make hooks` enforces the subject format and runs `make check` on code commits.

## Pull requests

One topic per pull request, built from the small commits above. CI must be green on every OS before review.

Title: the same format as a commit subject, for example `fix: match package names to the release files`.

Body, with the headings of `.github/pull_request_template.md`:

```
## What and why
What changes for the user and the problem it solves. Link the issue.

## How it was tested
Each command you ran and its result, e.g. "make check passed, make e2e passed".
New tests by name. For safety rules: the allow, refuse and state-change tests.

## Safety and contract
Invariants touched and why they still hold. Schema, reason code, exit status or golden file changes.
"None" when nothing applies.

## Not verified
Platforms or environments you could not test (macOS, Windows, ARM, Docker, Podman).
```

Update `README.md`, `resources/ARCHITECTURE.md`, `resources/json.md`, the schema and `CHANGELOG.md` in the same pull request when the change affects them.

## Tool notes
Most agents (Codex, Cursor, Copilot, Jules, Zed, Aider with `--read AGENTS.md`) read this file as is.
Gemini CLI: set `"contextFileName": "AGENTS.md"` in `.gemini/settings.json`. Claude Code: put `@AGENTS.md` in a local `CLAUDE.md`, which stays untracked.
