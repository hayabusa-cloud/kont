[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/kont.svg)](https://pkg.go.dev/code.hybscloud.com/kont)
[![Benchmarks](https://github.com/hayabusa-cloud/kont/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/kont/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/kont/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/kont)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | **简体中文** | [Español](README.es.md) | [日本語](README.ja.md) | [Français](README.fr.md)

# kont

`kont` 为 Go 提供限界续体和代数效果。

## 概述

`kont` 是一个 Go 包，用于将计算所请求的操作与处理这些操作的代码分开。操作描述计算需要什么，续体则描述收到回复后如何继续计算。

在[查询示例](#实用范式)中，缓存里有主节点的名称 `node-7`，但没有它的地址。[挂起句柄](agents/drive-effects.md)保存了待完成的地址查询及其续体。收到地址后，调用方可以从这里继续执行，无需再次查询主节点名称。

`Cont` 用 Go 函数表示续体。`Expr` 用显式帧表示续体，由 `kont` 迭代求值。无论采用哪种表示，调用方既可以用同步处理器运行整个计算，也可以一次处理一个操作，逐步推进计算。

### 理论基础

| 概念 | 参考文献 | 实现 |
|------|----------|------|
| 续体单子 | Moggi (1989) | `Cont[R, A]` |
| 限界续体 | Danvy & Filinski (1990) | `Shift`, `Reset` |
| 代数效果 | Plotkin & Pretnar (2009) | `Op`, `Handler`, `Perform`, `Handle` |
| 仿射类型 | Walker & Watkins (2001) | `Affine[R, A]` |
| 单子表示 | Filinski (1994) | `Reify`, `Reflect` |
| 去函数化 | Reynolds (1972) | `Expr[A]`, `Frame` |

## 安装

```bash
go get code.hybscloud.com/kont
```

需要 Go 1.27+。

## 核心类型

| 类型                            | 用途                               |
|-------------------------------|----------------------------------|
| `Cont[R, A]`                  | CPS 计算：`func(func(A) R) R`       |
| `Eff[A]`                      | 带效果的计算: `Cont[Resumed, A]` 的类型别名 |
| `Pure`                        | 以完全类型推断将值提升为 `Eff`               |
| `Expr[A]`                     | 使用显式续体帧的去函数化计算                      |
| `Shift`/`Reset`               | 限界控制运算符                          |
| `Op[O Op[O, A], A]`           | F 有界效果操作接口                       |
| `Handler[H Handler[H, R], R]` | F 有界效果处理器接口                      |
| `Either[E, A]`                | 用于错误处理的和类型                       |
| `Affine[R, A]`                | 一次性续体                            |
| `Suspension[A]`               | 待处理的操作及其一次性续体            |
| `Erased`                      | 标记帧链中类型擦除值的 `any` 类型别名           |
| `Reify`/`Reflect`             | 桥接：Cont ↔ Expr（Filinski 1994）    |
| `StepIndex`                   | 步进索引解释的有限近似层级                    |

## 基本用法

每个 Go 示例都是独立的函数体。请导入 `fmt` 和 `code.hybscloud.com/kont`。

`Run` 将恒等续体传给 `Cont[A, A]`。对不含效果的 `Expr[A]`，使用 `RunPure`。要同步处理效果，可以使用标准运行器、`Handle` 或 `HandleExpr`。如果回复可能稍后才到，请使用 `Step` 或 `StepExpr`。

### Return 和 Run

```go
m := kont.Return[int](42)
fmt.Println(kont.Run(m)) // 42
```

### Bind（单子组合）

```go
m := kont.Bind(
	kont.Return[int](21),
	func(x int) kont.Cont[int, int] {
		return kont.Return[int](x * 2)
	},
)
fmt.Println(kont.Run(m)) // 42
```

### Shift 和 Reset

`Reset` 立即执行纯计算并保存结果，供后续复用。`Shift` 捕获到 `Reset` 为止的续体。这里 `k` 将参数乘以 2，所以 `k(1) + k(10)` 等于 `2 + 20`。

```go
m := kont.Reset[int](
	kont.Bind(
		kont.Shift[int, int](func(k func(int) int) int {
			return k(1) + k(10)
		}),
		func(x int) kont.Cont[int, int] {
			return kont.Return[int](x * 2)
		},
	),
)
fmt.Println(kont.Run(m)) // 22
```

遇到未处理的操作时，`Reset` 会触发 `panic`。如果 `m` 可能挂起，请使用 `kont.Reflect(kont.Reify(m))` 将操作交给外层运行器。捕获的挂起计算及其所有副本共享一次执行。

### 自定义处理器

在 `Lookup` 中嵌入 `kont.Phantom[string]`，声明回复类型为 `string`。`size` 的最终结果是 `int`。缓存命中时，处理器返回 `(name, true)`，将名称交给 `Map` 计算字节数。缓存未命中时，处理器返回 `(-1, false)`，直接给出最终结果。

```go
type Lookup struct {
	kont.Phantom[string]
	Key string
}
primary := kont.Perform(Lookup{Key: "primary"})
size := kont.Map(primary, func(name string) int { return len(name) })

cache := map[string]string{"primary": "node-7"}
handler := kont.HandleFunc[int](func(op kont.Operation) (kont.Resumed, bool) {
	name, ok := cache[op.(Lookup).Key]
	if !ok {
		return -1, false
	}
	return name, true
})

fmt.Println(kont.Handle(size, handler)) // 6
delete(cache, "primary")
fmt.Println(kont.Handle(size, handler)) // -1
```

## 标准效果

### State（状态）

```go
comp := kont.GetState(func(s int) kont.Eff[int] {
	return kont.PutState(s+10, kont.Perform(kont.Get[int]{}))
})
result, state := kont.RunState[int, int](0, comp)
fmt.Println(result, state) // 10 10
```

### Reader（读取器）

```go
type Config struct{ BaseURL string }
config := Config{BaseURL: "https://example.org"}
comp := kont.AskReader(func(cfg Config) kont.Eff[string] {
	return kont.Pure(cfg.BaseURL)
})
fmt.Println(kont.RunReader(config, comp)) // https://example.org
```

### Writer（写入器）

```go
comp := kont.TellWriter("log message", kont.Pure(42))
result, logs := kont.RunWriter[string, int](comp)
fmt.Println(result, logs) // 42 [log message]
```

### Error（错误）

```go
comp := kont.CatchError[string, int](
	kont.ThrowError[string, int]("error"),
	func(err string) kont.Eff[int] {
		return kont.Pure(0)
	},
)
result := kont.RunError[string, int](comp)
fmt.Println(result.GetRight()) // 0 true
```

## 步进

`Step` 执行 `Eff[A]`，`StepExpr` 执行 `Expr[A]`，遇到下一个操作或得到最终结果时返回。挂起句柄为 `nil` 表示计算完成。如果最终的 `Resumed` 为 `nil`，则返回 `A` 的零值，因此指针或接口类型的结果本身也可以是 `nil`。

先查询主节点的名称，再用名称查询地址。等待回复时，保留每个请求对应的 `*Suspension`。即使 `second` 已经在等待地址，`primary` 的重复回复仍应交给 `first`。

```go
type Lookup struct {
	kont.Phantom[string]
	Key string
}
lookup := func(key string) kont.Eff[string] {
	return kont.Perform(Lookup{Key: key})
}
resolve := kont.Bind(lookup("primary"), lookup)

_, first := kont.Step(resolve)
fmt.Println(first.Op().(Lookup).Key) // primary
_, second := first.Resume("node-7")
fmt.Println(second.Op().(Lookup).Key) // node-7

_, _, accepted := first.TryResume("node-8")
fmt.Println(accepted) // false
address, next := second.Resume("192.0.2.7")
fmt.Println(address, next == nil) // 192.0.2.7 true
```

请共享返回的指针，切勿复制 `Suspension` 结构体。可以反复调用 `Op()` 查看待处理的操作。`Resume`、`TryResume`、`Discard` 和 `TryDiscard` 中只有一次调用能消耗该挂起句柄。此后再调用 `Resume` 会触发 panic，调用 `TryResume` 则返回 `ok == false`。如果只有成功放弃该句柄的调用方才能报告超时，请使用 `TryDiscard`。

先检查 `ok`，再看其余返回值。下面两次请求刷新缓冲区，调用方都以 `nil` 表示没有错误。只有第一次回复使计算完成，因为调用方在第二次回复到达前已丢弃对应的挂起句柄。

```go
type Flush struct{ kont.Phantom[error] }
flush := kont.ExprPerform(Flush{})

_, live := kont.StepExpr(flush)
err, next, ok := live.TryResume(nil)
fmt.Println(err, next, ok) // <nil> <nil> true
fmt.Println(live.TryDiscard()) // false

_, abandoned := kont.StepExpr(flush)
fmt.Println(abandoned.TryDiscard()) // true
err, next, ok = abandoned.TryResume(nil)
fmt.Println(err, next, ok) // <nil> <nil> false
```

在步进索引模型中，调用方用 `StepIndex` 表示考察计算的有限前缀时还可执行的步数。它不改变 `Step`、`StepExpr` 或 `Suspension` 的运行时行为。

[可运行示例](example_step_test.go) · [如何处理挂起的计算](agents/drive-effects.md) · [步进与所有权证明](proofs/README.md)

## 复合效果

每个复合运行器都能同时处理多个效果族。两个处理错误的运行器即使返回 `Left`，也会一并返回出错前的状态。

```go
read := kont.Perform(kont.Get[int]{})
load := kont.AskReader(func(n int) kont.Eff[int] {
	return kont.PutState(n, read)
})
value, state := kont.RunStateReader(0, 3, load)
fmt.Println(value, state) // 3 3

fail := kont.ThrowError[string, int]("full")
outcome, state := kont.RunStateError[int, string](0, kont.PutState(4, fail))
fmt.Println(outcome.IsLeft(), state) // true 4

logged := kont.TellWriter("read", read)
value, state, logs := kont.RunStateWriter[int, string](5, logged)
fmt.Println(value, state, logs) // 5 5 [read]

checked := kont.Bind(load, func(n int) kont.Eff[int] {
	if n > 3 {
		return fail
	}
	return kont.Pure(n)
})
outcome, state = kont.RunReaderStateError[int, int, string](4, 0, checked)
fmt.Println(outcome.IsLeft(), state) // true 4
```

所有复合运行器都有 `Expr` 版本（`RunStateReaderExpr`、`RunStateErrorExpr`、`RunStateWriterExpr`、`RunReaderStateErrorExpr`）。

## 资源安全

### Bracket

`Bracket` 用 `RunError` 执行 `use`。其他类型的效果需在 `use` 内处理。`use` 正常返回或抛出匹配的 `Throw[E]` 时，`Bracket` 会调用 `release`。如果 Go 的 panic 传播到 `use` 外部，则会跳过 `release`。

这里 `use` 先将字节复制到字符串中，然后 `release` 将缓冲区清零。

```go
buf := []byte("abc")
work := kont.Bracket[string](
	kont.Pure(buf),
	func(b []byte) kont.Eff[struct{}] {
		clear(b)
		return kont.Pure(struct{}{})
	},
	func(b []byte) kont.Eff[string] {
		return kont.Pure(string(b))
	},
)
result, pending := kont.Step(work)
fmt.Println(pending == nil, buf) // true [0 0 0]
fmt.Println(result.GetRight())   // abc true
```

### OnError

清理成功后，`OnError` 会继续传播原错误。如果清理时抛出同类型的新错误，则改为传播新错误。

```go
body := kont.ThrowError[string, int]("short read")
work := kont.OnError(body, func(reason string) kont.Eff[struct{}] {
	fmt.Println("cleanup", reason) // cleanup short read
	return kont.Pure(struct{}{})
})
result := kont.RunError[string](work)
fmt.Println(result.GetLeft()) // short read true
```

## 去函数化求值

`Expr` 用帧表示续体。求值器以迭代方式遍历内置帧之间的链接，丢弃嵌套的 `Reify`/`Reflect` 链时也是如此。跨越嵌套桥接层恢复执行时，Go 调用栈可能增长。构建帧、执行回调、将值装箱或未命中对象池时，都可能发生堆分配。

### Return 和 Map

对 `ExprReturn` 的结果调用 `ExprMap` 或 `ExprBind` 时，传入的函数会立即执行。在这个示例中，乘法在调用 `RunPure` 之前就已完成。

```go
c := kont.ExprReturn(42)
c = kont.ExprMap(c, func(x int) int { return x * 2 })
fmt.Println(kont.RunPure(c)) // 84
```

### Bind（单子链）

```go
c := kont.ExprBind(kont.ExprReturn(10), func(x int) kont.Expr[string] {
	return kont.ExprReturn(fmt.Sprintf("value=%d", x))
})
fmt.Println(kont.RunPure(c)) // value=10
```

### 多阶段管道

```go
c := kont.ExprReturn(1)
c = kont.ExprBind(c, func(x int) kont.Expr[int] {
	return kont.ExprReturn(x + 1)
})
c = kont.ExprMap(c, func(x int) int { return x * 3 })
c = kont.ExprBind(c, func(x int) kont.Expr[int] {
	return kont.ExprMap(kont.ExprReturn(x), func(y int) int { return y + 10 })
})
fmt.Println(kont.RunPure(c)) // 16
```

### Then（丢弃结果的顺序执行）

```go
first := kont.ExprReturn("ignored")
second := kont.ExprReturn(42)
c := kont.ExprThen(first, second)
fmt.Println(kont.RunPure(c)) // 42
```

### Expr 效果

将 `ExprPerform` 与 `ExprBind`、`ExprThen` 或 `ExprMap` 组合使用。`Expr` 和 `Cont` 的标准运行器支持相同的效果族。使用自定义处理器时，调用 `HandleExpr`。

```go
comp := kont.ExprBind(kont.ExprPerform(kont.Get[int]{}), func(s int) kont.Expr[int] {
	return kont.ExprThen(kont.ExprPerform(kont.Put[int]{Value: s + 10}),
		kont.ExprPerform(kont.Get[int]{}))
})
result, state := kont.RunStateExpr[int, int](0, comp)
fmt.Println(result, state) // 10 10
```

```go
comp := kont.ExprBind(kont.ExprPerform(kont.Ask[string]{}), func(env string) kont.Expr[string] {
	return kont.ExprReturn(env)
})
result := kont.RunReaderExpr[string, string]("hello", comp)
fmt.Println(result) // hello
```

```go
comp := kont.ExprThen(kont.ExprPerform(kont.Tell[string]{Value: "log"}),
	kont.ExprReturn(42))
result, logs := kont.RunWriterExpr[string, int](comp)
fmt.Println(result, logs) // 42 [log]
```

```go
result := kont.RunErrorExpr[string, int](kont.ExprThrowError[string, int]("fail"))
fmt.Println(result.GetLeft()) // fail true
```

### 直接帧构建

直接构建帧时，确保每个类型断言都与传入该帧的值相符。

```go
expr := kont.Expr[int]{
	Value: 5,
	Frame: &kont.MapFrame[kont.Erased, kont.Erased]{
		F:    func(v kont.Erased) kont.Erased { return v.(int) * 10 },
		Next: kont.ReturnFrame{},
	},
}
fmt.Println(kont.RunPure(expr)) // 50
```

## 桥接：Reify / Reflect

`Reify(m)` 使用恒等续体运行 `m`。`StepExpr(Reify(m))` 与 `Step(m)` 观察到的第一个返回值或操作相同。如果 `Reify` 遇到操作，返回的 `Expr` 及其所有副本共享这一次执行。要开始新的执行，请对可复用的 `Cont` 再次调用 `Reify`。

```go
// Cont → Expr
cont := kont.GetState(func(s int) kont.Eff[int] {
	return kont.Pure(s * 2)
})
expr := kont.Reify(cont)
result, state := kont.RunStateExpr[int, int](5, expr)
fmt.Println(result, state) // 10 5
```

`Reflect` 将表达式的最终值传给调用方的续体。传给 `Shift` 或 `Suspend` 的函数可以跳过续体、多次调用续体，或使用续体的返回值。在这些情况下，`Reflect(Reify(m))` 和 `m` 在 `Map` 或 `Bind` 中的行为可能不同。

```go
// Expr → Cont
expr := kont.ExprBind(kont.ExprPerform(kont.Get[int]{}), func(s int) kont.Expr[int] {
	return kont.ExprReturn(s * 2)
})
cont := kont.Reflect(expr)
result, state := kont.RunState[int, int](5, cont)
fmt.Println(result, state) // 10 5
```

## 实用范式

也可以用 `Expr` 表示这两次查询。调用方先从缓存中查找，遇到未命中的键就退出循环，保留当前的挂起句柄，等待回复。这里 `node-7` 的地址稍后才到达。

```go
type Lookup struct {
	kont.Phantom[string]
	Key string
}
lookup := func(key string) kont.Expr[string] {
	return kont.ExprPerform(Lookup{Key: key})
}
resolve := kont.ExprBind(lookup("primary"), lookup)

cache := map[string]string{"primary": "node-7"}
address, pending := kont.StepExpr(resolve)
for pending != nil {
	reply, hit := cache[pending.Op().(Lookup).Key]
	if !hit {
		break
	}
	address, pending = pending.Resume(reply)
}

if pending != nil {
	fmt.Println(pending.Op().(Lookup).Key) // node-7
	address, pending = pending.Resume("192.0.2.7")
}
fmt.Println(address, pending == nil) // 192.0.2.7 true
```

使用 [`Bracket`](#bracket) 时，调用方负责处理 `acquire` 和 `release` 发出的操作。用槽位编号 `7` 回复 `Borrow`。即使 `use` 失败，下一步仍是对该槽位执行 `Release`。用 `struct{}{}` 确认释放后，即可得到最终结果 `Either[string, int]`。

```go
type Borrow struct{ kont.Phantom[int] }
type Release struct {
	kont.Phantom[struct{}]
	ID int
}

work := kont.Bracket[string](
	kont.Perform(Borrow{}),
	func(id int) kont.Eff[struct{}] {
		return kont.Perform(Release{ID: id})
	},
	func(id int) kont.Eff[int] {
		return kont.ThrowError[string, int]("bad frame")
	},
)
_, borrow := kont.Step(work)
_, release := borrow.Resume(7)
fmt.Println(release.Op().(Release).ID) // 7

outcome, next := release.Resume(struct{}{})
fmt.Println(next == nil)       // true
fmt.Println(outcome.GetLeft()) // bad frame true
```

成功放弃挂起句柄会释放续体帧并跳过剩余的回调，包括 `release` 中尚未执行的步骤。如果 `TryDiscard` 返回 `false`，说明另一次调用已消耗该句柄，其回调可能仍在运行。必须完成的清理工作应由独立的所有者负责。丢弃挂起句柄既不会取消外部 I/O，也无法据此判断何时可以安全地复用缓冲区。

## 基准测试

在模块目录中以 `GOMAXPROCS=1` 运行基准测试。

```sh
go test -run='^$' -bench='^(BenchmarkWarmCycle|BenchmarkStepProtocol)$' -benchmem -cpu=1 -benchtime=200ms -count=10 -timeout=120s .
```

`WarmCycle` 每轮使用同一个预热后的池运行四种表达式，分别测量复用、构建并执行、处理器提前返回和丢弃挂起续体的开销。`StepProtocol` 每轮由单一所有者完成一次 `Get → Put → Get` 交互，分别使用手写 Go、`Step(cont)`、`StepExpr(Reify(cont))`，或对可复用的 `Expr` 调用 `StepExpr`。比较不同版本时，请保持机器、Go 版本和 GC 设置一致，并用 `benchstat` 比较输出。

## 参考文献

- John C. Reynolds. 1972. Definitional Interpreters for Higher-Order Programming Languages. In *Proc. ACM Annual Conference (ACM '72)*. 717–740. https://doi.org/10.1145/800194.805852
- Eugenio Moggi. 1989. Computational Lambda-Calculus and Monads. In *Proc. 4th Annual Symposium on Logic in Computer Science (LICS '89)*. 14–23. https://doi.org/10.1109/LICS.1989.39155
- Olivier Danvy and Andrzej Filinski. 1990. Abstracting Control. In *Proc. 1990 ACM Conference on LISP and Functional Programming (LFP '90)*. 151–160. https://doi.org/10.1145/91556.91622
- Andrzej Filinski. 1994. Representing Monads. In *Proc. 21st ACM SIGPLAN-SIGACT Symposium on Principles of Programming Languages (POPL '94)*. 446–457. https://doi.org/10.1145/174675.178047
- David Walker and Kevin Watkins. 2001. On Regions and Linear Types (Extended Abstract). In *Proc. 6th ACM SIGPLAN International Conference on Functional Programming (ICFP '01)*. 181–192. https://doi.org/10.1145/507635.507658
- Gordon D. Plotkin and John Power. 2002. Notions of Computation Determine Monads. In *Proc. 5th International Conference on Foundations of Software Science and Computation Structures (FoSSaCS '02)*. LNCS 2303, 342–356. https://doi.org/10.1007/3-540-45931-6_24
- Gordon D. Plotkin and Matija Pretnar. 2009. Handlers of Algebraic Effects. In *Proc. 18th European Symposium on Programming (ESOP '09)*. LNCS 5502, 80–94. https://doi.org/10.1007/978-3-642-00590-9_7
- Ohad Kammar, Sam Lindley, and Nicolas Oury. 2013. Handlers in Action. In *Proc. 18th ACM SIGPLAN International Conference on Functional Programming (ICFP '13)*. 145–158. https://doi.org/10.1145/2500365.2500590
- Gordon D. Plotkin and Matija Pretnar. 2013. Handling Algebraic Effects. *Logical Methods in Computer Science* 9, 4 ( Dec. 2013), Paper 23, 36 pages. https://arxiv.org/abs/1312.1399
- Daniel Hillerström and Sam Lindley. 2018. Shallow Effect Handlers. In *Proc. 16th Asian Symposium on Programming Languages and Systems (APLAS '18)*. LNCS 11275, 415–435. https://homepages.inf.ed.ac.uk/slindley/papers/shallow-extended.pdf
- Daniel Hillerström, Sam Lindley, and Robert Atkey. 2020. Effect Handlers via Generalised Continuations. *Journal of Functional Programming* 30 (2020), e5. https://bentnib.org/handlers-cps-journal.pdf
- Wenhao Tang and Sam Lindley. 2026. Rows and Capabilities as Modal Effects. In *Proc. 53rd ACM SIGPLAN Symposium on Principles of Programming Languages (POPL '26)*. https://arxiv.org/abs/2507.10301

## 许可证

MIT 许可证。详见 [LICENSE](LICENSE)。

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
