// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package store

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// CaseInsensitiveStore reports whether store entry names fold case. NTFS
// directories fold case, so the Windows store uses the case hack.
const CaseInsensitiveStore = true

// ExecStreamName is the NTFS alternate data stream whose presence marks a
// file executable, as NovaNix writes it. NTFS has no execute bit, and the
// NAR needs one for every regular file.
const ExecStreamName = "nova.exec"

// ExecStreamPath is the stream that marks the file at path.
func ExecStreamPath(path string) string { return path + ":" + ExecStreamName }

// IsExecutable reports whether the regular file at path carries the
// executable stream. The stream's content is not read: presence is the bit.
func IsExecutable(path string, fi fs.FileInfo) bool {
	f, err := os.Open(ExecStreamPath(path))
	if err != nil {
		return false
	}
	f.Close()
	return true
}

// ReadLinkTarget returns the target of the symlink at path with forward
// slashes. Windows stores a link target with backslashes; the NAR spelling,
// and the one the link was created from, uses '/'.
func ReadLinkTarget(path string) (string, error) {
	t, err := os.Readlink(path)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(t), nil
}

// narEntryName is the NAR name of a directory entry called name on disk: the
// case-hack suffix a restore added is dropped.
func narEntryName(name string) string { return stripCaseHack(name) }

// stripCaseHack removes a trailing CaseHackSuffix and its number from name.
func stripCaseHack(name string) string {
	i := strings.LastIndex(name, CaseHackSuffix)
	if i < 0 {
		return name
	}
	digits := name[i+len(CaseHackSuffix):]
	if digits == "" {
		return name
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return name
		}
	}
	return name[:i]
}
