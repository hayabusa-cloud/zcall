# zcall

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/zcall.svg)](https://pkg.go.dev/code.hybscloud.com/zcall)
[![Benchmarks](https://github.com/hayabusa-cloud/zcall/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/zcall/actions/workflows/benchmarks.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/zcall/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/zcall)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Direct system calls for Go on Linux, Darwin, and FreeBSD.

**English** | [简体中文](README.zh-CN.md) | [Español](README.es.md) | [日本語](README.ja.md) | [Français](README.fr.md)

## Overview

`zcall` lets Go programs enter the kernel directly, bypassing the runtime’s `entersyscall` and `exitsyscall` hooks. A blocking call can delay other goroutines. In an event loop, use nonblocking descriptors and let the loop decide when to wait for readiness.

`Read` and `Write` return `(n, errno)` as two `uintptr` values. **Check `errno` first.** If it is zero, `n` is the number of bytes transferred. On failure, discard `n`. Using it as a slice bound can panic.

## Installation

Use Go 1.27 or later on a [supported target](#platforms).

```bash
go get code.hybscloud.com/zcall
```

## Examples

### Read a nonblocking pipe

On Linux, a nonblocking read from an empty [pipe](https://man7.org/linux/man-pages/man7/pipe.7.html) returns `EAGAIN` while a writer is open. A reader would normally wait for data. Here the same goroutine writes `"ping"` before reading again.

```go
var fds [2]int32
if errno := zcall.Pipe2(&fds, zcall.O_NONBLOCK|zcall.O_CLOEXEC); errno != 0 {
	panic(zcall.Errno(errno))
}
r, w := uintptr(fds[0]), uintptr(fds[1])
defer zcall.Close(r)

var buf [8]byte
read := func() {
	n, errno := zcall.Read(r, buf[:])
	switch zcall.Errno(errno) {
	case zcall.EAGAIN:
		fmt.Println("would block")
	case 0:
		fmt.Printf("%d %q\n", n, buf[:n])
	default:
		panic(zcall.Errno(errno))
	}
}

read() // would block
n, errno := zcall.Write(w, []byte("ping"))
if errno != 0 {
	panic(zcall.Errno(errno))
}
fmt.Println("wrote", n) // wrote 4
if errno := zcall.Close(w); errno != 0 {
	panic(zcall.Errno(errno))
}
read() // 4 "ping"
read() // 0 ""
```

Closing the writer leaves four bytes in the pipe. The next read fills half of the eight-byte buffer. The final read returns `(0, 0)`, indicating EOF. Use a nonempty buffer for this check. With an empty slice, `Read` and `Write` return `(0, 0)` without entering the kernel.

Run the [example](example_linux_test.go) on Linux with `go test -timeout=120s -run '^ExamplePipe2$' -v .`.

### Handle a short write

An `io.Writer` must report a short write to its caller. This implementation of `Write(msg []byte) (int, error)` makes one attempt on standard output.

```go
n, errno := zcall.Write(1, msg)
if errno != 0 {
	return 0, zcall.Errno(errno)
}
if int(n) < len(msg) {
	return int(n), io.ErrShortWrite
}
return int(n), nil
```

A full write of `[]byte("hello\n")` returns `(6, nil)`. If the stream accepts two bytes, [resume with the suffix](agents/transfer.md) `msg[2:]`. Return `nil` on success. An `error` holding `zcall.Errno(0)` is non-nil.

### Open a nonblocking socket

On Linux and FreeBSD, set nonblocking mode and close-on-exec when creating the socket.

```go
fd, errno := zcall.Socket(zcall.AF_INET, zcall.SOCK_STREAM|zcall.SOCK_NONBLOCK|zcall.SOCK_CLOEXEC, 0)
if errno != 0 {
	panic(zcall.Errno(errno))
}
defer zcall.Close(fd)
```

Use `fd` with `Bind` or `Connect` before the function returns. The caller owns the descriptor. `Close` returns only `errno`.

### List network interfaces on Linux

`Links` returns a Go `error` alongside the link records. Check it before reading the interface indices and names.

```go
links, err := zcall.Links()
if err != nil {
	panic(err)
}
for _, link := range links {
	fmt.Println(link.Index, link.Name)
}
```

## Platforms

Use Linux 6.18 or later for production. Darwin and FreeBSD are development targets.

| System | Architecture | Instruction |
| --- | --- | --- |
| Linux | amd64, loong64 | `SYSCALL` |
| Linux | arm64 | `SVC #0` |
| Linux | riscv64 | `ECALL` |
| Darwin | amd64 | `SYSCALL` |
| Darwin | arm64 | `SVC #0x80` |
| FreeBSD (experimental) | amd64 | `SYSCALL` |

`Syscall4` and `Syscall6` pass up to four or six arguments to the target’s assembly stub. `zcall` defines its own syscall numbers and constants without importing `syscall` or `golang.org/x/sys`.

Keep buffers and any memory they reference alive at stable addresses until the kernel finishes using them. A `uintptr` alone cannot keep a Go object alive.

| Availability | Functions |
| --- | --- |
| All three | `Syscall4`, `Syscall6`, `Read`, `Write`, `Close`, `Readv`, `Writev`, `Preadv`, `Pwritev` |
| All three | `Socket`, `Socketpair`, `Bind`, `Listen`, `Accept`, `Connect`, `Shutdown` |
| All three | `Getsockname`, `Getpeername`, `Getsockopt`, `Setsockopt` |
| All three | `Sendto`, `Recvfrom`, `Sendmsg`, `Recvmsg` |
| All three | `Mmap`, `Munmap` |
| Linux and FreeBSD | `Pipe2`, `Accept4`, `Sendmmsg`, `Recvmmsg` |
| Linux | `Ioctl`, `Preadv2`, `Pwritev2`, `Splice`, `Tee`, `Vmsplice` |
| Linux | `Eventfd2`, `Signalfd4`, `MemfdCreate`, `TimerfdCreate`, `TimerfdGettime`, `TimerfdSettime` |
| Linux | `PidfdOpen`, `PidfdGetfd`, `PidfdSendSignal` |
| Linux | `Links`, `LinkByName`, `LinkByIndex`, `IfNameToIndex` |
| Linux | `IoUringSetup`, `IoUringEnter`, `IoUringRegister` |

On Darwin, `Preadv` and `Pwritev` issue one `pread` or `pwrite` per nonempty vector until a short transfer or an error. If an error follows progress, they return the accumulated byte count with zero `errno`.

## Benchmarks

On Linux, `BenchmarkZcallWrite` measures a 64-byte write to a nonblocking pipe and the matching read in each iteration.

```bash
go test -timeout=120s -run '^$' -bench='^BenchmarkZcallWrite$' -benchmem .
```

## License

[MIT](LICENSE)

©2025 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
