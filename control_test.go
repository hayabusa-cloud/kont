// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package kont_test

import (
	"fmt"
	"testing"

	"code.hybscloud.com/kont"
)

// Shift/Reset tests

func TestResetRunsBodyAtConstruction(t *testing.T) {
	calls := 0
	m := kont.Reset[int](kont.Suspend(func(k func(int) int) int {
		calls++
		return k(calls)
	}))
	if calls != 1 {
		t.Fatalf("Reset ran its body %d times at construction, want 1", calls)
	}
	first, second := kont.Run(m), kont.Run(m)
	if first != 1 || second != 1 || calls != 1 {
		t.Fatalf("got answers %d, %d after %d calls, want 1, 1 after 1 call", first, second, calls)
	}
}

func TestResetCompletedNil(t *testing.T) {
	m := kont.Reset[kont.Resumed](kont.Pure[kont.Resumed](nil))
	for range 2 {
		if got := kont.Run(m); got != nil {
			t.Fatalf("got %v, want nil", got)
		}
	}
}

func TestResetRejectsUnhandledEffect(t *testing.T) {
	// A pending operation fits in Resumed but cannot be replayed as an answer.
	defer func() {
		if r := recover(); r != "kont: unhandled effect in Reset" {
			t.Fatalf("Reset panic = %v, want an unhandled effect", r)
		}
	}()
	kont.Reset[kont.Resumed](kont.Perform(kont.Get[kont.Resumed]{}))
}

func TestEffectfulDelimiter(t *testing.T) {
	body := kont.GetState(func(n int) kont.Eff[kont.Resumed] {
		return kont.PutState(n+1, kont.Pure[kont.Resumed](n))
	})
	calls := 0
	m := kont.Map(kont.Reflect(kont.Reify(body)), func(v kont.Resumed) string {
		calls++
		return fmt.Sprint(v)
	})
	got, state := kont.RunState(41, m)
	if got != "41" || state != 42 || calls != 1 {
		t.Fatalf("got %q, state %d and %d calls, want 41, 42 and 1 call", got, state, calls)
	}
}

func TestEffectfulDelimiterThrowSkipsMap(t *testing.T) {
	body := kont.Perform(kont.Throw[string]{Err: "stop"})
	m := kont.Map(kont.Reflect(kont.Reify(body)), func(kont.Resumed) int {
		t.Fatal("Map ran after Throw")
		return 0
	})
	if err, ok := kont.RunError[string](m).GetLeft(); !ok || err != "stop" {
		t.Fatalf("got %q, %v, want stop, true", err, ok)
	}
}

func ExampleShift() {
	twice := kont.Shift(func(k func(int) int) int { return k(k(3)) })
	m := kont.Bind(twice, func(x int) kont.Cont[int, int] {
		return kont.Return[int](x * 2)
	})
	fmt.Println(kont.Run(kont.Reset[int](m)))
	// Output: 12
}

func TestShiftIgnoreContinuation(t *testing.T) {
	// Shift that discards the continuation entirely
	m := kont.Shift[int, int](func(k func(int) int) int {
		// Never call k, just return directly
		return 100
	})
	got := kont.Run(m)
	if got != 100 {
		t.Fatalf("got %d, want 100", got)
	}
}

func TestShiftApplyContinuation(t *testing.T) {
	// shift(k => k(10)) applies continuation once
	m := kont.Bind(
		kont.Shift[int, int](func(k func(int) int) int {
			return k(10)
		}),
		func(x int) kont.Cont[int, int] {
			return kont.Return[int](x * 2)
		},
	)
	got := kont.Run(m)
	if got != 20 {
		t.Fatalf("got %d, want 20", got)
	}
}

func TestShiftApplyContinuationTwice(t *testing.T) {
	// shift(k => k(k(3))) applies continuation twice
	m := kont.Bind(
		kont.Shift[int, int](func(k func(int) int) int {
			return k(k(3))
		}),
		func(x int) kont.Cont[int, int] {
			return kont.Return[int](x * 2)
		},
	)
	got := kont.Run(m)
	// k(3) = 3 * 2 = 6, k(6) = 6 * 2 = 12
	if got != 12 {
		t.Fatalf("got %d, want 12", got)
	}
}

func TestShiftMultipleApplications(t *testing.T) {
	// Apply continuation three times
	m := kont.Bind(
		kont.Shift[int, int](func(k func(int) int) int {
			return k(1) + k(2) + k(3)
		}),
		func(x int) kont.Cont[int, int] {
			return kont.Return[int](x * 10)
		},
	)
	got := kont.Run(m)
	// k(1) = 10, k(2) = 20, k(3) = 30 => 60
	if got != 60 {
		t.Fatalf("got %d, want 60", got)
	}
}

