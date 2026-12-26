// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"fmt"
	"sort"
)

// TopoSort returns derivations in build order (inputs before dependents).
func TopoSort(root string, load Loader) ([]string, error) {
	seen := map[string]bool{} // false while its inputs are walked
	order := []string{}
	var walk func(string) error
	walk = func(drvPath string) error {
		if drvPath == "" {
			return nil
		}
		if done, ok := seen[drvPath]; ok {
			if !done {
				return fmt.Errorf("cycle detected in the inputs of '%s'", drvPath)
			}
			return nil
		}
		seen[drvPath] = false
		d, err := load(drvPath)
		if err != nil {
			return err
		}
		inputs := make([]string, 0, len(d.InputDerivations))
		for p := range d.InputDerivations {
			inputs = append(inputs, p)
		}
		sort.Strings(inputs)
		for _, p := range inputs {
			if err := walk(p); err != nil {
				return err
			}
		}
		seen[drvPath] = true
		order = append(order, drvPath)
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	return order, nil
}
