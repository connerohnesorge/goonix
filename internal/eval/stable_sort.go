// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

// stableSort sorts list with the comparisons that libstdc++'s std::stable_sort
// makes. The result of a sort in Nix depends on them if less is not a proper
// order, as with sort (a: b: a.x <= b.x).
func stableSort[T any](list []T, less func(a, b T) bool) {
	middle := (len(list) + 1) / 2
	buf := make([]T, middle)
	mergeSort(list[:middle], buf, less)
	mergeSort(list[middle:], buf, less)
	if left, right := list[:middle], list[middle:]; len(left) <= len(right) {
		mergeForward(list, buf[:copy(buf, left)], right, less)
	} else {
		mergeBackward(list, left, buf[:copy(buf, right)], less)
	}
}

// mergeSort sorts list with a buffer that is at least as long.
func mergeSort[T any](list, buf []T, less func(a, b T) bool) {
	buf = buf[:len(list)]
	step := 7
	for i := 0; i < len(list); i += step {
		insertionSort(list[i:min(i+step, len(list))], less)
	}
	for ; step < len(list); step *= 4 {
		mergePairs(buf, list, step, less)
		mergePairs(list, buf, 2*step, less)
	}
}

// mergePairs merges each two neighboring sorted parts of from, step long, into
// to.
func mergePairs[T any](to, from []T, step int, less func(a, b T) bool) {
	for len(from) >= 2*step {
		mergeForward(to, from[:step], from[step:2*step], less)
		to, from = to[2*step:], from[2*step:]
	}
	step = min(step, len(from))
	mergeForward(to, from[:step], from[step:], less)
}

func insertionSort[T any](list []T, less func(a, b T) bool) {
	for i := 1; i < len(list); i++ {
		v, j := list[i], i
		if less(v, list[0]) {
			j = 0
		} else {
			for j > 0 && less(v, list[j-1]) {
				j--
			}
		}
		copy(list[j+1:i+1], list[j:i])
		list[j] = v
	}
}

// mergeForward merges a and b into to, whose end can be b.
func mergeForward[T any](to, a, b []T, less func(a, b T) bool) {
	for len(a) > 0 && len(b) > 0 {
		if less(b[0], a[0]) {
			to[0], b = b[0], b[1:]
		} else {
			to[0], a = a[0], a[1:]
		}
		to = to[1:]
	}
	copy(to, a)
	copy(to[len(a):], b)
}

// mergeBackward merges a and b into to from the end. The start of to can be a.
func mergeBackward[T any](to, a, b []T, less func(a, b T) bool) {
	for len(a) > 0 && len(b) > 0 {
		last := len(to) - 1
		if x, y := a[len(a)-1], b[len(b)-1]; less(y, x) {
			to[last], a = x, a[:len(a)-1]
		} else {
			to[last], b = y, b[:len(b)-1]
		}
		to = to[:last]
	}
	copy(to[len(a):], b)
	copy(to, a)
}
