// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

// Package kont provides continuation-passing style primitives and algebraic effects
// for Go 1.27 and later.
//
// The core type [Cont] represents a computation that accepts a continuation
// and produces a final result. This encoding enables delimited control operators
// such as [Shift] and [Reset] for capturing and manipulating continuations.
//
// # Design Philosophy
//
// kont provides:
//   - Minimal but complete interfaces for continuations, control, and effects
//   - F-bounded polymorphism for compile-time dispatch and devirtualization
//   - Iterative evaluation of explicit continuation frames
//
// # F-Bounded Architecture
//
// The package uses Go 1.26 F-bounded polymorphism (type T[P T[P]]) as a core
// architectural principle. This enables:
//
//   - Compile-time knowledge of concrete types at monomorphization time
//   - Potential devirtualization of dispatch calls by the compiler
//   - Typed dispatch in the effect-handling trampoline
//
// Key F-bounded interfaces:
//
//   - [Op]: type Op[O Op[O, A], A any] where operations know their concrete type
//   - [Handler]: type Handler[H Handler[H, R], R any] where handlers know their concrete type
//
// # Core Operations
//
// Minimal monad operations:
//
//   - [Return]: Lift a pure value into a continuation
//   - [Bind]: Sequence two continuations
//
// Derived operations:
//
//   - [Map]: Apply a function to the result, equivalent to Bind(m, func(a) Return(f(a)))
//   - [Then]: Sequence discarding first result, equivalent to Bind(m, func(_) n)
//
// Convenience:
//
//   - [Eff]: Effectful computation type alias for Cont[Resumed, A]
//   - [Pure]: Lift a value into [Eff] with full type inference
//
// Execution:
//
//   - [Suspend]: Create a continuation from a CPS function
//   - [Run]: Apply a computation to the identity continuation
//   - [RunWith]: Apply a computation to a caller-supplied continuation
//
// # Delimited Control
//
//   - [Shift]: Capture the current continuation up to [Reset]
//   - [Reset]: Evaluate a delimited computation immediately and save its answer
//
// # Stepping Boundary
//
// [Step] and [StepExpr] provide one-effect-at-a-time evaluation for external
// runtimes that drive computation asynchronously (e.g., event loops).
// Unlike [Handle]/[HandleExpr], which run a synchronous trampoline to completion,
// the stepping API yields control at each effect suspension.
// [StepIndex] is the explicit finite approximation level used by callers that
// interpret these suspension prefixes as a step-indexed model; it is a semantic
// fuel witness and does not alter [Suspension]'s affine runtime behavior.
// Callers that need explicit proof fuel decrement their own StepIndex while
// driving the ordinary suspension boundary:
//
//	n := kont.StepIndex(1000)
//	result, susp := kont.Step(computation)
//	for susp != nil && !n.IsZero() {
//	    result, susp = susp.Resume(handleOp(susp.Op()))
//	    n = n.MustPrev()
//	}
//
// A nil final [Resumed] yields the zero value of the result type. A nil pointer
// or interface is a valid result. [Step] and [StepExpr] signal completion with
// a nil suspension, including when the result itself is nil.
//
//   - [Step]: Drive a [Cont] computation until it completes or suspends
//   - [StepExpr]: Drive an [Expr] computation until it completes or suspends
//   - [Suspension]: Pending operation with one-shot resumption handle
//   - [Suspension.Op]: Returns the effect operation that caused the suspension
//   - [Suspension.Resume]: Advance to the next suspension or completion (panics on reuse)
//   - [Suspension.TryResume]: Returns false if the suspension was already consumed
//   - [Suspension.Discard] drops a pending continuation without invoking it.
//   - [Suspension.TryDiscard] also reports whether this call consumed it.
//
// Returns (value, nil) on completion, or (zero, [*Suspension]) when pending.
// Each [Suspension] can be resumed or discarded once. A failed attempt
// can return while the winning callback is still running.
//
// # Algebraic Effects
//
// Effects are defined as types implementing the F-bounded [Op] constraint,
// and handlers interpret these effects via the F-bounded [Handler] interface.
// Handler dispatch returns (resumeValue, true) to continue the computation,
// or (finalResult, false) to short-circuit.
//
//   - [Op]: F-bounded effect operation interface
//   - [Phantom]: Embeddable zero-size [Op] result marker
//   - [Operation]: Runtime type for effect operations
//   - [Resumed]: Runtime type for resumption values
//   - [Handler]: F-bounded effect interpreter interface
//   - [Perform]: Trigger an effect operation
//   - [Handle]: Run a computation with an F-bounded effect handler
//   - [HandleFunc]: Create a handler from a dispatch function
//
// # Standard Effects
//
// All standard handler constructors return concrete types to enable
// F-bounded inference. Operations implement dispatch methods (e.g. DispatchState)
// called through structural assertions in handlers.
//
// State effect for mutable state threading:
//
//   - [Get], [Put], [Modify]: Effect operations
//   - [GetState], [PutState], [ModifyState]: Fused convenience constructors (Cont)
//   - [StateHandler]: Creates a State handler (returns *stateHandler and state getter)
//   - [RunState], [EvalState], [ExecState]: Run with State effect (Cont)
//   - [RunStateExpr]: Run with State effect (Expr)
//
// Reader effect for read-only environment:
//
//   - [Ask]: Effect operation
//   - [AskReader], [MapReader]: Fused convenience constructors (Cont)
//   - [ReaderHandler]: Creates a Reader handler (returns *readerHandler)
//   - [RunReader]: Run with Reader effect (Cont)
//   - [RunReaderExpr]: Run with Reader effect (Expr)
//
// Writer effect for accumulating output:
//
//   - [WriterContext]: Shared context for writer dispatch
//   - [Tell], [Listen], [Censor]: Effect operations
//   - [TellWriter]: Fused convenience constructor (Cont)
//   - [ListenWriter], [CensorWriter]: Convenience wrappers (Cont, delegate to Perform)
//   - [WriterHandler]: Creates a Writer handler (returns *writerHandler and output getter)
//   - [RunWriter], [ExecWriter]: Run with Writer effect (Cont)
//   - [RunWriterExpr]: Run with Writer effect (Expr)
//   - [Pair]: Tuple type for Listen results
//
// Error effect for exception-like control flow:
//
//   - [Throw], [Catch]: Effect operations
//   - [ErrorContext]: Shared context for error dispatch
//   - [Throw].DispatchError: sets error in context, returns (struct{}{}, true)
//   - [Catch].DispatchError: runs body with RunError internally
//   - [ThrowError], [CatchError]: Convenience constructors (Cont)
//   - [ExprThrowError]: Throw an error in Expr with a caller-selected result type
//   - [RunError]: Run with Error effect (Cont), returns [Either]
//   - [RunErrorExpr]: Run with Error effect (Expr), returns [Either]
//
// # Composed Effects
//
// Multi-effect handlers dispatch multiple effect families from a single handler.
// Combined runners eliminate handler-layer overhead for multi-effect hot paths.
//
// State + Reader:
//
//   - [RunStateReader]: Run with State + Reader (Cont)
//   - [RunStateReaderExpr]: Run with State + Reader (Expr)
//
// State + Error (state always available, even on error):
//
//   - [RunStateError]: Run with State + Error (Cont), returns ([Either], S)
//   - [EvalStateError]: Returns only the Either result
//   - [ExecStateError]: Returns only the final state
//   - [RunStateErrorExpr]: Run with State + Error (Expr)
//
// State + Writer:
//
//   - [RunStateWriter]: Run with State + Writer (Cont), returns (A, S, []W)
//   - [RunStateWriterExpr]: Run with State + Writer (Expr)
//
// Reader + State + Error:
//
//   - [RunReaderStateError]: Run with Reader + State + Error (Cont), returns ([Either], S)
//   - [RunReaderStateErrorExpr]: Run with Reader + State + Error (Expr)
//
// # Either Type
//
// [Either] represents success (Right) or failure (Left):
//
//   - [Left], [Right]: Constructors
//   - [Either.IsLeft], [Either.IsRight]: Predicates
//   - [Either.GetLeft], [Either.GetRight]: Accessors
//   - [MatchEither]: Pattern matching
//   - [MapEither]: Functor map over Right
//   - [FlatMapEither]: Monadic bind
//   - [MapLeftEither]: Transform Left value
//
// # Resource Safety
//
//   - [Bracket] calls release after [RunError] returns a value or error from use.
//   - [OnError] runs cleanup for an error caught from its body.
//
// Discard skips pending callbacks, including any remaining steps in release.
// Keep an independent owner for cleanup that must survive abandonment.
//
// # Affine Continuations
//
// [Affine] wraps a continuation with one-shot enforcement:
//
//   - [Once]: Create an affine continuation
//   - [Affine.Resume]: Invoke (panics on reuse)
//   - [Affine.TryResume]: Returns false if the continuation was already consumed
//   - [Affine.Discard] drops a pending callback without invoking it.
//   - [Affine.TryDiscard] also reports whether this call consumed it.
//
// # Bridge: Reify / Reflect
//
// [Reify] runs a Cont[Resumed, A] with the identity continuation.
// StepExpr(Reify(m)) observes the same first return or operation as Step(m).
// If an operation is pending, the resulting Expr[A] and its copies share one
// invocation. Call Reify again on a reusable Cont for another run.
//
// [Reflect] passes the final value of an Expr to its caller's continuation.
// A [Shift] or [Suspend] callback can skip its continuation, call it more
// than once, or use its answer. In those cases, Reflect(Reify(m)) can behave
// differently from m inside [Map] or [Bind].
//
// # Defunctionalized Evaluation
//
// Defunctionalization (Reynolds 1972) represents continuations as explicit
// frames in [Expr]. The closure-based [Cont] tracks the answer type R at
// compile time. Evaluation and disposal follow built-in frame links
// iteratively. Callbacks and resumption across nested bridges can use the Go
// call stack. Frame construction, callbacks, boxing, and pool misses can allocate.
//
// Type-erased values:
//
//   - [Erased]: Type alias for any, marking type-erased intermediate values
//     in the frame chain. Concrete types are recovered via type assertions
//     at frame boundaries. Frame type parameters use [Erased] (e.g.
//     BindFrame[Erased, Erased]) to document the type-erasure boundary.
//
// [Frame] is the evaluator's instruction type. A [MapFrame], [BindFrame], or
// [ThenFrame] with both parameters set to [Erased] can be stored directly.
// For other type arguments, use [MapFrame.AsFrame], [BindFrame.AsFrame], or
// [ThenFrame.AsFrame] when storing the frame in a continuation.
//
//   - [ReturnFrame]: Computation complete
//   - [BindFrame]: Monadic sequencing
//   - [MapFrame]: Functor transformation
//   - [ThenFrame]: Sequencing with discard
//   - [UnwindFrame]: Data-oriented frame with static function pointer (fast-path dispatch)
//   - [EffectFrame]: Suspended effect operation (carries [Operation] for dispatch)
//
// Constructors and combinators:
//
//   - [ExprReturn]: Create completed computation
//   - [ExprBind]: Sequence computations
//   - [ExprMap]: Transform result
//   - [ExprThen]: Sequence with discard
//   - [ExprPerform]: Perform an effect operation with an identity continuation
//   - [ExprSuspend]: Create suspended computation
//   - [ChainFrames]: Compose frame chains
//   - [RunPure]: Iteratively evaluate pure computation (panics on effects)
//   - [HandleExpr]: Evaluate with F-bounded effect handler
//
// # Frame Pools
//
// Pool functions acquire pre-allocated frames from sync.Pool for single-use
// Expr construction. The evaluator releases pooled frames after consumption.
// Pooled frames assume affine (at-most-once) evaluation; the evaluator zeroes
// all fields on release. Do not use pooled frames in Expr values that may be
// evaluated more than once.
//
//   - [AcquireEffectFrame]: Acquire pooled [EffectFrame]
//   - [AcquireBindFrame]: Acquire pooled [BindFrame]
//   - [AcquireThenFrame]: Acquire pooled [ThenFrame]
//   - [AcquireUnwindFrame]: Acquire pooled [UnwindFrame]
//
// # Example
//
//	type Ask[A any] struct{ kont.Phantom[A] }
//
//	comp := kont.Bind(
//		kont.Perform(Ask[int]{}),
//		func(x int) kont.Eff[int] {
//			return kont.Pure(x * 2)
//		},
//	)
//
//	result := kont.Handle(comp, kont.HandleFunc[int](func(op kont.Operation) (kont.Resumed, bool) {
//		switch op.(type) {
//		case Ask[int]:
//			return 21, true // resume with 21
//		default:
//			panic("kont: unhandled effect")
//		}
//	}))
//	// result == 42
package kont
