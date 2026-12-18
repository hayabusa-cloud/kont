# Drive a suspension

Call `kont.Step` on an `Eff[A]` or `kont.StepExpr` on an `Expr[A]`. A nil suspension means the result is final, even when the result itself is nil. Otherwise, associate the returned pointer with this request. Two [successive lookups](../example_step_test.go) can have the same operation and reply types.

| Situation | Caller action |
|---|---|
| Waiting for a reply | Keep the same pointer. You can inspect `Op()` repeatedly. Restarting the computation can repeat earlier effects. |
| One owner has the reply | Pass the value expected by the operation to `Resume`. Keep the returned result or successor. Calling `Resume` on a consumed handle panics. |
| A reply can race with another reply or cancellation | Deliver each reply with `TryResume` on the pointer saved for that request. Check `ok` first. On `false`, ignore both other return values and leave any successor alone. |
| Abandoning the request | Call `Discard`. If it wins, it skips the pending callbacks. If a resume won, its callback may still be running. Settle external work separately. |

The one-shot claim protects the continuation. Serialize any side effects that must happen once before resumption. The total number of resume and discard attempts on one handle must fit in a `uintptr`.

Choose the reply type from `Op()`. In the [`Bracket` example](../example_step_test.go), `Borrow` expects an `int` and `Release` expects `struct{}`. Both suspensions carry the same final result type, `Either[string, int]`. Even after `use` fails, the caller must handle `Release` to obtain that result.

When using a driver, check who resumes the suspension.

- [`sess.Advance`](https://pkg.go.dev/code.hybscloud.com/sess#Advance) acts on the queue before calling `Resume`. Serialize it with `Discard`. On `iox.ErrWouldBlock`, retry the same suspension after peer progress.
- [`takt.Advance`](https://pkg.go.dev/code.hybscloud.com/takt#Advance) resumes on success or `iox.ErrMore`. On `iox.ErrWouldBlock` or failure, it returns the original suspension. The dispatcher retains any partial progress.
- [`cove.CheckSuspension`](https://pkg.go.dev/code.hybscloud.com/cove#CheckSuspension) checks permission without resuming. For a rule based on event history, pass the latest `tempo` observation. Keep the condition valid through the action. A failed check leaves the suspension with you.

Run `go test -timeout=120s -run '^Example(Step|StepExpr|Bracket)$' .` from the module root. Check the duplicate lookup reply, the discarded flush and the release before error delivery.
