---
name: portly-platform
description: Review checklist for Linux, macOS and Windows specific Go code in Portly. Use after editing _linux, _darwin, _windows or _unix files.
---
# Rules
- OS code only in `_linux.go`, `_darwin.go`, `_windows.go` and `_unix.go` files. Every OS gets the same function in its suffixed file.
- gopsutil only in `discovery`, never on Linux, never for sockets.
- `runtime.GOOS` is banned outside suffixed files.
- `make vet` compiles all three OSes, `make vet-all` and `make cross` every release target.

# Review method
Check syscalls, struct layouts, buffer sizes, 32-bit and big-endian correctness, handle leaks, network namespaces, Windows `OWNER_MODULE` tables and bind time, permission errors, missing tools, and behaviour on musl, old kernels, hidepid, WSL2, containers and WOW64. Vet each GOOS/GOARCH. Mark anything you can't verify from source, or on the machine you have, as unverified. Read only.
