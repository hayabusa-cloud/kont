[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/kont.svg)](https://pkg.go.dev/code.hybscloud.com/kont)
[![Benchmarks](https://github.com/hayabusa-cloud/kont/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/kont/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/kont/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/kont)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | [简体中文](README.zh-CN.md) | [Español](README.es.md) | **日本語** | [Français](README.fr.md)

# kont

`kont` は、Go で限定継続と代数的エフェクトを扱うためのパッケージです。

## 概要

`kont` は、計算が要求する操作と、その操作を処理するコードを分けて記述できる Go パッケージです。操作は計算に必要な処理を表し、継続は応答を受け取った後に何をするかを表します。

[検索の例](#実用レシピ)では、キャッシュからプライマリノードの名前が `node-7` だとわかりますが、アドレスは見つかりません。[サスペンション](agents/drive-effects.md)は、応答待ちのアドレス検索とその継続を保持します。アドレスが届くと、呼び出し側は最初の検索を繰り返さずに計算を再開できます。

`Cont` は継続を Go の関数で表します。`Expr` は継続を明示的なフレームで表し、`kont` がそれらを反復的に評価します。どちらの表現でも、同期ハンドラで計算を実行することも、操作を一つずつ処理しながら計算を進めることもできます。

### 理論的基盤

| 概念 | 参考文献 | 実装 |
|------|----------|------|
| 継続モナド | Moggi (1989) | `Cont[R, A]` |
| 限定継続 | Danvy & Filinski (1990) | `Shift`, `Reset` |
| 代数的エフェクト | Plotkin & Pretnar (2009) | `Op`, `Handler`, `Perform`, `Handle` |
| アフィン型 | Walker & Watkins (2001) | `Affine[R, A]` |
| モナドの表現 | Filinski (1994) | `Reify`, `Reflect` |
| 脱関数化 | Reynolds (1972) | `Expr[A]`, `Frame` |

## インストール

```bash
go get code.hybscloud.com/kont
```

Go 1.27+ が必要です。

## コア型

| 型                             | 用途                                    |
|-------------------------------|---------------------------------------|
| `Cont[R, A]`                  | CPS 計算：`func(func(A) R) R`            |
| `Eff[A]`                      | エフェクトフル計算: `Cont[Resumed, A]` の型エイリアス |
| `Pure`                        | 完全な型推論で値を `Eff` にリフト                  |
| `Expr[A]`                     | 明示的な継続フレームを持つ脱関数化計算                       |
| `Shift`/`Reset`               | 限定制御演算子                               |
| `Op[O Op[O, A], A]`           | F 有界エフェクト操作インターフェース                   |
| `Handler[H Handler[H, R], R]` | F 有界エフェクトハンドラインターフェース                 |
| `Either[E, A]`                | エラー処理のための直和型                          |
| `Affine[R, A]`                | 一回限りの継続                               |
| `Suspension[A]`               | 保留中の操作とその一回限りの継続             |
| `Erased`                      | フレームチェーンの型消去された値を示す `any` の型エイリアス     |
| `Reify`/`Reflect`             | ブリッジ：Cont ↔ Expr（Filinski 1994）       |
| `StepIndex`                   | ステップ添字解釈のための有限近似レベル                   |

## 基本的な使い方

各 Go コード例は、それぞれ独立した関数の本体です。`fmt` と `code.hybscloud.com/kont` をインポートしてください。

`Run` は `Cont[A, A]` に恒等継続を渡します。エフェクトのない `Expr[A]` には `RunPure` を使います。エフェクトを同期的に処理するときは標準ランナー、`Handle`、`HandleExpr` のいずれかを使います。応答が後から届く場合は `Step` または `StepExpr` を使います。

### Return と Run

```go
m := kont.Return[int](42)
fmt.Println(kont.Run(m)) // 42
```

### Bind（モナド合成）

```go
m := kont.Bind(
	kont.Return[int](21),
	func(x int) kont.Cont[int, int] {
		return kont.Return[int](x * 2)
	},
)
fmt.Println(kont.Run(m)) // 42
```

### Shift と Reset

`Reset` は純粋な計算をその場で実行し、結果を再利用できるように保存します。`Shift` は `Reset` までの継続を捕捉します。ここでは `k` が引数を 2 倍にするため、`k(1) + k(10)` は `2 + 20` になります。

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

未処理の操作に到達すると、`Reset` は `panic` を起こします。`m` が中断する可能性がある場合は、`kont.Reflect(kont.Reify(m))` で操作を外側のランナーに渡します。捕捉した計算をコピーしても、再開できるのは全体で 1 回だけです。

### 独自のハンドラ

`Lookup` に `kont.Phantom[string]` を埋め込むと、応答の型を `string` と宣言できます。`size` の計算結果は `int` 型です。キャッシュに名前があれば、`(name, true)` で計算を再開し、`Map` で名前のバイト数を求めます。見つからなければ、`(-1, false)` で最終結果をすぐに返します。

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

## 標準エフェクト

### State（状態）

```go
comp := kont.GetState(func(s int) kont.Eff[int] {
	return kont.PutState(s+10, kont.Perform(kont.Get[int]{}))
})
result, state := kont.RunState[int, int](0, comp)
fmt.Println(result, state) // 10 10
```

### Reader（リーダー）

```go
type Config struct{ BaseURL string }
config := Config{BaseURL: "https://example.org"}
comp := kont.AskReader(func(cfg Config) kont.Eff[string] {
	return kont.Pure(cfg.BaseURL)
})
fmt.Println(kont.RunReader(config, comp)) // https://example.org
```

### Writer（ライター）

```go
comp := kont.TellWriter("log message", kont.Pure(42))
result, logs := kont.RunWriter[string, int](comp)
fmt.Println(result, logs) // 42 [log message]
```

### Error（エラー）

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

## ステッピング

`Step` は `Eff[A]` を、`StepExpr` は `Expr[A]` を、次の操作が要求されるか計算が完了するまで実行します。サスペンションが `nil` なら計算は完了です。最終的な `Resumed` が `nil` の場合は `A` のゼロ値が返るため、ポインタ型やインターフェース型では結果自体が `nil` になることもあります。

まずプライマリノードの名前を調べ、その名前からアドレスを調べます。応答を待つ間は、リクエストごとに `*Suspension` を保持します。`second` がすでにアドレスを待っていても、`primary` に対する重複した応答は `first` に渡します。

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

返されたポインタを共有し、`Suspension` 構造体はコピーしないでください。`Op()` で保留中の操作を何度でも確認できます。`Resume`、`TryResume`、`Discard`、`TryDiscard` のうち、サスペンションを消費できるのは最初の 1 回だけです。消費後に `Resume` を呼ぶとパニックが発生し、`TryResume` は `ok == false` を返します。破棄に成功した呼び出し側だけがタイムアウトを通知する場合は、`TryDiscard` を使います。

ほかの戻り値を使う前に `ok` を確認します。次の例では、2 回のフラッシュ要求に対して、どちらもエラーなしを表す `nil` を返します。2 回目は応答が届く前に呼び出し側がサスペンションを破棄したため、計算が完了するのは 1 回目だけです。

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

ステップ添字モデルでは、計算の先頭から有限個のステップを調べるときに、呼び出し側が残りのステップ数を `StepIndex` で表します。`Step`、`StepExpr`、`Suspension` の実行時の挙動は変わりません。

[実行可能な例](example_step_test.go) · [サスペンションの扱い方](agents/drive-effects.md) · [ステップ実行と所有権の証明](proofs/README.md)

## 複合エフェクト

各ランナーは複数の種類のエフェクトをまとめて処理します。エラーを扱う 2 つのランナーは、結果が `Left` でもエラー発生直前の状態を返します。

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

すべての複合ランナーには `Expr` 版があります（`RunStateReaderExpr`、`RunStateErrorExpr`、`RunStateWriterExpr`、`RunReaderStateErrorExpr`）。

## リソース安全性

### Bracket

`Bracket` は `RunError` で `use` を実行します。他の種類のエフェクトは `use` の中で処理してください。`use` が正常に戻るか、型が一致する `Throw[E]` を送出すると、`Bracket` は `release` を呼び出します。Go のパニックが `use` の外に伝播した場合は `release` を呼び出しません。

ここでは `use` がバイト列を文字列にコピーした後、`release` がバッファをゼロで埋めます。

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

後処理が成功すると、`OnError` は元のエラーを伝播させます。後処理が同じ型の別のエラーを送出した場合は、そのエラーが伝播します。

```go
body := kont.ThrowError[string, int]("short read")
work := kont.OnError(body, func(reason string) kont.Eff[struct{}] {
	fmt.Println("cleanup", reason) // cleanup short read
	return kont.Pure(struct{}{})
})
result := kont.RunError[string](work)
fmt.Println(result.GetLeft()) // short read true
```

## 脱関数化評価

`Expr` は継続をフレームで表現します。評価器は組み込みフレームのリンクを反復処理し、入れ子の `Reify`/`Reflect` チェーンを破棄する場合も同様に処理します。入れ子のブリッジをまたいで再開すると、Go のコールスタックが深くなることがあります。フレームの構築、コールバック、値のボックス化、プールミスではヒープ割り当てが発生する場合があります。

### Return と Map

`ExprReturn` の結果に `ExprMap` や `ExprBind` を適用すると、指定した関数がその場で呼ばれます。この例では、`RunPure` を呼ぶ前に乗算が行われます。

```go
c := kont.ExprReturn(42)
c = kont.ExprMap(c, func(x int) int { return x * 2 })
fmt.Println(kont.RunPure(c)) // 84
```

### Bind（モナドチェーン）

```go
c := kont.ExprBind(kont.ExprReturn(10), func(x int) kont.Expr[string] {
	return kont.ExprReturn(fmt.Sprintf("value=%d", x))
})
fmt.Println(kont.RunPure(c)) // value=10
```

### マルチステージパイプライン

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

### Then（結果を破棄する逐次実行）

```go
first := kont.ExprReturn("ignored")
second := kont.ExprReturn(42)
c := kont.ExprThen(first, second)
fmt.Println(kont.RunPure(c)) // 42
```

### Expr エフェクト

`ExprPerform` を `ExprBind`、`ExprThen`、`ExprMap` と組み合わせます。`Expr` と `Cont` の標準ランナーは同じ種類のエフェクトを扱えます。独自のハンドラには `HandleExpr` を使います。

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

### 直接フレーム構築

フレームを直接構築する場合は、各フレームに渡す値に合わせて型アサーションを記述してください。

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

## ブリッジ：Reify / Reflect

`Reify(m)` は恒等継続を渡して `m` を実行します。`StepExpr(Reify(m))` と `Step(m)` では、最初に得られる戻り値または操作は同じです。`Reify` が操作に到達すると、返された `Expr` とそのコピーは 1 回の実行を共有します。別の実行を始めるには、再利用可能な `Cont` に対して再度 `Reify` を呼び出します。

```go
// Cont → Expr
cont := kont.GetState(func(s int) kont.Eff[int] {
	return kont.Pure(s * 2)
})
expr := kont.Reify(cont)
result, state := kont.RunStateExpr[int, int](5, expr)
fmt.Println(result, state) // 10 5
```

`Reflect` は式の最終値を呼び出し元の継続に渡します。`Shift` や `Suspend` に渡した関数は、継続の呼び出しを省くことも、複数回呼び出すことも、その戻り値を使うこともできます。その場合、`Map` や `Bind` の中で `Reflect(Reify(m))` と `m` の振る舞いが異なることがあります。

```go
// Expr → Cont
expr := kont.ExprBind(kont.ExprPerform(kont.Get[int]{}), func(s int) kont.Expr[int] {
	return kont.ExprReturn(s * 2)
})
cont := kont.Reflect(expr)
result, state := kont.RunState[int, int](5, cont)
fmt.Println(result, state) // 10 5
```

## 実用レシピ

同じ 2 回の検索を `Expr` で表すこともできます。呼び出し側はキャッシュから応答を返し、キーが見つからなければループを抜けます。応答を待つ間はその時点のサスペンションを保持します。ここでは `node-7` のアドレスが後から届きます。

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

[`Bracket`](#bracket) では、呼び出し側が `acquire` と `release` の操作を処理します。`Borrow` にスロット番号 `7` を返します。`use` が失敗しても、次の操作はそのスロットの `Release` です。解放を終えて `struct{}{}` を返すと、最終結果の `Either[string, int]` が得られます。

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

サスペンションの破棄に成功すると、継続フレームが解放され、`release` の残りの処理を含む未実行のコールバックは呼び出されません。`TryDiscard` が `false` を返す場合、別の呼び出しがすでにサスペンションを消費しており、コールバックがまだ実行中のことがあります。必ず完了させる必要がある後処理は、継続とは独立して管理してください。サスペンションを破棄しても、外部の I/O はキャンセルされず、バッファを安全に再利用できる時点もわかりません。

## ベンチマーク

モジュールのディレクトリで、`GOMAXPROCS=1` で実行します。

```sh
go test -run='^$' -bench='^(BenchmarkWarmCycle|BenchmarkStepProtocol)$' -benchmem -cpu=1 -benchtime=200ms -count=10 -timeout=120s .
```

`WarmCycle` は 1 回の反復で、ウォームアップ済みの同じプールを使って 4 種類の式を実行します。式の再利用、構築と実行、ハンドラによる早期終了、サスペンションの破棄を個別に測定します。`StepProtocol` では、単一の所有者が 1 回の反復で `Get → Put → Get` の一連の操作を完了します。手書きの Go、`Step(cont)`、`StepExpr(Reify(cont))`、再利用可能な `Expr` に対する `StepExpr` の 4 通りを比較します。リビジョン間で比較する際は、マシン、Go のバージョン、GC の設定をそろえ、出力を `benchstat` で比較してください。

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

## ライセンス

MIT ライセンス。詳細は [LICENSE](LICENSE) を参照。

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
