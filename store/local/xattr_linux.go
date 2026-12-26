// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package local

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// ignoredXattrs is the default of Nix's ignored-acls setting: not even root can
// always remove these.
var ignoredXattrs = []string{"security.csm", "security.selinux", "system.nfs4_acl"}

// removeXattrs removes the extended attributes and ACLs of path.
func removeXattrs(path string) error {
	size, err := unix.Llistxattr(path, nil)
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.ENODATA) || err == nil && size == 0 {
		return nil
	}
	buf := make([]byte, size)
	if err == nil {
		size, err = unix.Llistxattr(path, buf)
	}
	if err != nil {
		return fmt.Errorf("querying extended attributes of '%s': %w", path, err)
	}
	for _, name := range strings.Split(strings.TrimSuffix(string(buf[:size]), "\x00"), "\x00") {
		if name == "" || slices.Contains(ignoredXattrs, name) {
			continue
		}
		if err := unix.Lremovexattr(path, name); err != nil {
			return fmt.Errorf("removing extended attribute '%s' from '%s': %w", name, path, err)
		}
	}
	return nil
}
