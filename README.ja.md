# zcall

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/zcall.svg)](https://pkg.go.dev/code.hybscloud.com/zcall)
[![Benchmarks](https://github.com/hayabusa-cloud/zcall/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/zcall/actions/workflows/benchmarks.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/zcall/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/zcall)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Linux、Darwin、FreeBSD で Go からシステムコールを直接実行するためのパッケージです。

[English](README.md) | [简体中文](README.zh-CN.md) | [Español](README.es.md) | **日本語** | [Français](README.fr.md)

## 概要

`zcall` を使うと、Go ランタイムの `entersyscall` と `exitsyscall` を経由せずにカーネルを直接呼び出せます。呼び出しがブロックすると、他の goroutine の実行が遅れることがあります。イベントループではノンブロッキングのファイル記述子を使い、読み書きが可能になるまで待つかどうかをループ側で判断します。

`Read` と `Write` の戻り値 `(n, errno)` はどちらも `uintptr` 型です。**まず `errno` を確認します。** ゼロなら `n` が転送したバイト数です。失敗時の `n` は使わないでください。スライスの上限に使うとパニックが発生することがあります。

## インストール

[対応プラットフォーム](#対応プラットフォーム)で Go 1.27 以降を使用します。

```bash
go get code.hybscloud.com/zcall
```

## 使用例

### ノンブロッキングパイプから読み取る

Linux では、[パイプ](https://man7.org/linux/man-pages/man7/pipe.7.html)が空で書き込み側がまだ開いていると、ノンブロッキングの読み取りは `EAGAIN` を返します。読み取り側はデータの到着を待つことができます。この例では同じ goroutine が `"ping"` を書き込みます。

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

書き込み側を閉じても、パイプには 4 バイト残っています。次の読み取りで 8 バイトのバッファの半分が埋まり、最後の読み取りで EOF を示す `(0, 0)` が返ります。EOF の判定には長さが正のバッファを使います。空のスライスを渡すと、`Read` と `Write` はカーネルを呼び出さずに `(0, 0)` を返します。

Linux では `go test -timeout=120s -run '^ExamplePipe2$' -v .` で[この例](example_linux_test.go)を実行できます。

### 一部だけ書き込めた場合の処理

`io.Writer` は、要求されたバイト数に満たない書き込みを呼び出し側に通知する必要があります。次の `Write(msg []byte) (int, error)` のメソッド本体では、標準出力への書き込みを 1 回だけ試みます。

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

`[]byte("hello\n")` をすべて書き込めた場合、戻り値は `(6, nil)` です。2 バイトだけ書き込めた場合は、[残りのバイト列](agents/transfer.md) `msg[2:]` から再開します。`zcall.Errno(0)` を格納した `error` は `nil` にならないため、成功時には `nil` を返します。

### ノンブロッキングソケットを開く

Linux と FreeBSD では、ソケットの作成時にノンブロッキングモードと `exec` 時の自動クローズを設定できます。

```go
fd, errno := zcall.Socket(zcall.AF_INET, zcall.SOCK_STREAM|zcall.SOCK_NONBLOCK|zcall.SOCK_CLOEXEC, 0)
if errno != 0 {
	panic(zcall.Errno(errno))
}
defer zcall.Close(fd)
```

関数から戻る前に `fd` を `Bind` や `Connect` に渡せます。記述子を閉じるのは呼び出し側の責任です。`Close` は `errno` だけを返します。

### Linux でネットワークインターフェースを列挙する

`Links` はリンクの一覧とともに Go の `error` を返します。エラーを確認してから、各インターフェースのインデックスと名前を取得します。

```go
links, err := zcall.Links()
if err != nil {
	panic(err)
}
for _, link := range links {
	fmt.Println(link.Index, link.Name)
}
```

## 対応プラットフォーム

本番環境では Linux 6.18 以降を使用します。Darwin と FreeBSD は開発用です。

| OS | アーキテクチャ | 命令 |
| --- | --- | --- |
| Linux | amd64, loong64 | `SYSCALL` |
| Linux | arm64 | `SVC #0` |
| Linux | riscv64 | `ECALL` |
| Darwin | amd64 | `SYSCALL` |
| Darwin | arm64 | `SVC #0x80` |
| FreeBSD（実験的対応） | amd64 | `SYSCALL` |

`Syscall4` と `Syscall6` は、各プラットフォームのアセンブリルーチンにそれぞれ最大 4 個と 6 個の引数を渡します。`zcall` はシステムコール番号と定数を独自に定義しており、`syscall` や `golang.org/x/sys` をインポートしません。

カーネルが使用を終えるまで、バッファとその参照先を到達可能な状態に保ち、アドレスが変わらないようにします。`uintptr` を保持するだけでは、Go オブジェクトの回収を防げません。

| 対応 OS | 関数 |
| --- | --- |
| 全 OS | `Syscall4`、`Syscall6`、`Read`、`Write`、`Close`、`Readv`、`Writev`、`Preadv`、`Pwritev` |
| 全 OS | `Socket`、`Socketpair`、`Bind`、`Listen`、`Accept`、`Connect`、`Shutdown` |
| 全 OS | `Getsockname`、`Getpeername`、`Getsockopt`、`Setsockopt` |
| 全 OS | `Sendto`、`Recvfrom`、`Sendmsg`、`Recvmsg` |
| 全 OS | `Mmap`、`Munmap` |
| Linux と FreeBSD | `Pipe2`、`Accept4`、`Sendmmsg`、`Recvmmsg` |
| Linux | `Ioctl`、`Preadv2`、`Pwritev2`、`Splice`、`Tee`、`Vmsplice` |
| Linux | `Eventfd2`、`Signalfd4`、`MemfdCreate`、`TimerfdCreate`、`TimerfdGettime`、`TimerfdSettime` |
| Linux | `PidfdOpen`、`PidfdGetfd`、`PidfdSendSignal` |
| Linux | `Links`、`LinkByName`、`LinkByIndex`、`IfNameToIndex` |
| Linux | `IoUringSetup`、`IoUringEnter`、`IoUringRegister` |

Darwin の `Preadv` と `Pwritev` は、空でないベクトルごとに `pread` または `pwrite` を 1 回実行し、転送が要求サイズに満たない場合やエラーが発生した場合に停止します。すでにデータを転送してからエラーが発生した場合は、累計バイト数とゼロの `errno` を返します。

## ベンチマーク

Linux の `BenchmarkZcallWrite` では、ノンブロッキングパイプに 64 バイトを書き込んで読み戻すまでの時間を反復ごとに測定します。

```bash
go test -timeout=120s -run '^$' -bench='^BenchmarkZcallWrite$' -benchmem .
```

## ライセンス

[MIT](LICENSE)

©2025 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
