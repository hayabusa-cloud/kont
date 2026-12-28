// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

// Package kont provides delimited continuations and algebraic effects for Go 1.27
// and later. A computation requests an operation. Its continuation describes
// what to do with the reply. The caller decides how and when to supply it.
//
// For example, a computation can look up the primary node, then use its name
// to look up its address. A synchronous handler can answer both requests from
// a cache. If the address might arrive later, the caller can keep the second
// [Suspension] and resume it without repeating the first lookup.
//
// # Choosing a runner
//
// [Cont] represents continuations as Go functions. Cont[R, A] passes a value
// of type A to a continuation that returns an answer of type R. [Eff] is the
// alias Eff[A] = Cont[Resumed, A] used for effectful computations. [Expr]
// represents the remaining work as explicit frames.
//
//   - For pure computations, [Run] passes the identity continuation to a
//     Cont[A, A]. [RunWith] accepts a caller-supplied continuation.
//     [RunPure] evaluates an Expr[A] and panics if it encounters an effect.
//   - For synchronous effects, use a standard runner such as [RunState] or
//     [RunStateExpr], or supply a handler to [Handle] or [HandleExpr].
//   - For replies that may arrive later, [Step] and [StepExpr] return at
//     the next operation or when the computation finishes.
//
// # Operations and handlers
//
// Embed [Phantom] in an operation to declare its reply type. For example,
// Lookup expects a string. The computation that uses it can return an int.
//
//	type Lookup struct {
//		kont.Phantom[string]
//		Key string
//	}
//	primary := kont.Perform(Lookup{Key: "primary"})
//	size := kont.Map(primary, func(name string) int { return len(name) })
//	_, pending := kont.Step(size)
//	n, next := pending.Resume("node-7")
//	fmt.Println(n, next == nil) // 6 true
//
// [Perform] and [ExprPerform] infer the reply type from the F-bounded [Op]
// constraint. The [Handler] constraint takes the concrete handler type and
// the final answer type. At dispatch, [Operation] and [Resumed] carry values
// through interfaces. The handler must supply the right type for each path.
//
// In [HandleFunc], return (reply, true) to resume with the operation's reply,
// or (answer, false) to skip the continuation and finish with the final
// answer. For size, a cache hit can return ("node-7", true) to compute 6.
// A miss can return (-1, false) to finish without evaluating len.
//
// A driver cannot always infer the reply type from the operation alone.
// [ThrowError] and [ExprThrowError] take a reply type A, but the resulting
// [Throw] carries only the error. A driver that resumes it must know A.
//
// # Stepping and ownership
//
// [Step] and [StepExpr] return (value, nil) on completion or (zero, pending)
// at an operation. Check the suspension to distinguish the two cases.
// A nil final [Resumed] yields the zero value of the result type, which
// can itself be nil.
//
// Keep the returned pointer with its request. Never copy the [Suspension]
// struct. [Suspension.Op] can be inspected repeatedly. [Suspension.Resume]
// consumes the suspension and returns a final value or the next suspension.
// Resume panics if the suspension has already been resumed or discarded.
// [Suspension.Discard] skips the remaining callbacks.
//
// If replies and cancellation can race, use [Suspension.TryResume] and
// [Suspension.TryDiscard]. Only the winner reports true. On false, ignore
// the other results. The winning callback may still be running. [Once]
// gives an ordinary callback the same one-shot behavior through [Affine].
// Share its pointer too. The total number of attempts on either kind of
// handle must fit in a uintptr.
//
// The [StepIndex] example budgets one reply per turn. The caller checks
// the budget before dispatch and spends a credit after resuming. If credit
// runs out, keep the next suspension for a later turn or discard it.
// StepIndex does not limit execution on its own.
//
// # Composition and delimited control
//
// Use [Return] for a pure value or [Pure] for a value in Eff. [Bind] chooses
// the next computation from the previous result. [Map] transforms that
// result and [Then] discards it. [Suspend] gives a function direct access
// to its continuation.
//
// [Shift] captures the continuation up to [Reset]. Its callback can invoke
// the continuation zero or more times. Reset runs a pure computation
// immediately and saves its answer for reuse. It panics on an unhandled
// operation. To delimit an [Eff] that can suspend, use Reflect(Reify(m)).
// A pending capture and its copies share one invocation.
//
// The corresponding expression combinators are [ExprReturn], [ExprBind],
// [ExprMap] and [ExprThen]. With ExprReturn as input, ExprBind and ExprMap
// call the supplied function immediately.
//
// # Standard effects
//
//   - [RunState] and [RunStateExpr] interpret [Get], [Put] and [Modify].
//     [EvalState] returns just the result and [ExecState] just the state.
//   - [RunReader] and [RunReaderExpr] answer [Ask] from a fixed environment.
//   - [RunWriter] and [RunWriterExpr] collect output from [Tell]. [Listen]
//     pairs the result with the body's output. [Censor] transforms that output.
//   - [RunError] and [RunErrorExpr] return an [Either]. Normal completion
//     yields [Right]. A matching [Throw] yields [Left]. Use [CatchError]
//     for recovery, or [MatchEither] to handle both outcomes.
//
// The standard [Catch] handler runs the body and recovery with an error-only
// handler. Listen and Censor run their bodies with a writer-only handler.
// Handle other effects inside these computations, even when the outer
// runner combines multiple effect families.
//
// [RunStateReader] and [RunStateWriter] combine state with an environment
// or output. [RunStateError] and [RunReaderStateError] return the state
// reached even on error. Their expression counterparts are [RunStateReaderExpr],
// [RunStateWriterExpr], [RunStateErrorExpr] and [RunReaderStateErrorExpr].
//
// # Resource cleanup
//
// After acquisition, [Bracket] runs use under [RunError] and calls release
// on normal return or a matching throw. A Go panic escaping use skips release.
// The outer caller handles effects from acquire and release. [OnError]
// runs cleanup for an error caught from its body.
//
// Discard skips pending callbacks, including any remaining steps in release.
// It neither cancels external work nor establishes that a buffer is safe to
// reuse. Give cleanup that must finish an owner outside the continuation.
//
// # Reify and Reflect
//
// [Reify] runs an Eff with the identity continuation until it returns or
// yields its first operation. StepExpr(Reify(m)) observes the same first
// return or operation as Step(m). A completed result is reusable. A pending
// expression and its copies share one invocation. Call Reify again on a
// reusable computation to start another run.
//
// [Reflect] passes the final value of an Expr to its caller's continuation.
// A [Shift] or [Suspend] callback can skip its continuation, call it more
// than once, or use its answer. In those cases, Reflect(Reify(m)) can behave
// differently from m inside [Map] or [Bind].
//
// # Frames and reuse
//
// The evaluator follows built-in [Frame] links iteratively during execution
// and discard. Callbacks and resumption across nested bridges can use the Go
// call stack. Frame construction, callbacks, boxing and pool misses can allocate.
//
// [ExprSuspend] starts at a frame. [ChainFrames] composes frame chains with
// [ReturnFrame] as the identity. [Erased] marks intermediate values whose
// concrete types must match the receiving frame. Use [MapFrame.AsFrame],
// [BindFrame.AsFrame] or [ThenFrame.AsFrame] when either type parameter
// differs from Erased. Use *EffectFrame[Erased] for a custom reply callback.
//
// Reuse an expression only when all its frames and callbacks support reuse.
// [AcquireEffectFrame], [AcquireBindFrame], [AcquireThenFrame] and
// [AcquireUnwindFrame] supply single-use frames. Fill their fields before
// evaluation. The evaluator clears and recycles pooled frames as it consumes
// them or discards the remaining built-in frame chain.
package kont
