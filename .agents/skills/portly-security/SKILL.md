---
name: portly-security
description: Portly's threat model and secure coding checklist. Use before writing or reviewing anything in stopper, discovery, docker, project, textsafe, or any code that reads another process, parses OS data, opens a file, execs a program, or sends a signal.
---
# Threat model

Portly may run as root via sudo. Assume a hostile local user controls: process names, argv, cwd, exe paths, directory names, manifests, container names and labels, environment, and process lifetimes.

| Attacker wants | How | Defence |
|---|---|---|
| Portly signals a victim | PID reuse, exec, setuid between check and signal | pin handle, re-resolve, `SameIdentity`, then signal the handle |
| Wrong target chosen | shared sockets, forks, hidden owners, stale Windows PID | refuse unless every socket on the port resolves to one target; missing evidence that could change it refuses |
| Socket handed over during the prompt | owner closes, another process binds | same socket id must still be in the pinned process |
| Reads that don't belong to the pin | PID reused between pin and `/proc` read | check the pin is alive after the read |
| Agent stops a newer target | target replaced between inspect and stop | `--expect` plan id |
| Engine force kills for us | default stop timeout | `t=-1`, never retried without it; a timed-out stop is `pending` |
| False success | slow restart | free twice, 1 s apart |
| Wrong machine's container | forwarded or mounted engine socket | prove the engine local (init PID and cgroup, or its known forwarder) |
| User pastes a hostile command | unit, label or container name with shell characters | quote or omit names in printed commands |
| Undelivered stop becomes a kill | engine error, rejected `t=-1` | only an accepted stop that timed out may lead to force |
| Force kill by accident or agent | stray flag, `--yes` habit | explicit `--force`, graceful first, second confirmation, policy rerun, calls only in force executors |
| Root code execution | PATH lookup of lsof, planted binaries | absolute paths only, empty minimal env, no shell |
| Root file read or hang | symlink, FIFO, device, huge manifest | non-blocking open, fstat regular, size limit, deadline |
| Terminal takeover | escape or bidi sequences in names | `textsafe.Clean` on every process-derived string |
| Secret leak to agents or logs | passwords in argv | `textsafe.MaskArgs`; never read environ |
| Fake container data | planted socket, hostile DOCKER_HOST | local sockets only, owned by root or the caller; bounded responses |
| Denial of service | thousands of sockets, slow NFS, slow engine | deadlines, caps, partial results |

# Checklist
- [ ] Each untrusted parse is length-checked, never panics, and has a fuzz target.
- [ ] Integers from the OS are range-checked before conversion. Test 32-bit and big-endian.
- [ ] Every exec uses an absolute path, separate args, a context deadline and a minimal environment.
- [ ] Every file open is safe against symlink swaps, FIFOs and size (`os.Root`, no-follow, non-blocking, fstat).
- [ ] Every handle is closed on all paths. Pins outlive the signal.
- [ ] Failure means refuse. Unknown is never treated as safe.
- [ ] Nothing is trusted from before the confirmation prompt.
- [ ] Privileged path reviewed: what differs under sudo, and can the caller influence it?
- [ ] No new code path reaches a signal except through `stopper.Decide` and an approved `StopTarget`.
- [ ] Names, labels and project confidence only add refusals.
- [ ] Completeness is recorded per endpoint and source.
- [ ] Other endpoints and child processes of the target are shown before confirmation.
- [ ] No path reaches a force kill without `--force`, and a test proves it.
- [ ] Tests prove the success, the refusal, and the refusal when state changes in between.

# Review method
Write the attack as a timeline (who does what, when), find the line that stops it, and add a test. If no line stops it, that is the finding.

# Stop-path review
Use for any change to stopper, discovery identity, docker stop or app stop. Try to make Portly stop the wrong thing. Check every safety invariant in `AGENTS.md`, then: PID reuse, partial visibility, inherited sockets, stale parents, containers, forwarders, supervisors, races between prompt and signal, socket handover, one target under several named ports, `--expect`, pending or retried engine stops, false success after a restart, `--yes`, `--force`, several ports, UDP versus TCP, hostile names, sudo. For each hole give a concrete sequence of events and the line that allows it. Read only; never stop anything you did not start.
