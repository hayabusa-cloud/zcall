# zcall

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/zcall.svg)](https://pkg.go.dev/code.hybscloud.com/zcall)
[![Benchmarks](https://github.com/hayabusa-cloud/zcall/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/zcall/actions/workflows/benchmarks.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/zcall/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/zcall)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Appels système directs en Go sous Linux, Darwin et FreeBSD.

[English](README.md) | [简体中文](README.zh-CN.md) | [Español](README.es.md) | [日本語](README.ja.md) | **Français**

## Présentation

Avec `zcall`, les programmes Go accèdent directement au noyau sans passer par les fonctions `entersyscall` et `exitsyscall` du moteur d’exécution de Go. Un appel bloquant peut retarder d’autres goroutines. Dans une boucle d’événements, utilisez des descripteurs non bloquants et laissez la boucle décider quand attendre qu’ils soient prêts.

`Read` et `Write` renvoient un couple `(n, errno)` de valeurs de type `uintptr`. **Vérifiez d’abord `errno`.** Si sa valeur est nulle, `n` indique le nombre d’octets transférés. En cas d’échec, ignorez `n`. L’utiliser comme borne d’une tranche peut déclencher une panique.

## Installation

Utilisez Go 1.27 ou une version ultérieure sur une [plateforme prise en charge](#plateformes).

```bash
go get code.hybscloud.com/zcall
```

## Exemples

### Lire dans un tube non bloquant

Sous Linux, une lecture non bloquante dans un [tube](https://man7.org/linux/man-pages/man7/pipe.7.html) vide renvoie `EAGAIN` tant qu’une extrémité reste ouverte en écriture. Le lecteur peut attendre l’arrivée des données. Ici, la même goroutine écrit `"ping"`.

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

Après la fermeture de l’extrémité d’écriture, il reste quatre octets dans le tube. La lecture suivante remplit la moitié du tampon de huit octets. La dernière renvoie `(0, 0)`, ce qui indique la fin du flux (EOF). Utilisez un tampon de longueur non nulle pour la détecter. Avec une tranche vide, `Read` et `Write` renvoient `(0, 0)` sans passer par le noyau.

Sous Linux, exécutez [cet exemple](example_linux_test.go) avec `go test -timeout=120s -run '^ExamplePipe2$' -v .`.

### Gérer une écriture partielle

Un `io.Writer` doit signaler les écritures partielles à l’appelant. Le corps de la méthode `Write(msg []byte) (int, error)` ci-dessous effectue une seule tentative d’écriture sur la sortie standard.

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

L’écriture complète de `[]byte("hello\n")` renvoie `(6, nil)`. Si le flux accepte deux octets, [reprenez l’écriture avec les octets restants](agents/transfer.md) de `msg[2:]`. En cas de succès, renvoyez `nil`, car une interface `error` contenant `zcall.Errno(0)` est différente de `nil`.

### Ouvrir un socket non bloquant

Sous Linux et FreeBSD, vous pouvez activer le mode non bloquant et la fermeture automatique lors d’un `exec` dès la création du socket.

```go
fd, errno := zcall.Socket(zcall.AF_INET, zcall.SOCK_STREAM|zcall.SOCK_NONBLOCK|zcall.SOCK_CLOEXEC, 0)
if errno != 0 {
	panic(zcall.Errno(errno))
}
defer zcall.Close(fd)
```

Passez `fd` à `Bind` ou à `Connect` avant de quitter la fonction. L’appelant est responsable de la fermeture du descripteur. `Close` renvoie uniquement `errno`.

### Lister les interfaces réseau sous Linux

`Links` renvoie les informations sur les liens réseau et une valeur Go de type `error`. Vérifiez l’erreur avant de consulter les indices et les noms des interfaces.

```go
links, err := zcall.Links()
if err != nil {
	panic(err)
}
for _, link := range links {
	fmt.Println(link.Index, link.Name)
}
```

## Plateformes

En production, utilisez Linux 6.18 ou une version ultérieure. Darwin et FreeBSD sont destinés au développement.

| Système | Architecture | Instruction |
| --- | --- | --- |
| Linux | amd64, loong64 | `SYSCALL` |
| Linux | arm64 | `SVC #0` |
| Linux | riscv64 | `ECALL` |
| Darwin | amd64 | `SYSCALL` |
| Darwin | arm64 | `SVC #0x80` |
| FreeBSD (expérimental) | amd64 | `SYSCALL` |

`Syscall4` et `Syscall6` transmettent respectivement jusqu’à quatre et six arguments aux routines en assembleur de la plateforme. `zcall` définit ses propres numéros d’appels système et constantes sans importer `syscall` ni `golang.org/x/sys`.

Veillez à ce que les tampons et la mémoire qu’ils référencent restent accessibles à des adresses stables tant que le noyau les utilise. Conserver uniquement un `uintptr` ne suffit pas à maintenir un objet Go en vie.

| Disponibilité | Fonctions |
| --- | --- |
| Les trois systèmes | `Syscall4`, `Syscall6`, `Read`, `Write`, `Close`, `Readv`, `Writev`, `Preadv`, `Pwritev` |
| Les trois systèmes | `Socket`, `Socketpair`, `Bind`, `Listen`, `Accept`, `Connect`, `Shutdown` |
| Les trois systèmes | `Getsockname`, `Getpeername`, `Getsockopt`, `Setsockopt` |
| Les trois systèmes | `Sendto`, `Recvfrom`, `Sendmsg`, `Recvmsg` |
| Les trois systèmes | `Mmap`, `Munmap` |
| Linux et FreeBSD | `Pipe2`, `Accept4`, `Sendmmsg`, `Recvmmsg` |
| Linux | `Ioctl`, `Preadv2`, `Pwritev2`, `Splice`, `Tee`, `Vmsplice` |
| Linux | `Eventfd2`, `Signalfd4`, `MemfdCreate`, `TimerfdCreate`, `TimerfdGettime`, `TimerfdSettime` |
| Linux | `PidfdOpen`, `PidfdGetfd`, `PidfdSendSignal` |
| Linux | `Links`, `LinkByName`, `LinkByIndex`, `IfNameToIndex` |
| Linux | `IoUringSetup`, `IoUringEnter`, `IoUringRegister` |

Sous Darwin, `Preadv` et `Pwritev` effectuent un appel à `pread` ou à `pwrite` par vecteur non vide et s’arrêtent au premier transfert partiel ou à la première erreur. Si des données ont déjà été transférées avant l’erreur, ces fonctions renvoient le nombre total d’octets transférés avec `errno` à zéro.

## Mesures de performances

Sous Linux, chaque itération de `BenchmarkZcallWrite` mesure le temps nécessaire pour écrire 64 octets dans un tube non bloquant puis les relire.

```bash
go test -timeout=120s -run '^$' -bench='^BenchmarkZcallWrite$' -benchmem .
```

## Licence

[MIT](LICENSE)

©2025 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
