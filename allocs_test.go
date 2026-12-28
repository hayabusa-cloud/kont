// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package kont_test

import (
	"testing"

	"code.hybscloud.com/kont"
)

func TestResetAllocations(t *testing.T) {
	if testing.CoverMode() != "" {
		t.Skip("coverage counters prevent inlining Reset")
	}
	allocs := testing.AllocsPerRun(100, func() {
		m := kont.Reset[int](kont.Return[int](42))
		if kont.Run(m) != 42 || kont.Run(m) != 42 {
			t.Fatal("Reset changed the saved answer")
		}
	})
	if allocs != 0 {
		t.Errorf("constructing and replaying Reset allocated %g times per run", allocs)
	}
}

func TestTryDiscardAllocations(t *testing.T) {
	// Measure the claims separately from allocating the handles. AllocsPerRun
	// also executes one warm-up iteration.
	const runs = 100
	var callbacks [runs + 1]*kont.Affine[int, int]
	var requests [runs + 1]*kont.Suspension[int]
	op := kont.ExprPerform(kont.Get[int]{})
	for i := range requests {
		callbacks[i] = kont.Once(func(v int) int { return v })
		_, requests[i] = kont.StepExpr(op)
	}
	i := 0
	allocs := testing.AllocsPerRun(runs, func() {
		a, s := callbacks[i], requests[i]
		if !a.TryDiscard() || !s.TryDiscard() || a.TryDiscard() || s.TryDiscard() {
			t.Fatal("unexpected claim result")
		}
		i++
	})
	if allocs != 0 {
		t.Errorf("TryDiscard allocated %v times per iteration", allocs)
	}
}

func TestExprAllocationsPure(t *testing.T) {
	expr := kont.ExprReturn(42)
	allocs := testing.AllocsPerRun(100, func() {
		_, _ = kont.StepExpr(expr)
	})
	if allocs > 0 {
		t.Errorf("StepExpr(ExprReturn) allocs = %v; want 0", allocs)
	}

	expr2 := kont.ExprMap(kont.ExprReturn(42), func(x int) int { return x + 1 })
	allocs2 := testing.AllocsPerRun(100, func() {
		_, _ = kont.StepExpr(expr2)
	})
	if allocs2 > 0 {
		t.Errorf("StepExpr(ExprMap) allocs = %v; want 0", allocs2)
	}
}
