# Stepping and ownership

For a fresh algebraic computation evaluated at the same point, `Step(m)` and `StepExpr(Reify(m))` expose the same operations and final answer to a driver making the same typed decisions. This holds for every finite interaction prefix, including repeated observations while waiting for a reply.

| Theorem in [Stepping.lean](Stepping.lean) | Correspondence to Go |
|---|---|
| `first_observation`, `capture_transfers_once`, `saved_answer_reusable` | Both entry points call the body with the same final continuation. `Reify` saves a completed answer or stores the marker in a shared cell. `StepExpr` takes a captured marker with one atomic exchange. A later attempt through another copy finds the cell empty. [Bridge](../bridge.go) |
| `prefix_simulation`, `reify_step_prefix` | Direct stepping classifies the host answer. Stepping a fresh capture yields a suspension with the same operation and marker. Each successful reply goes through the same `Suspension.resume` path. [Stepping](../step.go) |
| `bind_map`, `bind_prefix` | A one-step simulation still preserves every finite prefix when both sides pass their **returned answer** to the same continuation. The continuation may change the answer type and suspend again. [Bridge tests](../bridge_ownership_test.go) |
| `wait_keeps_pending` | A driver that has no reply can retain the suspension and call `Op()` again. The same operation and continuation are available on retry. [Suspension.Op](../step.go) |
| `discard_skips_callback` | Discard ends the interaction without invoking the pending callback. Go also releases the frames it owns. [Suspension disposal](../step.go) · [Frame disposal](../pool.go) |
| `spent_rejects`, `first_attempt_owns` | In the modification order of a shared handle’s atomic counter, the first `Add(1)` returns one. Under the documented call bound, every later resume or discard loses. A successor suspension starts with its own counter. [Claim](../affine.go) · [Go atomic operations](https://pkg.go.dev/sync/atomic) |
| `discard_observation_iff` | A caller can identify its own winning discard from the report alone exactly when the reports for a win and a loss differ. `TryDiscard` returns this bit. `Discard` omits it. [Timeout example](../example_step_test.go) |
| `owner_projection` | For any interleaving with an independently driven owner, erasing owner events preserves claim outcomes and erasing attempts preserves the owner's final state. [Late acquisition](../resource_test.go) |

The model starts at a host return or operation, with bare nil already decoded to the answer type’s zero value. The host supplies callbacks that reach the next observed boundary and replies of the declared type. The bind law attaches the continuation **after** observing the source. A raw [`Cont`](../bridge.go) given a continuation directly may skip it, invoke it repeatedly or inspect its answer. Such a computation can change behavior under `Reflect(Reify(m))`.

[`Reset`](../control.go) accepts only the reusable answer case. It rejects a pending operation before returning a computation. For an effectful delimiter, `Reflect(Reify(m))` combines single ownership of the capture with the bind law. Only the final answer reaches the outer continuation. [Control tests](../control_test.go)

Callers share the returned pointer. Total attempts on one handle fit in a `uintptr`. Winning the claim, finishing a callback and retiring external I/O are separate events. The owner law assumes its state advances only on its own events. It gives no guarantee that those events arrive. Cleanup stored solely in a pending callback can be skipped.

Lean checks the transition model. The [Go trace tests](../stepping_laws_test.go) exercise direct stepping, reification and reflection for every script of up to five decisions over two typed replies, wait and discard. A separate test holds the winning callback open while another caller tries to discard. The mapping from Go to the model is reviewed by hand.

From this directory, use the pinned Lean 4.35.0 toolchain to build and replay the module as in CI. The file prints the transitive axioms of each theorem.

```sh
lake build
lake env leanchecker -v Stepping
```

For a full check on Linux, run `lake check` with Bubblewrap available. Lake exports the project in a sandbox and checks it with Lean’s kernel.
