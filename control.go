// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package kont

// Delimited control operators provide composable control flow.
// Shift/Reset follow Danvy & Filinski's formulation (1990).

// Shift captures the current continuation up to the nearest [Reset].
// The function f receives the captured continuation k, which can be
// invoked zero or more times.
func Shift[R, A any](f func(k func(A) R) R) Cont[R, A] {
	return Cont[R, A](f)
}

// Reset establishes a delimiter for [Shift] in a pure computation.
// It runs m immediately with the identity continuation. Each run of the
// returned computation passes the saved answer to its final continuation.
// R is the answer type of the enclosing computation.
//
// Reset panics if m yields an unhandled operation. For an [Eff] that can
// suspend, use Reflect(Reify(m)). A pending [Reify] capture can be run once.
func Reset[R, A any](m Cont[A, A]) Cont[R, A] {
	// Keep the identity call and result closure small enough to inline.
	answer := m(identity[A])
	if _, pending := Resumed(answer).(*genericMarker); pending {
		panic("kont: unhandled effect in Reset")
	}
	return func(k func(A) R) R { return k(answer) }
}
