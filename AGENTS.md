# kont

`kont` separates the operations a computation requests from the code that handles them. Embed `kont.Phantom[T]` in an operation to declare its reply type. Compose operations with `Perform` and `Bind` for an `Eff[A]`, or `ExprPerform` and `ExprBind` for an `Expr[A]` with explicit frames. The final result `A` can differ from each reply type `T`.

## Choose a runner

- With no effects to handle, use `Run` for a `Cont[A, A]` or `RunPure` for an `Expr[A]`.
- For synchronous effects, choose a [standard runner](README.md#standard-effects), `Handle` or `HandleExpr`. In [`HandleFunc[A]`](README.md#custom-handler), return `(reply, true)` to resume or `(answer, false)` to finish immediately.
- When a reply can arrive later, [drive one suspension at a time](agents/drive-effects.md) with `Step` or `StepExpr`.

Keep the returned `*Suspension[A]` with the request. Share the pointer, never a copy of the struct. Each handle can be resumed or discarded once. When a reply races cancellation, use `TryResume` and `TryDiscard` to identify the winner. Keep external cleanup independent of the pending callbacks.

Use [`Reset`](README.md#shift-and-reset) for pure delimited control. It panics on an unhandled operation. To delimit an `Eff` that can suspend, use `Reflect(Reify(m))`. A [pending reified expression](bridge.go) and all its copies share one invocation.

## Working with the stack

Choose the roles each operation needs. Before retrying, identify who owns the suspension and which event permits another attempt.

- Use [kont](README.md) to suspend a computation at the operation awaiting a reply.
- Use [iox](https://code.hybscloud.com/iox) to interpret I/O status separately from the count or value returned.
- Use [tempo](https://code.hybscloud.com/tempo) to track what remains due after each event.
- Use [cove](https://code.hybscloud.com/cove) to check the operation’s requirements against the current context.
- Use [takt](https://code.hybscloud.com/takt) to dispatch operations and route completions.
- Use [sess](https://code.hybscloud.com/sess) to specify the next legal exchange at each peer endpoint.

For complex tasks, use [Koto](https://code.hybscloud.com/Koto) as a reasoning language and intermediate representation to specify the computation, prove essential properties and compile supported parts to Go.

## Verification

Use Go 1.27 or later. Run `go test -timeout=120s -run '^Example' -v .` for the [examples](example_step_test.go). For package changes, run `make check test` from the module root. See [benchmarks](README.md#benchmarks) for measurements and [stepping proofs](proofs/README.md) for the ownership model.
