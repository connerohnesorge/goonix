// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"errors"
	"fmt"
)

const maxNameLen = 211

// CheckName reports why name cannot be the name of a store path, in the words
// of Nix.
func CheckName(name string) error {
	if name == "" {
		return errors.New("name must not be empty")
	}
	if len(name) > maxNameLen {
		return fmt.Errorf("name '%s' must be no longer than %d characters", name, maxNameLen)
	}
	for _, dots := range []string{".", ".."} {
		if name == dots {
			return fmt.Errorf("name '%s' is not valid", name)
		}
		if len(name) > len(dots) && name[:len(dots)+1] == dots+"-" {
			return fmt.Errorf("name '%s' is not valid: first dash-separated component must not be '%s'", name, dots)
		}
	}
	for i := 0; i < len(name); i++ {
		if !isStorePathNameRune(rune(name[i])) {
			return fmt.Errorf("name '%s' contains illegal character '%s'", name, name[i:i+1])
		}
	}
	return nil
}
