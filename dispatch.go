// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package kont

// WriterContext holds the state needed for Writer effect dispatch.
type WriterContext[W any] struct {
	Output *[]W
}

// ErrorContext carries an error raised by an operation's DispatchError method.
// In kont's error runners, setting HasErr stops the computation with [Left]
// of Err, even when Err is zero. Otherwise DispatchError follows [Handler]
// conventions. Return (reply, true) to resume or (answer, false) to finish
// with the runner's [Either]. A nil terminal answer yields the zero Either.
type ErrorContext[E any] struct {
	Err    E
	HasErr bool
}
