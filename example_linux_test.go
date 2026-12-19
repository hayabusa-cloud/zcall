// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

//go:build linux

package zcall_test

import (
	"fmt"

	"code.hybscloud.com/zcall"
)

// An empty nonblocking pipe reports EAGAIN while a writer is open.
// After the last writer closes, the reader can drain buffered data before EOF.
func ExamplePipe2() {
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

	read()
	n, errno := zcall.Write(w, []byte("ping"))
	if errno != 0 {
		panic(zcall.Errno(errno))
	}
	fmt.Println("wrote", n)
	if errno := zcall.Close(w); errno != 0 {
		panic(zcall.Errno(errno))
	}
	read()
	read()
	// Output:
	// would block
	// wrote 4
	// 4 "ping"
	// 0 ""
}
