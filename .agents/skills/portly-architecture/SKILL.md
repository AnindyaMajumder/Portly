---
name: portly-architecture
description: Portly's modular monolith rules and where new code belongs. Use before adding a package, file, interface, dependency, command or OS-specific code, or when refactoring.
---
# Layers

`cmd -> cli -> app -> modules -> domain`. Inward only, enforced by `tests/arch`.

| Layer | Owns | Must not |
|---|---|---|
| domain | types, identity, error codes, pure logic | do I/O, import Portly code |
| modules/* | one capability each, all its I/O | import another module, print, exit |
| app | use cases, combining modules, deadlines | know flags, colours, JSON |
| cli | Cobra, rendering, JSON, prompts | contain rules about what may be stopped |
| cmd | wiring | logic |

# Where does it go?
- New OS fact about a process: field in `domain.Process`, filled in `discovery`.
- New refusal rule: `stopper` policy, pure, with a test first.
- New evidence source: `project`.
- New output column or JSON field: `cli`, plus schema and golden files. Adding is fine in 1.x, changing or removing is not.
- New interface (MCP, TUI): sibling of `cli`, calls `app`.

# Design rules
- Trust boundary is the module edge: raw OS data is parsed and validated inside, only typed values leave.
- Policy is pure (snapshot in, `StopPlan` out). Effects live in a thin executor that accepts only an approved, revalidated `StopTarget`.
- Process identity, socket identity and ownership evidence are separate types in `domain`.
- Interfaces are declared by the consumer, small, and only with two real implementations (a test fake counts).
- Parsers take bytes or `fs.FS`, so fixtures replace the OS.
- Same exported API on every OS; differences hide behind file suffixes.
- Prefer deleting or extending over adding a package.
- Record any boundary change in `resources/ARCHITECTURE.md` and update `tests/arch` in the same commit.

# Smells
Boolean parameters that change behaviour, `manager`/`service` names, functions over 50 lines, a module returning formatted text, policy reading the clock or the OS, two places deciding ownership.

# Review method
Read `AGENTS.md`, then the diff. Look for wrong-direction imports, modules reaching into each other, logic in `cli` that belongs in `app`, functions doing several jobs, unclear names, duplicated logic, dead code, and comments over 2 lines. Run `go test ./tests/arch`. Report file:line, problem, fix. Skip style that gofmt handles.
