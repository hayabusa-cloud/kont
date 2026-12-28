[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/kont.svg)](https://pkg.go.dev/code.hybscloud.com/kont)
[![Benchmarks](https://github.com/hayabusa-cloud/kont/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/kont/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/kont/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/kont)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**English** | [简体中文](README.zh-CN.md) | [Español](README.es.md) | [日本語](README.ja.md) | [Français](README.fr.md)

# kont

`kont` provides delimited continuations and algebraic effects for Go.

## Overview

`kont` is a Go package that separates the operations a computation requests from the code that handles them. An operation describes what the computation needs. Its continuation describes what to do with the reply.

In the [lookup example](#practical-recipes), the cache identifies `node-7` as the primary node but has no address for it. A [suspension](agents/drive-effects.md) holds the pending address lookup and its continuation. When the address arrives, the caller resumes the computation without repeating the first lookup.

`Cont` represents continuations as Go functions. `Expr` uses explicit frames that `kont` evaluates iteratively. With either representation, you can handle operations synchronously or step through them one at a time.

### Theoretical Foundations

| Concept | Reference | Implementation |
|---------|-----------|----------------|
| Continuation Monad | Moggi (1989) | `Cont[R, A]` |
| Delimited Continuations | Danvy & Filinski (1990) | `Shift`, `Reset` |
| Algebraic Effects | Plotkin & Pretnar (2009) | `Op`, `Handler`, `Perform`, `Handle` |
| Affine Types | Walker & Watkins (2001) | `Affine[R, A]` |
| Representing Monads | Filinski (1994) | `Reify`, `Reflect` |
| Defunctionalization | Reynolds (1972) | `Expr[A]`, `Frame` |

## Installation

```bash
go get code.hybscloud.com/kont
```

Requires Go 1.27+.

## Core Types

| Type                          | Purpose                                                        |
|-------------------------------|----------------------------------------------------------------|
| `Cont[R, A]`                  | CPS computation: `func(func(A) R) R`                           |
| `Eff[A]`                      | Effectful computation: type alias for `Cont[Resumed, A]`       |
| `Pure`                        | Lift a value into `Eff` with full type inference               |
| `Expr[A]`                     | Defunctionalized computation with explicit continuation frames |
| `Shift`/`Reset`               | Delimited control operators                                    |
| `Op[O Op[O, A], A]`           | F-bounded effect operation interface                           |
| `Handler[H Handler[H, R], R]` | F-bounded effect handler interface                             |
| `Either[E, A]`                | Sum type for error handling                                    |
| `Affine[R, A]`                | One-shot continuation                                          |
| `Suspension[A]`               | Pending operation and its one-shot continuation                |
| `Erased`                      | Type alias for `any` marking type-erased frame values          |
| `Reify`/`Reflect`             | Bridge: Cont ↔ Expr (Filinski 1994)                            |
| `StepIndex`                   | Finite approximation level for step-indexed interpretations    |

## Basic Usage

Each Go example is a separate function body. Import `fmt` and `code.hybscloud.com/kont`.

`Run` passes the identity continuation to a `Cont[A, A]`. For an effect-free `Expr[A]`, use `RunPure`. To handle effects synchronously, use a standard runner, `Handle` or `HandleExpr`. If a reply can arrive later, use `Step` or `StepExpr`.

### Return and Run

```go
m := kont.Return[int](42)
fmt.Println(kont.Run(m)) // 42
```

### Bind (Monadic Composition)

```go
m := kont.Bind(
	kont.Return[int](21),
	func(x int) kont.Cont[int, int] {
		return kont.Return[int](x * 2)
	},
)
fmt.Println(kont.Run(m)) // 42
```

### Shift and Reset

`Reset` runs a pure computation immediately and saves its answer for reuse. `Shift` captures the continuation up to `Reset`. Here `k` doubles its argument, so `k(1) + k(10)` gives `2 + 20`.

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

`Reset` panics on an unhandled operation. If `m` can suspend, use `kont.Reflect(kont.Reify(m))` to pass the operation to the enclosing runner. A pending capture and its copies share one run.

### Custom Handler

Embed `kont.Phantom[string]` to declare that `Lookup` expects a string. The computation `size` returns an `int`. On a cache hit, `(name, true)` resumes the computation with the name so `Map` can count its bytes. On a miss, `(-1, false)` returns the final answer immediately.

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

## Standard Effects

### State

```go
comp := kont.GetState(func(s int) kont.Eff[int] {
	return kont.PutState(s+10, kont.Perform(kont.Get[int]{}))
})
result, state := kont.RunState[int, int](0, comp)
fmt.Println(result, state) // 10 10
```

### Reader

```go
type Config struct{ BaseURL string }
config := Config{BaseURL: "https://example.org"}
comp := kont.AskReader(func(cfg Config) kont.Eff[string] {
	return kont.Pure(cfg.BaseURL)
})
fmt.Println(kont.RunReader(config, comp)) // https://example.org
```

### Writer

```go
comp := kont.TellWriter("log message", kont.Pure(42))
result, logs := kont.RunWriter[string, int](comp)
fmt.Println(result, logs) // 42 [log message]
```

### Error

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

## Stepping

`Step` runs an `Eff[A]` and `StepExpr` runs an `Expr[A]` up to the next operation or return. A nil suspension marks completion. A nil final `Resumed` yields the zero value of `A`, so a pointer or interface result can itself be nil.

Look up the primary node, then its address. Keep each request’s `*Suspension` while waiting for its reply. A duplicate reply for `primary` still goes to `first` while `second` waits for the address.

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

Share the returned pointer. Never copy the `Suspension` struct. You can inspect `Op()` repeatedly. Only one call to `Resume`, `TryResume`, `Discard` or `TryDiscard` can consume the suspension. On reuse, `Resume` panics and `TryResume` returns `ok == false`. Use `TryDiscard` when only the winner should report a timeout.

Check `ok` before interpreting the other results. Both flush requests receive a nil error. Only the first reply completes the computation because the caller has already discarded the second suspension.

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

In a step-indexed model, `StepIndex` represents the caller’s remaining step budget for a finite prefix of the computation. It does not change how `Step`, `StepExpr` or `Suspension` behave.

[Runnable examples](example_step_test.go) · [Driving a suspension](agents/drive-effects.md) · [Stepping and ownership proofs](proofs/README.md)

## Composed Effects

Each runner handles several effect families together. Both error runners return the state reached before the error, even when the result is `Left`.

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

All composed runners have `Expr` equivalents (`RunStateReaderExpr`, `RunStateErrorExpr`, `RunStateWriterExpr`, `RunReaderStateErrorExpr`).

## Resource Safety

### Bracket

`Bracket` runs `use` under `RunError`. Handle other effect families inside `use`. A normal return or a matching `Throw[E]` triggers `release`. A Go panic escaping `use` skips it.

Here `use` copies the bytes into a string before `release` clears the buffer.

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

If cleanup succeeds, `OnError` propagates the original error. If cleanup throws another error of the same type, that error takes its place.

```go
body := kont.ThrowError[string, int]("short read")
work := kont.OnError(body, func(reason string) kont.Eff[struct{}] {
	fmt.Println("cleanup", reason) // cleanup short read
	return kont.Pure(struct{}{})
})
result := kont.RunError[string](work)
fmt.Println(result.GetLeft()) // short read true
```

## Defunctionalized Evaluation

`Expr` represents continuations as frames. The evaluator follows built-in frame links iteratively, including when discarding nested `Reify`/`Reflect` chains. Resuming across nested bridges can use the Go call stack. Frame construction, callbacks, boxing, and pool misses can allocate.

### Return and Map

With `ExprReturn` as input, `ExprMap` and `ExprBind` call the supplied function immediately. Here the multiplication happens before the call to `RunPure`.

```go
c := kont.ExprReturn(42)
c = kont.ExprMap(c, func(x int) int { return x * 2 })
fmt.Println(kont.RunPure(c)) // 84
```

### Bind

```go
c := kont.ExprBind(kont.ExprReturn(10), func(x int) kont.Expr[string] {
	return kont.ExprReturn(fmt.Sprintf("value=%d", x))
})
fmt.Println(kont.RunPure(c)) // value=10
```

### Multi-Stage Pipeline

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

### Then

```go
first := kont.ExprReturn("ignored")
second := kont.ExprReturn(42)
c := kont.ExprThen(first, second)
fmt.Println(kont.RunPure(c)) // 42
```

### Expr Effects

Use `ExprPerform` with `ExprBind`, `ExprThen` or `ExprMap`. The standard `Expr` runners handle the same effect families as their `Cont` counterparts. For a custom handler, use `HandleExpr`.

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

### Direct Frame Construction

When building frames directly, match each type assertion to the value passed to that frame.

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

## Reify / Reflect

`Reify(m)` runs `m` with the identity continuation. `StepExpr(Reify(m))` observes the same first return or operation as `Step(m)`. If `Reify` reaches an operation, the returned `Expr` and its copies share one invocation. Call `Reify` again on a reusable `Cont` for another run.

```go
// Cont → Expr
cont := kont.GetState(func(s int) kont.Eff[int] {
	return kont.Pure(s * 2)
})
expr := kont.Reify(cont)
result, state := kont.RunStateExpr[int, int](5, expr)
fmt.Println(result, state) // 10 5
```

`Reflect` passes the expression’s final value to the caller’s continuation. A `Shift` or `Suspend` callback can skip its continuation, call it more than once, or use the answer it returns. In those cases, `Reflect(Reify(m))` can behave differently from `m` inside `Map` or `Bind`.

```go
// Expr → Cont
expr := kont.ExprBind(kont.ExprPerform(kont.Get[int]{}), func(s int) kont.Expr[int] {
	return kont.ExprReturn(s * 2)
})
cont := kont.Reflect(expr)
result, state := kont.RunState[int, int](5, cont)
fmt.Println(result, state) // 10 5
```

## Practical Recipes

The same two lookups can run as an `Expr`. The caller answers from the cache until a key is missing. Keep the pending suspension across the wait. Here the address for `node-7` arrives later.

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

With [`Bracket`](#bracket), the caller handles operations from `acquire` and `release`. Reply to `Borrow` with slot number `7`. Even though `use` fails, the next operation is `Release` for that slot. Acknowledge it with `struct{}{}` to receive the final `Either[string, int]`.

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

A winning discard releases the continuation frames and skips the remaining callbacks, including any pending steps in `release`. If `TryDiscard` returns `false`, another caller won and its callback may still be running. Keep an independent owner for cleanup that must finish. Discarding a suspension neither cancels external I/O nor tells you when a buffer is safe to reuse.

## Benchmarks

From the module directory, run the benchmarks with `GOMAXPROCS=1`.

```sh
go test -run='^$' -bench='^(BenchmarkWarmCycle|BenchmarkStepProtocol)$' -benchmem -cpu=1 -benchtime=200ms -count=10 -timeout=120s .
```

One `WarmCycle` iteration runs four expression shapes on a warm pool. It measures reuse, construction and execution, early handler return, and discard separately. One `StepProtocol` iteration completes a single-owner `Get → Put → Get` exchange using hand-written Go, `Step(cont)`, `StepExpr(Reify(cont))`, or `StepExpr` on a reusable `Expr`. To compare revisions, keep the machine, Go version, and GC settings fixed and compare the outputs with `benchstat`.

## References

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

## License

MIT License. See [LICENSE](LICENSE) for details.

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
