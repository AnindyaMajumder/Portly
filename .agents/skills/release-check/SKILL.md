---
name: release-check
description: Check Portly is ready to release. Use when asked to prepare a version.
---
1. `make check-all`.
2. `make snapshot`, then run one archive's binary and check `--version`.
3. CHANGELOG has the version. JSON schema, reason codes and exit codes unchanged within 1.x.
4. The latest CI run on `main` is green for every OS.
5. Evidence gates (ARCHITECTURE section 16) passed per OS, or stop is refused there. Release notes state the support tiers.
6. Report. Never tag or push; give the maintainer the commands.
