# zcall

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/zcall.svg)](https://pkg.go.dev/code.hybscloud.com/zcall)
[![Benchmarks](https://github.com/hayabusa-cloud/zcall/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/zcall/actions/workflows/benchmarks.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/zcall/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/zcall)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

面向 Linux、Darwin 和 FreeBSD 的 Go 原生系统调用接口。

[English](README.md) | **简体中文** | [Español](README.es.md) | [日本語](README.ja.md) | [Français](README.fr.md)

## 概述

`zcall` 让 Go 程序直接进入内核，绕过运行时的 `entersyscall` 和 `exitsyscall` 钩子。阻塞调用可能延误其他 goroutine 的执行。在事件循环中，建议使用非阻塞描述符，由循环决定何时等待描述符就绪。

`Read` 和 `Write` 返回的 `(n, errno)` 都是 `uintptr` 类型。**先检查 `errno`。** 只有当它为零时，`n` 才表示传输的字节数。调用失败时应忽略 `n`，用它作为切片边界可能引发 panic。

## 安装

请在[支持的平台](#平台)上使用 Go 1.27 或更高版本。

```bash
go get code.hybscloud.com/zcall
```

## 示例

### 读取非阻塞管道

在 Linux 上，如果[管道](https://man7.org/linux/man-pages/man7/pipe.7.html)为空且仍有写端打开，非阻塞读取会返回 `EAGAIN`。此时读端可以等待数据到达。本例由同一个 goroutine 写入 `"ping"`。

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

关闭写端后，管道里还剩 4 个字节。下一次读取只填满了 8 字节缓冲区的一半。最后一次读取返回 `(0, 0)`，表示已到达文件末尾（EOF）。判断 EOF 时要使用非空缓冲区。如果传入空切片，`Read` 和 `Write` 会直接返回 `(0, 0)`，无需进入内核。

在 Linux 上运行 `go test -timeout=120s -run '^ExamplePipe2$' -v .` 即可验证[示例](example_linux_test.go)。

### 处理短写

`io.Writer` 必须向调用方报告短写。下面的 `Write(msg []byte) (int, error)` 方法体只尝试向标准输出写入一次。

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

完整写入 `[]byte("hello\n")` 时返回 `(6, nil)`。如果只写入了两个字节，下次应[从剩余部分继续](agents/transfer.md)，即传入 `msg[2:]`。成功时要返回 `nil`，因为持有 `zcall.Errno(0)` 的 `error` 接口值并不为 `nil`。

### 创建非阻塞套接字

在 Linux 和 FreeBSD 上，可以在创建套接字时同时设置非阻塞模式和执行新程序时自动关闭的标志。

```go
fd, errno := zcall.Socket(zcall.AF_INET, zcall.SOCK_STREAM|zcall.SOCK_NONBLOCK|zcall.SOCK_CLOEXEC, 0)
if errno != 0 {
	panic(zcall.Errno(errno))
}
defer zcall.Close(fd)
```

函数返回前，可以将 `fd` 传给 `Bind` 或 `Connect`。调用方负责关闭描述符。`Close` 只返回 `errno`。

### 列出 Linux 网络接口

`Links` 同时返回链路记录和 Go 的 `error` 值。先检查错误，再读取接口索引和名称。

```go
links, err := zcall.Links()
if err != nil {
	panic(err)
}
for _, link := range links {
	fmt.Println(link.Index, link.Name)
}
```

## 平台

生产环境使用 Linux 6.18 或更高版本。Darwin 和 FreeBSD 用于开发。

| 系统 | 架构 | 指令 |
| --- | --- | --- |
| Linux | amd64, loong64 | `SYSCALL` |
| Linux | arm64 | `SVC #0` |
| Linux | riscv64 | `ECALL` |
| Darwin | amd64 | `SYSCALL` |
| Darwin | arm64 | `SVC #0x80` |
| FreeBSD（实验性） | amd64 | `SYSCALL` |

`Syscall4` 和 `Syscall6` 通过目标平台的汇编入口分别传递最多 4 个和 6 个参数。`zcall` 自行定义系统调用号和常量，无需导入 `syscall` 或 `golang.org/x/sys`。

在内核使用缓冲区及其引用的内存期间，调用方必须确保这些内存始终可达且地址不变。仅保留 `uintptr` 无法阻止 Go 回收对象。

| 适用平台 | 函数 |
| --- | --- |
| 全部平台 | `Syscall4`、`Syscall6`、`Read`、`Write`、`Close`、`Readv`、`Writev`、`Preadv`、`Pwritev` |
| 全部平台 | `Socket`、`Socketpair`、`Bind`、`Listen`、`Accept`、`Connect`、`Shutdown` |
| 全部平台 | `Getsockname`、`Getpeername`、`Getsockopt`、`Setsockopt` |
| 全部平台 | `Sendto`、`Recvfrom`、`Sendmsg`、`Recvmsg` |
| 全部平台 | `Mmap`、`Munmap` |
| Linux 和 FreeBSD | `Pipe2`、`Accept4`、`Sendmmsg`、`Recvmmsg` |
| Linux | `Ioctl`、`Preadv2`、`Pwritev2`、`Splice`、`Tee`、`Vmsplice` |
| Linux | `Eventfd2`、`Signalfd4`、`MemfdCreate`、`TimerfdCreate`、`TimerfdGettime`、`TimerfdSettime` |
| Linux | `PidfdOpen`、`PidfdGetfd`、`PidfdSendSignal` |
| Linux | `Links`、`LinkByName`、`LinkByIndex`、`IfNameToIndex` |
| Linux | `IoUringSetup`、`IoUringEnter`、`IoUringRegister` |

在 Darwin 上，`Preadv` 和 `Pwritev` 会对每个非空向量分别调用一次 `pread` 或 `pwrite`，遇到短读、短写或错误就停止。如果出错前已传输了数据，函数返回累计字节数，`errno` 为零。

## 基准测试

在 Linux 上，`BenchmarkZcallWrite` 每轮测量向非阻塞管道写入 64 字节并读回这些数据的耗时。

```bash
go test -timeout=120s -run '^$' -bench='^BenchmarkZcallWrite$' -benchmem .
```

## 许可证

[MIT](LICENSE)

©2025 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
