# kont

Use `kont` with Go 1.27 or later to describe a computation separately from the code that handles its effects. Embed `kont.Phantom[T]` in an operation to declare its reply type. Compose operations with `Perform` and `Bind` for an `Eff[A]`, or `ExprPerform` and `ExprBind` for an `Expr[A]` with explicit frames. The final result `A` can differ from each reply type `T`.

- With no effects to handle, use `Run` for a `Cont[A, A]` or `RunPure` for an `Expr[A]`.
- For synchronous effects, choose a [standard runner](README.md#standard-effects), `Handle` or `HandleExpr`. In `HandleFunc[A]`, return `(reply, true)` to resume or `(answer, false)` to finish immediately.
- When a reply can arrive later, [drive one suspension at a time](agents/drive-effects.md) with `Step` or `StepExpr`.

Keep the returned `*Suspension[A]` with the request. Share the pointer, never a copy of the struct. Each handle can be resumed or discarded once. When a reply races cancellation, use `TryResume` and `TryDiscard` to identify the winner. Keep external cleanup independent of the pending callbacks. A [pending reified expression](bridge.go) and all its copies also share one invocation.

From the module root, run `go vet ./...` and `go test -race -timeout=120s ./...`. See [benchmarks](README.md#benchmarks) for measurements and [stepping proofs](proofs/README.md) for the ownership model.