func TestResetBasic(t *testing.T) {
	inner := kont.Bind(
		kont.Shift[int, int](func(k func(int) int) int {
			return k(k(3))
		}),
		func(x int) kont.Cont[int, int] {
			return kont.Return[int](x * 2)
		},
	)
	m := kont.Bind(
		kont.Reset[int](inner),
		func(x int) kont.Cont[int, int] {
			return kont.Return[int](x + 1)
		},
	)
	got := kont.Run(m)
	// reset produces 12, then +1 = 13
	if got != 13 {
		t.Fatalf("got %d, want 13", got)
	}
}

func TestResetNestedShift(t *testing.T) {
	// Nested shift operations with reset
	inner := kont.Bind(
		kont.Shift[int, int](func(k func(int) int) int {
			return k(5) * 2
		}),
		func(x int) kont.Cont[int, int] {
			return kont.Return[int](x + 1)
		},
	)
	outer := kont.Bind(
		kont.Reset[int](inner),
		func(x int) kont.Cont[int, int] {
			return kont.Return[int](x + 100)
		},
	)
	got := kont.Run(outer)
	// inner: k(5) = 5+1 = 6, 6*2 = 12
	// outer: 12 + 100 = 112
	if got != 112 {
		t.Fatalf("got %d, want 112", got)
	}
}

func TestResetIsolatesShift(t *testing.T) {
	// Reset should isolate inner shift from outer continuation
	m := kont.Bind(
		kont.Reset[int](kont.Bind(
			kont.Shift[int, int](func(k func(int) int) int {
				return 42 // Discards inner continuation
			}),
			func(x int) kont.Cont[int, int] {
				return kont.Return[int](x * 1000) // Should not run
			},
		)),
		func(x int) kont.Cont[int, int] {
			return kont.Return[int](x + 1) // Should run with 42
		},
	)
	got := kont.Run(m)
	if got != 43 {
		t.Fatalf("got %d, want 43", got)
	}
}

func TestResetChained(t *testing.T) {
	// Multiple resets in sequence
	m1 := kont.Reset[int](kont.Bind(
		kont.Shift[int, int](func(k func(int) int) int {
			return k(10)
		}),
		func(x int) kont.Cont[int, int] {
			return kont.Return[int](x + 1)
		},
	))
	m2 := kont.Reset[int](kont.Bind(
		kont.Shift[int, int](func(k func(int) int) int {
			return k(20)
		}),
		func(x int) kont.Cont[int, int] {
			return kont.Return[int](x + 2)
		},
	))
	combined := kont.Bind(m1, func(a int) kont.Cont[int, int] {
		return kont.Bind(m2, func(b int) kont.Cont[int, int] {
			return kont.Return[int](a + b)
		})
	})
	got := kont.Run(combined)
	// m1: 10+1 = 11, m2: 20+2 = 22, combined: 11+22 = 33
	if got != 33 {
		t.Fatalf("got %d, want 33", got)
	}
}

func TestShiftWithMapChain(t *testing.T) {
	// Shift followed by Map operations
	m := kont.Bind(
		kont.Shift[int, int](func(k func(int) int) int {
			return k(7)
		}),
		func(x int) kont.Cont[int, int] {
			return kont.Map(kont.Return[int](x), func(y int) int {
				return y * 3
			})
		},
	)
	got := kont.Run(m)
	if got != 21 {
		t.Fatalf("got %d, want 21", got)
	}
}

func TestResetWithIdentity(t *testing.T) {
	// Reset around Return should be identity
	m := kont.Reset[int](kont.Return[int](42))
	got := kont.Run(m)
	if got != 42 {
		t.Fatalf("got %d, want 42", got)
	}
}

func TestShiftZeroApplications(t *testing.T) {
	// Shift that never uses the continuation at all
	sideEffect := 0
	m := kont.Bind(
		kont.Shift[int, int](func(k func(int) int) int {
			// Continuation is available but never used
			_ = k
			return 999
		}),
		func(x int) kont.Cont[int, int] {
			sideEffect = x // Should not execute
			return kont.Return[int](x * 2)
		},
	)
	got := kont.Run(m)
	if got != 999 {
		t.Fatalf("got %d, want 999", got)
	}
	if sideEffect != 0 {
		t.Fatal("continuation body executed when it should not have")
	}
}

func TestShiftStringType(t *testing.T) {
	// Shift with string type
	m := kont.Bind(
		kont.Shift[string, string](func(k func(string) string) string {
			return k("hello") + " " + k("world")
		}),
		func(s string) kont.Cont[string, string] {
			return kont.Return[string]("[" + s + "]")
		},
	)
	got := kont.Run(m)
	if got != "[hello] [world]" {
		t.Fatalf("got %q, want %q", got, "[hello] [world]")
	}
}
