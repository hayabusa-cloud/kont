# Drive a suspension

Call `kont.Step` on an `Eff[A]` or `kont.StepExpr` on an `Expr[A]`. A nil suspension means the result is final, even when the result itself is nil. Otherwise, associate the returned pointer with this request. Two [successive lookups](../example_step_test.go) can have the same operation and reply types.

| Situation | Caller action |
|---|---|
| Waiting for a reply | Keep the same pointer. You can inspect `Op()` repeatedly. Restarting the computation can repeat earlier effects. |
| One owner has the reply | Pass the value expected by the operation to `Resume`. Keep the returned result or successor. Calling `Resume` on a consumed handle panics. |
| A reply can race with another reply or cancellation | Call `TryResume` on the saved pointer. On `false`, ignore both other results. An earlier call may have delivered the same reply. |
| Abandoning the request | Call `Discard` if you can ignore the outcome. To report a timeout only when you win, call `TryDiscard` and report it only on `true`. On `false`, another call won and its callback may still be running. |

The one-shot claim protects the continuation. Serialize any side effects that must happen once before resumption. The total number of resume and discard attempts on one handle must fit in a `uintptr`.

Use the reply type declared at the operation site. In the [`Bracket` example](../example_step_test.go), `Borrow` expects an `int` and `Release` expects `struct{}`. Both suspensions have the same final result type, `Either[string, int]`. For `ThrowError[E, A]`, the operation `Throw[E]` omits `A`. A driver that resumes it must already know that reply type.

Return a late slot only if you still own it. In the [timeout example](../example_step_test.go), repeated notifications for one loan share a `kont.Once` handle. Only the first notification attempts delivery. If it loses to the timeout, the provider returns the slot once. A new loan gets a fresh handle even when it reuses the same slot number.

One goroutine owns the example’s `available` slice. If callbacks for different loans can run concurrently, route slot returns to the pool owner or synchronize all access to the pool.

Keep an independent owner for [cleanup that must finish](../resource_test.go). After acquisition, `Bracket` calls `release` on a normal return or a matching throw from `use`. Drive `Release` to completion to obtain the result. Discarding that suspension skips the remaining callbacks. Neither discard method cancels external work or tells you when its buffer is safe to reuse.

Give `Advance` one owner. Both drivers below dispatch before calling `Resume`. Serialize the entire call with competing resume and discard attempts, including `TryDiscard`.

- [`sess.Advance`](https://pkg.go.dev/code.hybscloud.com/sess#Advance) acts on the queue. On `iox.ErrWouldBlock`, retry the same suspension after peer progress.
- [`takt.Advance`](https://pkg.go.dev/code.hybscloud.com/takt#Advance) resumes on success or `iox.ErrMore`. On `iox.ErrWouldBlock` or failure, it returns the original suspension. The dispatcher retains any partial progress.

[`cove.CheckSuspension`](https://pkg.go.dev/code.hybscloud.com/cove#CheckSuspension) checks permission without resuming. For a rule based on event history, pass the latest `tempo` observation. Keep the condition valid through the action. A failed check leaves the suspension with you.

Run `go test -timeout=120s -run '^Example(Step|StepExpr|Suspension_TryDiscard|Bracket)$' .` from the module root. Check the duplicate lookup reply, the discarded flush, both timeout orders and release before error delivery.
