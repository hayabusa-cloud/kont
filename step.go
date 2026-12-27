// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package kont

import "sync/atomic"

// Stepping boundary for external runtimes.
// Step/StepExpr provide shallow one-effect-at-a-time evaluation,
// unlike Handle/HandleExpr which run a synchronous trampoline to completion.

// Suspension holds a pending effect operation and its one-shot continuation.
// Share the returned pointer. Copying a pending Suspension lets both copies
// claim the same continuation.
//
// Resume, TryResume, Discard, and TryDiscard may compete for the same handle.
// Their total call count on one handle must fit in a uintptr.
// Only the first claim succeeds. A successful resume can yield a new suspension.
type Suspension[A any] struct {
	attempts atomic.Uintptr
	op       Operation
	cont     *genericMarker       // Pending CPS operation
	ef       *EffectFrame[Erased] // Optional Expr callback, nil for a primitive perform
	rest     Frame                // Remaining Expr frames
}

// Op returns the operation that caused the suspension. A driver may inspect
// it repeatedly before resuming or discarding the suspension.
func (s *Suspension[A]) Op() Operation { return s.op }

// Resume advances the computation with the given value.
// Returns either a completed value (with nil suspension) or the next suspension.
// Panics if the suspension has already been resumed or discarded.
func (s *Suspension[A]) Resume(v Resumed) (A, *Suspension[A]) {
	if !claimOnce(&s.attempts) {
		panic("kont: suspension resumed twice")
	}
	return s.resume(v)
}

// TryResume attempts to advance the computation.
// Returns (value, suspension, true) on success, or (zero, nil, false) if already used.
// On false, this call did not deliver v. A previous call may have
// delivered the same value. Track ownership of resources in v separately.
func (s *Suspension[A]) TryResume(v Resumed) (A, *Suspension[A], bool) {
	if !claimOnce(&s.attempts) {
		var zero A
		return zero, nil, false
	}
	value, next := s.resume(v)
	return value, next, true
}

// resume owns the payload after a successful claim.
func (s *Suspension[A]) resume(v Resumed) (A, *Suspension[A]) {
	if m := s.cont; m != nil {
		s.cont = nil
		return classifyResumed[A](m.Resume(v))
	}
	f, rest := s.ef, s.rest
	s.ef, s.rest = nil, nil
	if f != nil {
		v = resumeEffectFrame(f, v)
	}
	if _, done := rest.(ReturnFrame); done {
		return valueOrZero[A](v), nil
	}
	return stepFrames[A](v, rest)
}

// Discard consumes a pending suspension without resuming it.
// If a resume already won, its callback may still be running when Discard returns.
// Use [Suspension.TryDiscard] if the caller needs to know whether it won.
func (s *Suspension[A]) Discard() {
	s.TryDiscard()
}

// TryDiscard reports whether this call claimed the suspension and released
// its continuation frames without running the pending callbacks. On false,
// another call won and its callback may still be running.
// Neither result cancels external work or establishes that it has finished.
func (s *Suspension[A]) TryDiscard() bool {
	if !claimOnce(&s.attempts) {
		return false
	}
	if m := s.cont; m != nil {
		s.cont = nil
		discardMarker(m)
		return true
	}
	f, rest := s.ef, s.rest
	s.ef, s.rest = nil, nil
	if f != nil {
		releaseEffectFrame(f)
	}
	releaseFrameChain(rest)
	return true
}

// Step drives a Cont[Resumed, A] computation until it either completes or
// suspends on an effect operation.
// Returns (value, nil) if the computation completed, or (zero, suspension) if pending.
//
// Example:
//
//	result, susp := Step(computation)
//	for susp != nil {
//	    v := handleOp(susp.Op())
//	    result, susp = susp.Resume(v)
//	}
func Step[A any](m Cont[Resumed, A]) (A, *Suspension[A]) {
	result := m(toResumed[A])
	return classifyResumed[A](result)
}

// classifyResumed examines a Resumed value and classifies it as either
// a completed value or a suspension carrying the continuation state.
func classifyResumed[A any](result Resumed) (A, *Suspension[A]) {
	if s, ok := result.(*genericMarker); ok {
		var zero A
		return zero, &Suspension[A]{
			op:   s.Op(),
			cont: s,
		}
	}
	if result == nil {
		var zero A
		return zero, nil
	}
	return result.(A), nil
}

// StepExpr drives an Expr[A] computation until it either completes or
// suspends on an effect operation.
// Returns (value, nil) if the computation completed, or (zero, suspension) if pending.
func StepExpr[A any](m Expr[A]) (A, *Suspension[A]) {
	switch f := m.Frame.(type) {
	case ReturnFrame:
		return m.Value, nil
	case *chainedFrame:
		// A composed expression enters the frame evaluator below.
	case performFrame:
		var zero A
		return zero, &Suspension[A]{op: f.operation(), rest: ReturnFrame{}}
	case *EffectFrame[Erased]:
		var zero A
		return zero, &Suspension[A]{op: f.Operation, ef: f, rest: f.Next}
	case *capturedCPS[A]:
		marker := f.take()
		var zero A
		return zero, &Suspension[A]{op: marker.op, cont: marker}
	}
	return stepFrames[A](m.initialValue(), m.Frame)
}

// stepResult keeps a completed value distinct from the evaluator's control state.
type stepResult[A any] struct {
	value Erased
	next  *Suspension[A]
}

func stepFrames[A any](current Erased, frame Frame) (A, *Suspension[A]) {
	r := evalFrames(current, frame, stepProcessor[A]{})
	return valueOrZero[A](r.value), r.next
}

type stepProcessor[A any] struct{}

func (stepProcessor[A]) processEffect(op Operation, f *EffectFrame[Erased], rest Frame) (Erased, Frame, stepResult[A], bool) {
	return nil, nil, stepResult[A]{next: &Suspension[A]{op: op, ef: f, rest: rest}}, false
}

func (stepProcessor[A]) processReturn(current Erased) stepResult[A] {
	return stepResult[A]{value: current}
}
