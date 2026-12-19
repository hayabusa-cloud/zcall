// Copyright 2025 Hayabusa Cloud Co., Ltd. All rights reserved.
// Use of this source code is governed by a MIT license
// that can be found in the LICENSE file.

// Package zcall provides raw system calls for Linux, Darwin, and FreeBSD.
//
// [Syscall4] and [Syscall6] enter the kernel through platform-specific
// assembly without Go's entersyscall and exitsyscall hooks. A blocking
// call can hold up other goroutines. Use nonblocking descriptors when
// possible and arrange readiness waits in the caller.
//
// # Results
//
// Check errno before using a raw result. For [Read] and [Write], the
// byte count is valid only when errno is zero. A successful transfer may
// be short. On a byte stream, consume only the bytes read or retain the
// unwritten suffix for the next write.
//
// [Close] returns only errno. Convert a nonzero errno to [Errno] when
// returning a Go error. Linux network link queries such as Links already
// return an error.
//
// # Ownership
//
// The caller owns the descriptors it acquires and must coordinate their
// use and closure. Keep buffers and any referenced storage reachable and
// at stable addresses for as long as the kernel uses them. A uintptr
// alone does not keep Go memory live. For example, io_uring can use a
// registered buffer after the registration call returns.
//
// # Platforms
//
//   - Linux: amd64, arm64, riscv64, loong64
//   - Darwin: amd64, arm64
//   - FreeBSD: amd64 (experimental)
//
// The package defines its own syscall numbers and constants. Linux adds
// io_uring, special file descriptors, splice operations, and network link
// queries. On Darwin, [Preadv] and [Pwritev] issue separate pread or pwrite
// calls for the nonempty vectors.
package zcall
