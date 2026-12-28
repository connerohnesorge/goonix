// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store

// LogicalOutputPaths gives the paths of the outputs of d by their names. An
// evaluation has computed them, and a .drv file has them.
func LogicalOutputPaths(d *Derivation) map[string]string {
	paths := make(map[string]string, len(d.Outputs))
	for name, o := range d.Outputs {
		paths[name] = o.Path
	}
	return paths
}
