[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/kont.svg)](https://pkg.go.dev/code.hybscloud.com/kont)
[![Benchmarks](https://github.com/hayabusa-cloud/kont/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/kont/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/kont/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/kont)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | [简体中文](README.zh-CN.md) | **Español** | [日本語](README.ja.md) | [Français](README.fr.md)

# kont

`kont` ofrece continuaciones delimitadas y efectos algebraicos para Go.

## Descripción general

`kont` es un paquete de Go que separa las operaciones que solicita un cálculo del código que las atiende. Una operación describe lo que necesita el cálculo. Su continuación indica qué hacer con la respuesta.

En el [ejemplo de búsqueda](#patrones-prácticos), la caché identifica a `node-7` como nodo principal, pero no contiene su dirección. Una [suspensión](agents/drive-effects.md) conserva la consulta pendiente y su continuación. Cuando llega la dirección, el llamador reanuda el cálculo sin repetir la primera consulta.

`Cont` representa las continuaciones mediante funciones de Go. `Expr` utiliza marcos explícitos que `kont` evalúa de forma iterativa. Con ambas representaciones puede atender las operaciones de forma síncrona o avanzar una operación a la vez.

### Fundamentos teóricos

| Concepto                   | Referencia               | Implementación                       |
|----------------------------|--------------------------|--------------------------------------|
| Mónada de continuación     | Moggi (1989)             | `Cont[R, A]`                         |
| Continuaciones delimitadas | Danvy & Filinski (1990)  | `Shift`, `Reset`                     |
| Efectos algebraicos        | Plotkin & Pretnar (2009) | `Op`, `Handler`, `Perform`, `Handle` |
| Tipos afines               | Walker & Watkins (2001)  | `Affine[R, A]`                       |
| Representación de mónadas  | Filinski (1994)          | `Reify`, `Reflect`                   |
| Desfuncionalización        | Reynolds (1972)          | `Expr[A]`, `Frame`                   |

## Instalación

```bash
go get code.hybscloud.com/kont
```

Requiere Go 1.27+.

## Tipos principales

| Tipo                          | Propósito                                                             |
|-------------------------------|-----------------------------------------------------------------------|
| `Cont[R, A]`                  | Computación CPS: `func(func(A) R) R`                                  |
| `Eff[A]`                      | Computación con efectos: alias de tipo para `Cont[Resumed, A]`        |
| `Pure`                        | Eleva un valor a `Eff` con inferencia de tipos completa               |
| `Expr[A]`                     | Computación desfuncionalizada con marcos de continuación explícitos   |
| `Shift`/`Reset`               | Operadores de control delimitado                                      |
| `Op[O Op[O, A], A]`           | Interfaz F-acotada de operación de efecto                             |
| `Handler[H Handler[H, R], R]` | Interfaz F-acotada de manejador de efectos                            |
| `Either[E, A]`                | Tipo suma para manejo de errores                                      |
| `Affine[R, A]`                | Continuación de un solo uso                                           |
| `Suspension[A]`               | Operación pendiente y su continuación de un solo uso                  |
| `Erased`                      | Alias de tipo para `any` que marca valores con tipo borrado en marcos |
| `Reify`/`Reflect`             | Puente: Cont ↔ Expr (Filinski 1994)                                   |
| `StepIndex`                   | Nivel finito de aproximación para interpretaciones step-indexed       |

## Uso básico

Cada ejemplo de Go corresponde al cuerpo de una función independiente. Importe `fmt` y `code.hybscloud.com/kont`.

`Run` pasa la continuación identidad a un `Cont[A, A]`. Para una `Expr[A]` sin efectos, use `RunPure`. Para manejar efectos de forma síncrona, use un ejecutor estándar, `Handle` o `HandleExpr`. Si la respuesta puede llegar más tarde, use `Step` o `StepExpr`.

### Return y Run

```go
m := kont.Return[int](42)
fmt.Println(kont.Run(m)) // 42
```

### Bind (composición monádica)

```go
m := kont.Bind(
	kont.Return[int](21),
	func(x int) kont.Cont[int, int] {
		return kont.Return[int](x * 2)
	},
)
fmt.Println(kont.Run(m)) // 42
```

### Shift y Reset

`Reset` ejecuta de inmediato un cálculo puro y guarda el resultado para reutilizarlo. `Shift` captura la continuación hasta `Reset`. Aquí `k` duplica su argumento, por lo que `k(1) + k(10)` equivale a `2 + 20`.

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

Si encuentra una operación sin manejar, `Reset` provoca un `panic`. Si `m` puede suspenderse, use `kont.Reflect(kont.Reify(m))` para pasar la operación al ejecutor externo. Una captura pendiente y sus copias comparten una sola ejecución.

### Un manejador personalizado

Incluya `kont.Phantom[string]` en `Lookup` para indicar que la respuesta es una cadena. El cálculo `size` devuelve un `int`. Si el nombre está en la caché, `(name, true)` reanuda el cálculo para que `Map` cuente los bytes del nombre. Si falta, `(-1, false)` devuelve el resultado final de inmediato.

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

## Efectos estándar

### State (estado)

```go
comp := kont.GetState(func(s int) kont.Eff[int] {
	return kont.PutState(s+10, kont.Perform(kont.Get[int]{}))
})
result, state := kont.RunState[int, int](0, comp)
fmt.Println(result, state) // 10 10
```

### Reader (lector)

```go
type Config struct{ BaseURL string }
config := Config{BaseURL: "https://example.org"}
comp := kont.AskReader(func(cfg Config) kont.Eff[string] {
	return kont.Pure(cfg.BaseURL)
})
fmt.Println(kont.RunReader(config, comp)) // https://example.org
```

### Writer (escritor)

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

## Paso a paso

`Step` ejecuta un `Eff[A]` y `StepExpr` ejecuta una `Expr[A]` hasta que el cálculo solicita la siguiente operación o termina. Una suspensión `nil` indica que el cálculo ha terminado. Si el `Resumed` final es `nil`, se obtiene el valor cero de `A`, que puede ser `nil` si `A` es un puntero o una interfaz.

Consulte primero el nombre del nodo principal y después su dirección. Conserve el puntero `*Suspension` de cada solicitud mientras espera la respuesta. Aunque `second` ya esté esperando la dirección, una respuesta duplicada a la consulta de `primary` sigue correspondiendo a `first`.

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

Comparta el puntero devuelto. Nunca copie la estructura `Suspension`. Puede consultar `Op()` varias veces. Solo una llamada a `Resume`, `TryResume`, `Discard` o `TryDiscard` puede consumir la suspensión. Si vuelve a usarla, `Resume` provoca un pánico y `TryResume` devuelve `ok == false`. Use `TryDiscard` si solo quien logra descartar la suspensión debe avisar de que se agotó el tiempo.

Compruebe `ok` antes de interpretar los demás resultados. En este ejemplo se responde con un error `nil` a dos solicitudes de vaciado de búfer. Solo la primera respuesta completa el cálculo porque se ha descartado la segunda suspensión antes de recibir la respuesta.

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

En un modelo indexado por pasos, `StepIndex` representa los pasos que le quedan al llamador para examinar un prefijo finito del cálculo. No modifica el comportamiento de `Step`, `StepExpr` ni `Suspension` durante la ejecución.

[Ejemplos ejecutables](example_step_test.go) · [Cómo gestionar una suspensión](agents/drive-effects.md) · [Pruebas de la evaluación por pasos y de la propiedad de la suspensión](proofs/README.md)

## Efectos compuestos

Cada ejecutor combina varias familias de efectos. Los dos ejecutores que manejan errores devuelven el estado alcanzado antes del error incluso cuando el resultado es `Left`.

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

Todos los ejecutores compuestos disponen de equivalentes `Expr` (`RunStateReaderExpr`, `RunStateErrorExpr`, `RunStateWriterExpr`, `RunReaderStateErrorExpr`).

## Seguridad de recursos

### Bracket

`Bracket` ejecuta `use` con `RunError`. Gestione las demás familias de efectos dentro de `use`. Si `use` termina normalmente o lanza un `Throw[E]` del tipo esperado, `Bracket` llama a `release`. Si un pánico de Go se propaga fuera de `use`, se omite esa llamada.

Aquí `use` copia los bytes en una cadena antes de que `release` ponga a cero el búfer.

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

Si la limpieza termina correctamente, `OnError` propaga el error original. Si la limpieza lanza otro error del mismo tipo, se propaga el nuevo error.

```go
body := kont.ThrowError[string, int]("short read")
work := kont.OnError(body, func(reason string) kont.Eff[struct{}] {
	fmt.Println("cleanup", reason) // cleanup short read
	return kont.Pure(struct{}{})
})
result := kont.RunError[string](work)
fmt.Println(result.GetLeft()) // short read true
```

## Evaluación desfuncionalizada

`Expr` representa las continuaciones mediante marcos. El evaluador recorre los enlaces de los marcos integrados de forma iterativa, incluso al descartar cadenas anidadas de `Reify`/`Reflect`. La reanudación a través de puentes anidados puede usar la pila de llamadas de Go. Construir marcos, ejecutar callbacks o empaquetar valores en interfaces puede requerir memoria en el heap. También puede haber asignaciones si el pool no tiene un marco disponible.

### Return y Map

Al aplicar `ExprMap` o `ExprBind` al resultado de `ExprReturn`, la función que se les pasa se ejecuta de inmediato. Aquí la multiplicación se realiza antes de llamar a `RunPure`.

```go
c := kont.ExprReturn(42)
c = kont.ExprMap(c, func(x int) int { return x * 2 })
fmt.Println(kont.RunPure(c)) // 84
```

### Bind (encadenamiento monádico)

```go
c := kont.ExprBind(kont.ExprReturn(10), func(x int) kont.Expr[string] {
	return kont.ExprReturn(fmt.Sprintf("value=%d", x))
})
fmt.Println(kont.RunPure(c)) // value=10
```

### Tubería multietapa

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

### Then (secuenciación con descarte)

```go
first := kont.ExprReturn("ignored")
second := kont.ExprReturn(42)
c := kont.ExprThen(first, second)
fmt.Println(kont.RunPure(c)) // 42
```

### Efectos Expr

Combine `ExprPerform` con `ExprBind`, `ExprThen` o `ExprMap`. Los ejecutores estándar de `Expr` manejan las mismas familias de efectos que los de `Cont`. Si usa un manejador propio, llame a `HandleExpr`.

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

### Construcción directa de marcos

Al construir los marcos directamente, compruebe que cada aserción de tipo corresponda al valor que recibe el marco.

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

## Puente: Reify / Reflect

`Reify(m)` ejecuta `m` con la continuación identidad. `StepExpr(Reify(m))` y `Step(m)` observan el mismo valor de retorno o la misma primera operación. Si `Reify` llega a una operación, la `Expr` devuelta y sus copias comparten una sola ejecución. Para iniciar otra, vuelva a llamar a `Reify` con un `Cont` reutilizable.

```go
// Cont → Expr
cont := kont.GetState(func(s int) kont.Eff[int] {
	return kont.Pure(s * 2)
})
expr := kont.Reify(cont)
result, state := kont.RunStateExpr[int, int](5, expr)
fmt.Println(result, state) // 10 5
```

`Reflect` pasa el valor final de la expresión a la continuación de quien llama. La función que se pasa a `Shift` o `Suspend` puede omitir la llamada a su continuación, invocarla varias veces o usar el valor que esta devuelve. En esos casos, `Reflect(Reify(m))` puede comportarse de forma distinta a `m` dentro de `Map` o `Bind`.

```go
// Expr → Cont
expr := kont.ExprBind(kont.ExprPerform(kont.Get[int]{}), func(s int) kont.Expr[int] {
	return kont.ExprReturn(s * 2)
})
cont := kont.Reflect(expr)
result, state := kont.RunState[int, int](5, cont)
fmt.Println(result, state) // 10 5
```

## Patrones prácticos

Las dos consultas también pueden expresarse con `Expr`. El llamador responde con los datos de la caché hasta que falta una clave. Conserve la suspensión pendiente mientras espera la respuesta. En este ejemplo, la dirección de `node-7` llega más tarde.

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

Con [`Bracket`](#bracket), quien llama se encarga de las operaciones de `acquire` y `release`. Responda a `Borrow` con el número de ranura `7`. Aunque `use` falle, la operación siguiente es `Release` para esa misma ranura. Confirme la liberación con `struct{}{}` para obtener el resultado final `Either[string, int]`.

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

Al descartar la suspensión se liberan los marcos de la continuación y se omiten las llamadas pendientes, incluidos los pasos restantes de `release`. Si `TryDiscard` devuelve `false`, otra llamada ya consumió la suspensión y su función de reanudación podría seguir ejecutándose. Asigne las tareas de limpieza obligatorias a un responsable independiente. Descartar una suspensión no cancela las operaciones de E/S externas ni indica cuándo es seguro reutilizar un búfer.

## Pruebas de rendimiento

Desde el directorio del módulo, ejecute las pruebas de rendimiento con `GOMAXPROCS=1`.

```sh
go test -run='^$' -bench='^(BenchmarkWarmCycle|BenchmarkStepProtocol)$' -benchmem -cpu=1 -benchtime=200ms -count=10 -timeout=120s .
```

Cada iteración de `WarmCycle` ejecuta cuatro formas de expresión con el mismo pool precalentado. Mide por separado la reutilización, la construcción y ejecución, la terminación anticipada por el manejador y el descarte. Cada iteración de `StepProtocol` completa un intercambio `Get → Put → Get` con un único propietario mediante código Go escrito a mano, `Step(cont)`, `StepExpr(Reify(cont))` o `StepExpr` sobre una `Expr` reutilizable. Para comparar revisiones, use la misma máquina, versión de Go y configuración del recolector de basura, y compare las salidas con `benchstat`.

## Referencias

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

## Licencia

Licencia MIT. Consulte [LICENSE](LICENSE) para más detalles.

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
