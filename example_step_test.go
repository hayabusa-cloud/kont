// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package kont_test

import (
	"fmt"

	"code.hybscloud.com/kont"
)

// One handler answers Ask with an int and acknowledges Tell with struct{}.
func ExampleHandle() {
	work := kont.AskReader(func(n int) kont.Eff[int] {
		return kont.TellWriter(n, kont.Pure(n*2))
	})
	handler := kont.HandleFunc[int](func(op kont.Operation) (kont.Resumed, bool) {
		switch req := op.(type) {
		case kont.Ask[int]:
			return 21, true
		case kont.Tell[int]:
			fmt.Println("received", req.Value)
			return struct{}{}, true
		default:
			panic("unexpected operation")
		}
	})
	fmt.Println(kont.Handle(work, handler))
	// Output:
	// received 21
	// 42
}

// A cache hit supplies a string to Map. A miss returns the final int directly.
func ExampleHandleFunc() {
	type Lookup struct {
		kont.Phantom[string]
		Key string
	}
	primary := kont.Perform(Lookup{Key: "primary"})
	size := kont.Map(primary, func(name string) int { return len(name) })

	cache := map[string]string{"primary": "node-7"}
	handler := kont.HandleFunc[int](func(op kont.Operation) (kont.Resumed, bool) {
		name, ok := cache[op.(Lookup).Key]
		if !ok {
			return -1, false
		}
		return name, true
	})

	fmt.Println(kont.Handle(size, handler))
	delete(cache, "primary")
	fmt.Println(kont.Handle(size, handler))
	// Output:
	// 6
	// -1
}

// Look up the primary node, then use its name to look up its address.
func ExampleStep() {
	type Lookup struct {
		kont.Phantom[string]
		Key string
	}
	lookup := func(key string) kont.Eff[string] {
		return kont.Perform(Lookup{Key: key})
	}
	resolve := kont.Bind(lookup("primary"), lookup)

	_, first := kont.Step(resolve)
	fmt.Println(first.Op().(Lookup).Key)
	_, second := first.Resume("node-7")
	fmt.Println(second.Op().(Lookup).Key)

	// A duplicate reply still belongs to the first lookup.
	_, _, accepted := first.TryResume("node-8")
	fmt.Println(accepted)
	address, next := second.Resume("192.0.2.7")
	fmt.Println(address, next == nil)
	// Output:
	// primary
	// node-7
	// false
	// 192.0.2.7 true
}

// Give each turn one write. The next turn picks up the pending body
// without writing the header again.
func ExampleStepIndex() {
	work := kont.TellWriter("header", kont.TellWriter("body", kont.Pure("done")))
	result, pending := kont.Step(work)
	turn := func(credit kont.StepIndex) {
		for pending != nil && !credit.IsZero() {
			fmt.Println("write", pending.Op().(kont.Tell[string]).Value)
			result, pending = pending.Resume(struct{}{})
			credit = credit.MustPrev()
		}
	}

	turn(1)
	fmt.Println("pending", pending.Op().(kont.Tell[string]).Value)
	turn(1)
	fmt.Println(result, pending == nil)
	// Output:
	// write header
	// pending body
	// write body
	// done true
}

// Check ok before interpreting a nil error as a successful flush.
func ExampleStepExpr() {
	type Flush struct{ kont.Phantom[error] }
	flush := kont.ExprPerform(Flush{})

	_, live := kont.StepExpr(flush)
	err, next, ok := live.TryResume(nil)
	fmt.Println(err, next, ok)
	fmt.Println(live.TryDiscard())

	_, abandoned := kont.StepExpr(flush)
	fmt.Println(abandoned.TryDiscard())
	err, next, ok = abandoned.TryResume(nil)
	fmt.Println(err, next, ok)
	// Output:
	// <nil> <nil> true
	// false
	// true
	// <nil> <nil> false
}

// A timeout and a reply compete for the same request. The provider
// gives each loan its own handle so duplicate notifications cannot
// return an acquired slot or return a late slot twice.
func ExampleSuspension_TryDiscard() {
	type Borrow struct{ kont.Phantom[int] }
	borrow := kont.ExprPerform(Borrow{})
	// One provider goroutine owns available and processes all slot returns.
	var available []int
	timeout := func(s *kont.Suspension[int]) {
		if s.TryDiscard() {
			fmt.Println("timed out")
		}
	}
	loan := func(slot int) *kont.Affine[bool, *kont.Suspension[int]] {
		return kont.Once(func(s *kont.Suspension[int]) bool {
			id, _, ok := s.TryResume(slot)
			if ok {
				fmt.Println("acquired", id)
			} else {
				available = append(available, slot)
			}
			return ok
		})
	}

	_, first := kont.StepExpr(borrow)
	slot7 := loan(7)
	slot7.TryResume(first)
	timeout(first)
	slot7.TryResume(first) // duplicate

	_, second := kont.StepExpr(borrow)
	slot8 := loan(8)
	timeout(second)
	slot8.TryResume(second)
	slot8.TryResume(second) // duplicate
	fmt.Println("available", available)
	// Output:
	// acquired 7
	// timed out
	// available [8]
}

// The caller acknowledges release before receiving the error from use.
func ExampleBracket() {
	type Borrow struct{ kont.Phantom[int] }
	type Release struct {
		kont.Phantom[struct{}]
		ID int
	}

	work := kont.Bracket[string](
		kont.Perform(Borrow{}),
		func(id int) kont.Eff[struct{}] {
			return kont.Perform(Release{ID: id})
		},
		func(id int) kont.Eff[int] {
			return kont.ThrowError[string, int]("bad frame")
		},
	)
	_, borrow := kont.Step(work)
	_, release := borrow.Resume(7)
	fmt.Println(release.Op().(Release).ID)

	outcome, next := release.Resume(struct{}{})
	fmt.Println(next == nil)
	fmt.Println(outcome.GetLeft())
	// Output:
	// 7
	// true
	// bad frame true
}
