# Contributing to zcall

For callers, see the [usage guide](../../AGENTS.md).

## System calls

- Keep syscall numbers, flags and ABI layouts local to the target. Use the assembly entry points without Go’s syscall scheduling hooks.
- Check the error path of both `RawSyscall4` and `RawSyscall6` against the target ABI. Linux encodes errors as negative results in the reserved range. Darwin and FreeBSD use the carry flag.
- Preserve each wrapper’s signature. `Read` returns a count and `errno`, `Close` returns only `errno`, and Linux link queries return a Go `error`.

## Pointers

- Preserve `NOSPLIT` in the assembly stubs and the `//go:noescape` and `//go:nosplit` directives on `noescape`. They provide no guarantee about the lifetime of memory retained by the kernel.
- `Mmap` uses `asPointer` for a kernel-provided address. Inspect the provenance of any new pointer conversion.

Run `go vet ./...` and `go test -timeout=120s ./...` on the target. Exercise the affected calls against the kernel.
