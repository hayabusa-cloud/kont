// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package kont

// Return and Bind define the continuation monad.
// Map and Then implement common uses of Bind directly.

// Bind returns a computation that runs f(a) with the caller's continuation
// for each value a supplied by m.
func Bind[R, A, B any](m Cont[R, A], f func(A) Cont[R, B]) Cont[R, B] {
	return func(k func(B) R) R {
		return m(func(a A) R {
			return f(a)(k)
		})
	}
}

// Map returns a computation that passes f(a) to the caller's continuation
// for each value a supplied by m.
func Map[R, A, B any](m Cont[R, A], f func(A) B) Cont[R, B] {
	return func(k func(B) R) R {
		return m(func(a A) R {
			return k(f(a))
		})
	}
}

// Then returns a computation that runs n each time m calls its continuation,
// ignoring the value m supplies.
// Then(m, n) is equivalent to Bind(m, func(A) Cont[R, B] { return n }).
func Then[R, A, B any](m Cont[R, A], n Cont[R, B]) Cont[R, B] {
	return func(k func(B) R) R {
		return m(func(_ A) R {
			return n(k)
		})
	}
}
