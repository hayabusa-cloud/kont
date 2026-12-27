// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package kont

import "sync/atomic"

// Affine wraps a continuation that can be resumed at most once.
// Share the pointer returned by [Once]. Copying an unused Affine lets both
// copies invoke the same callback.
//
// Resume, TryResume, Discard, and TryDiscard may compete. Only the first
// claim succeeds. The winner clears the stored callback.
// The total number of attempts on one handle must fit in a uintptr.
type Affine[R, A any] struct {
	attempts atomic.Uintptr
	resume   func(A) R
}

// Once creates an affine continuation from a regular continuation.
// The returned Affine can be resumed at most once.
func Once[R, A any](k func(A) R) *Affine[R, A] {
	return &Affine[R, A]{resume: k}
}

// Resume invokes the continuation with the given value.
// Panics if the continuation has already been used.
func (a *Affine[R, A]) Resume(v A) R {
	if !claimOnce(&a.attempts) {
		panic("kont: affine continuation resumed twice")
	}
	k := a.resume
	a.resume = nil
	return k(v)
}

// TryResume attempts to invoke the continuation.
// Returns (result, true) on success, or (zero, false) if already used.
// On false, this call did not pass v to the callback.
func (a *Affine[R, A]) TryResume(v A) (R, bool) {
	if !claimOnce(&a.attempts) {
		var zero R
		return zero, false
	}
	k := a.resume
	a.resume = nil
	return k(v), true
}

// Discard drops a pending callback without invoking it. If a resume
// already won, its callback may still be running when Discard returns.
// Use [Affine.TryDiscard] if the caller needs to know whether it won.
func (a *Affine[R, A]) Discard() {
	a.TryDiscard()
}

// TryDiscard reports whether this call claimed the continuation and
// dropped its callback without invoking it. On false, another call won
// and its callback may still be running.
func (a *Affine[R, A]) TryDiscard() bool {
	if !claimOnce(&a.attempts) {
		return false
	}
	a.resume = nil
	return true
}

// Keeping the atomic add outside the generic methods lets Go 1.27 inline it in callers.
func claimOnce(attempts *atomic.Uintptr) bool {
	return attempts.Add(1) == 1
}
