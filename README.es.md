# zcall

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/zcall.svg)](https://pkg.go.dev/code.hybscloud.com/zcall)
[![Benchmarks](https://github.com/hayabusa-cloud/zcall/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/zcall/actions/workflows/benchmarks.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/zcall/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/zcall)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Llamadas directas al sistema desde Go en Linux, Darwin y FreeBSD.

[English](README.md) | [简体中文](README.zh-CN.md) | **Español** | [日本語](README.ja.md) | [Français](README.fr.md)

## Descripción general

Con `zcall`, los programas en Go acceden directamente al núcleo sin pasar por las funciones `entersyscall` y `exitsyscall` del entorno de ejecución. Una llamada bloqueante puede retrasar otras goroutines. En un bucle de eventos, usa descriptores no bloqueantes y deja que el bucle decida cuándo esperar a que estén listos.

`Read` y `Write` devuelven dos valores de tipo `uintptr`, `(n, errno)`. **Comprueba primero `errno`.** Si vale cero, `n` indica el número de bytes transferidos. Si la llamada falla, descarta `n`. Usarlo como límite de un segmento de memoria puede provocar un `panic`.

## Instalación

Usa Go 1.27 o una versión posterior en una de las [plataformas compatibles](#plataformas).

```bash
go get code.hybscloud.com/zcall
```

## Ejemplos

### Leer de una tubería sin bloquearse

En Linux, si una [tubería](https://man7.org/linux/man-pages/man7/pipe.7.html) está vacía y sigue abierto algún extremo de escritura, una lectura no bloqueante devuelve `EAGAIN`. El lector puede esperar a que lleguen datos. En este ejemplo, la misma goroutine escribe `"ping"`.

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

Al cerrar el extremo de escritura quedan cuatro bytes en la tubería. La siguiente lectura llena la mitad del búfer de ocho bytes. La última devuelve `(0, 0)`, lo que indica el fin del flujo (EOF). Usa un búfer de longitud positiva para detectarlo. Con un segmento vacío, `Read` y `Write` devuelven `(0, 0)` sin entrar en el núcleo.

En Linux, ejecuta el [ejemplo](example_linux_test.go) con `go test -timeout=120s -run '^ExamplePipe2$' -v .`.

### Gestionar una escritura parcial

Un `io.Writer` debe informar de las escrituras parciales. Este cuerpo del método `Write(msg []byte) (int, error)` realiza un solo intento de escritura en la salida estándar.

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

Una escritura completa de `[]byte("hello\n")` devuelve `(6, nil)`. Si el flujo acepta dos bytes, [reanuda la escritura con los bytes pendientes](agents/transfer.md) de `msg[2:]`. Devuelve `nil` en caso de éxito, ya que una interfaz `error` que contiene `zcall.Errno(0)` es distinta de `nil`.

### Abrir un socket no bloqueante

En Linux y FreeBSD, los indicadores `SOCK_NONBLOCK` y `SOCK_CLOEXEC` permiten activar el modo no bloqueante y el cierre automático en `exec` al crear el socket.

```go
fd, errno := zcall.Socket(zcall.AF_INET, zcall.SOCK_STREAM|zcall.SOCK_NONBLOCK|zcall.SOCK_CLOEXEC, 0)
if errno != 0 {
	panic(zcall.Errno(errno))
}
defer zcall.Close(fd)
```

Puedes pasar `fd` a `Bind` o `Connect` antes de que termine la función. Quien crea el descriptor se encarga de cerrarlo. `Close` solo devuelve `errno`.

### Enumerar las interfaces de red en Linux

`Links` devuelve los registros de los enlaces junto con un valor de tipo `error` de Go. Comprueba el error antes de consultar los índices y nombres de las interfaces.

```go
links, err := zcall.Links()
if err != nil {
	panic(err)
}
for _, link := range links {
	fmt.Println(link.Index, link.Name)
}
```

## Plataformas

Usa Linux 6.18 o una versión posterior en producción. Darwin y FreeBSD son plataformas de desarrollo.

| Sistema | Arquitectura | Instrucción |
| --- | --- | --- |
| Linux | amd64, loong64 | `SYSCALL` |
| Linux | arm64 | `SVC #0` |
| Linux | riscv64 | `ECALL` |
| Darwin | amd64 | `SYSCALL` |
| Darwin | arm64 | `SVC #0x80` |
| FreeBSD (experimental) | amd64 | `SYSCALL` |

`Syscall4` y `Syscall6` pasan hasta cuatro y seis argumentos, respectivamente, a las rutinas en ensamblador de la plataforma. `zcall` define sus propios números de llamada al sistema y constantes sin importar `syscall` ni `golang.org/x/sys`.

Mantén accesibles los búferes y la memoria a la que apuntan, sin cambiar sus direcciones, hasta que el núcleo deje de usarlos. Guardar solo un `uintptr` no impide que Go libere un objeto.

| Disponibilidad | Funciones |
| --- | --- |
| Todos los sistemas | `Syscall4`, `Syscall6`, `Read`, `Write`, `Close`, `Readv`, `Writev`, `Preadv`, `Pwritev` |
| Todos los sistemas | `Socket`, `Socketpair`, `Bind`, `Listen`, `Accept`, `Connect`, `Shutdown` |
| Todos los sistemas | `Getsockname`, `Getpeername`, `Getsockopt`, `Setsockopt` |
| Todos los sistemas | `Sendto`, `Recvfrom`, `Sendmsg`, `Recvmsg` |
| Todos los sistemas | `Mmap`, `Munmap` |
| Linux y FreeBSD | `Pipe2`, `Accept4`, `Sendmmsg`, `Recvmmsg` |
| Linux | `Ioctl`, `Preadv2`, `Pwritev2`, `Splice`, `Tee`, `Vmsplice` |
| Linux | `Eventfd2`, `Signalfd4`, `MemfdCreate`, `TimerfdCreate`, `TimerfdGettime`, `TimerfdSettime` |
| Linux | `PidfdOpen`, `PidfdGetfd`, `PidfdSendSignal` |
| Linux | `Links`, `LinkByName`, `LinkByIndex`, `IfNameToIndex` |
| Linux | `IoUringSetup`, `IoUringEnter`, `IoUringRegister` |

En Darwin, `Preadv` y `Pwritev` ejecutan una llamada a `pread` o `pwrite` por cada vector no vacío. Se detienen ante una transferencia parcial o un error. Si el error se produce después de transferir datos, devuelven el recuento acumulado de bytes con `errno` igual a cero.

## Pruebas de rendimiento

En Linux, cada iteración de `BenchmarkZcallWrite` mide el tiempo de escritura de 64 bytes en una tubería no bloqueante y su posterior lectura.

```bash
go test -timeout=120s -run '^$' -bench='^BenchmarkZcallWrite$' -benchmem .
```

## Licencia

[MIT](LICENSE)

©2025 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
