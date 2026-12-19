# zcall

Use `code.hybscloud.com/zcall` for direct system calls from Go 1.27 or later. Check the [target and available wrappers](README.md#platforms) first.

- [Check raw results](agents/transfer.md) before advancing a buffer. Use the count from `Read` or `Write` only when `errno == 0`. Convert only nonzero values to `zcall.Errno` when returning a Go error.
- The assembly stubs bypass Go’s syscall scheduling hooks. Prefer nonblocking descriptors and arrange readiness waits in the caller.
- Close descriptors you acquire. Keep buffers and the memory they reference live at stable addresses until the kernel finishes using them. A `uintptr` alone cannot keep a Go object alive.

On Linux, run `go test -timeout=120s -run '^ExamplePipe2$' -v .` from the module root to check [would-block, a short read and EOF](example_linux_test.go).
