# Drive a suspension

Call `kont.Step` on an `Eff[A]` or `kont.StepExpr` on an `Expr[A]`. A nil suspension means the result is final, even when the result itself is nil. Otherwise, keep the returned pointer with this request. Never copy the struct. Two [successive lookups](../example_step_test.go) can have the same operation and reply types.

| Situation | Caller action |
|---|---|
| Waiting for a reply | Keep the same pointer. You can inspect `Op()` repeatedly. Restarting the computation can repeat earlier effects. |
| One owner has the reply | Pass the value expected by the operation to `Resume`. Keep the returned result or successor. Calling `Resume` on a consumed handle panics. |
| A reply can race with another reply or cancellation | Call `TryResume` on the saved pointer. On `false`, ignore both other results. An earlier call may have delivered the same reply. |
| Abandoning the request | Call `Discard` if you can ignore the outcome. To report a timeout only when you win, call `TryDiscard` and report it only on `true`. On `false`, another call won and its callback may still be running. |

The one-shot claim protects the continuation. Serialize any side effects that must happen once before resumption. The total number of resume and discard attempts on one handle must fit in a `uintptr`.

Use the reply type declared at the operation site. In the [`Bracket` example](../example_step_test.go), `Borrow` expects an `int` and `Release` expects `struct{}`. Both suspensions have the same final result type, `Either[string, int]`. For `ThrowError[E, A]`, the operation `Throw[E]` omits `A`. A driver that resumes it must already know that reply type.

## Handle late replies and cleanup

Return a late slot only if you still own it. In the [timeout example](../example_step_test.go), repeated notifications for one loan share a `kont.Once` handle. Only the first notification attempts delivery. If it loses to the timeout, the provider returns the slot once. A new loan gets a fresh handle even when it reuses the same slot number.

One goroutine owns the example’s `available` slice. If callbacks for different loans can run concurrently, route slot returns to the pool owner or synchronize all access to the pool.

Keep an independent owner for [cleanup that must finish](../resource_test.go). After acquisition, `Bracket` calls `release` on a normal return or a matching throw from `use`. Drive `Release` to completion to obtain the result. Discarding that suspension skips the remaining callbacks. Neither discard method cancels external work or tells you when its buffer is safe to reuse.

## Check permission before dispatch

Give `Advance` one owner. Both drivers below dispatch before calling `Resume`. Serialize the check and the entire call with competing resume and discard attempts, including `TryDiscard`.

If permission depends on event history, take a fresh `tempo` observation `ctx` before each attempt. With `code.hybscloud.com/cove/step`, pair it with the suspension `s` using `v := step.Observe(ctx, s)`. Call `v.PendingIf(allowed)` with a non-nil predicate. With cove v0.2.1, use the equivalent check `s != nil && allowed(ctx)`.

Both checks skip the predicate on completion (`s == nil`) and return false. If permission is missing, keep the pending suspension for retry or discard it. If the check passes, keep the condition valid through dispatch and resumption.

After resumption, replace the saved result and suspension with the returned pair. After discard, drop the pointer. An old view can still pass `PendingIf` because it holds a non-nil pointer even after another caller consumes the suspension. Build each new view from the current suspension.

- [`sess.Advance`](https://pkg.go.dev/code.hybscloud.com/sess#Advance) consumes `s` only on a nil error. On `iox.ErrWouldBlock`, retry the same suspension after peer progress.
- [`takt.Advance`](https://pkg.go.dev/code.hybscloud.com/takt#Advance) consumes `s` when `iox.IsProgress(err)` is true, including on `iox.ErrMore`. Keep the returned result or successor. Blocking and failure return the original suspension. The dispatcher must retain any partial progress.

## Verify the examples

Run `go test -timeout=120s -run '^Example' -v .` from the module root. Compare the [synchronous handler](../README.md#custom-handler) with the stepped lookups. In `ExampleStepIndex`, the second turn writes only the body. Check the duplicate reply, the discarded flush, both timeout orders and release before error delivery.
