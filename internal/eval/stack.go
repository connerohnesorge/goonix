// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"errors"
	"math/bits"
	"runtime"
	"runtime/metrics"
	"sync/atomic"
)

// A Go program whose stack is full dies without a way to stop it. Its stacks
// double in size, up to a limit of 1 GB, or 250 MB where pointers have 32 bits.
// Evaluation ends with an error as soon as it has the largest one.
const maxStackBytes = 1 << (25 + bits.UintSize/16) // 512 MB, or 128 MB

// Between two looks at the size of the stack, the depth may change this much.
const stackCheckLevels = 1024

var errStackOverflow = errors.New("stack overflow (possible infinite recursion)")

// stackOverflowed tells if an evaluation has failed for that reason.
var stackOverflowed atomic.Bool

// nest is called by functions that call themselves for a value inside another
// one, or for a value that another one needs. If it does not fail, unnest must
// follow.
func (ev *Evaluator) nest() error {
	ev.nesting++
	switch {
	case ev.nesting > ev.stackCheck:
		ev.stackCheck = ev.nesting + stackCheckLevels
		if stackBytes() < maxStackBytes {
			return nil
		}
		if stackOverflowed.Swap(true) {
			// It can be this large since the evaluation that failed before. A
			// collection halves a stack that is mostly empty, and the next one
			// frees what that leaves.
			for range 4 {
				runtime.GC()
				if stackBytes() < maxStackBytes {
					return nil
				}
			}
		}
		ev.nesting--
		return errStackOverflow
	case ev.nesting < ev.stackCheck-8*stackCheckLevels:
		ev.stackCheck = ev.nesting + stackCheckLevels
	}
	return nil
}

func (ev *Evaluator) unnest() { ev.nesting-- }

// stackBytes is the size of all stacks.
func stackBytes() uint64 {
	sample := []metrics.Sample{{Name: "/memory/classes/heap/stacks:bytes"}}
	metrics.Read(sample)
	if sample[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return sample[0].Value.Uint64()
}
