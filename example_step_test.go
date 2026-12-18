// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package kont_test

import (
	"fmt"

	"code.hybscloud.com/kont"
)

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

// Check ok before interpreting a nil error as a successful flush.
func ExampleStepExpr() {
	type Flush struct{ kont.Phantom[error] }
	flush := kont.ExprPerform(Flush{})

	_, live := kont.StepExpr(flush)
	err, next, ok := live.TryResume(nil)
	fmt.Println(err, next, ok)

	_, abandoned := kont.StepExpr(flush)
	abandoned.Discard()
	err, next, ok = abandoned.TryResume(nil)
	fmt.Println(err, next, ok)
	// Output:
	// <nil> <nil> true
	// <nil> <nil> false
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
