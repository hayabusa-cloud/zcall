# Resume a byte stream

Keep the pending slice across calls. For each `zcall.Write(fd, pending)`, check `errno` before using `n`.

| Result | Next action |
|---|---|
| `errno == 0` | Advance to `pending[n:]`. Finish when empty. If a nonempty write made no progress, avoid a tight retry loop. |
| `zcall.Errno(errno) == zcall.EAGAIN` on a nonblocking pipe | Keep the entire pending slice and wait for writability. |
| Other error | Preserve earlier progress and decide whether the operation permits a retry. |

Suppose a write accepts 64 KiB of a 128 KiB buffer and the next call reports `EAGAIN`. Resume at `buf[65536:]`. An [iox](https://pkg.go.dev/code.hybscloud.com/iox) adapter covering both calls can report `(65536, iox.ErrWouldBlock)`. Count those bytes once.

For a [pipe read](../example_linux_test.go), use a nonempty buffer. On `EAGAIN`, wait for readability. On success, consume only `buf[:n]`. A successful zero count means EOF on the pipe. With an empty buffer, `Read` and `Write` return `(0, 0)` without checking the descriptor.
