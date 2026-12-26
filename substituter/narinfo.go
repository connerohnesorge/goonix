// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package substituter

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nix-community/go-nix/pkg/nixhash"
	"github.com/nix-community/go-nix/pkg/storepath"
)

// NarInfo is what a binary cache says about one store path.
type NarInfo struct {
	StorePath   string
	URL         string // of the NAR, relative to the cache or absolute
	Compression string
	FileHash    *nixhash.Hash // of the compressed NAR, or nil
	FileSize    uint64        // of the compressed NAR, or 0
	NarHash     *nixhash.Hash
	NarSize     uint64
	// References are names of store paths, without the store directory. They
	// are nil when the file has no such field, which newer versions of Nix
	// leave out, and empty when the field is.
	References []string
	Deriver    string   // name of the .drv, or empty
	Sigs       []string // "keyname:base64"
	CA         string
}

// ParseNarInfo reads a .narinfo file. It accepts and refuses what Nix does:
// a field that it does not know is ignored, and a path, a URL, a NAR hash and
// a NAR size are required.
func ParseNarInfo(text string) (*NarInfo, error) {
	ni := &NarInfo{}
	for line := 1; text != ""; line++ {
		field, rest, ok := strings.Cut(text, "\n")
		if !ok {
			return nil, corrupt(line, `expecting '\n'`)
		}
		text = rest
		name, value, ok := strings.Cut(field, ":")
		if !ok {
			return nil, corrupt(line, "expecting ':'")
		}
		if err := ni.set(name, strings.TrimPrefix(value, " ")); err != nil {
			return nil, corrupt(line, err.Error())
		}
	}
	if ni.Compression == "" {
		ni.Compression = "bzip2"
	}
	switch {
	case ni.StorePath == "":
		return nil, corrupt(0, "StorePath missing")
	case ni.NarHash == nil:
		return nil, corrupt(0, "NarHash missing")
	case ni.URL == "":
		return nil, corrupt(0, "URL missing")
	case ni.NarSize == 0:
		return nil, corrupt(0, "NarSize missing or zero")
	}
	return ni, nil
}

func corrupt(line int, reason string) error {
	if line > 0 {
		reason += " at line " + strconv.Itoa(line)
	}
	return fmt.Errorf("NAR info file is corrupt: %s", reason)
}

func (ni *NarInfo) set(name, value string) (err error) {
	switch name {
	case "StorePath":
		if _, err := storepath.FromAbsolutePath(value); err != nil {
			return fmt.Errorf("invalid StorePath '%s'", value)
		}
		ni.StorePath = value
	case "URL":
		ni.URL = value
	case "Compression":
		ni.Compression = value
	case "FileHash":
		ni.FileHash, err = parseSHA256(value)
	case "FileSize":
		if ni.FileSize, err = strconv.ParseUint(value, 10, 64); err != nil {
			return errors.New("invalid FileSize")
		}
	case "NarHash":
		ni.NarHash, err = parseSHA256(value)
	case "NarSize":
		// The store counts in int64.
		if ni.NarSize, err = strconv.ParseUint(value, 10, 63); err != nil {
			return errors.New("invalid NarSize")
		}
	case "References":
		if len(ni.References) > 0 {
			return errors.New("extra References")
		}
		ni.References = strings.Fields(value)
		for _, r := range ni.References {
			if _, err := storepath.FromString(r); err != nil {
				return fmt.Errorf("invalid reference '%s'", r)
			}
		}
	case "Deriver":
		if value == "unknown-deriver" {
			return nil
		}
		if _, err := storepath.FromString(value); err != nil {
			return fmt.Errorf("invalid Deriver '%s'", value)
		}
		ni.Deriver = value
	case "Sig":
		ni.Sigs = append(ni.Sigs, value)
	case "CA":
		if ni.CA != "" {
			return errors.New("extra CA")
		}
		ni.CA = value
	}
	return err
}

func parseSHA256(s string) (*nixhash.Hash, error) {
	h, err := nixhash.ParseAny(s, nil)
	if err != nil || h.Algo() != nixhash.SHA256 {
		return nil, errors.New("bad hash")
	}
	return &h.Hash, nil
}

// String is the .narinfo file. It is the text that was parsed when that has
// the order and the hash format of Nix.
func (ni *NarInfo) String() string {
	var b strings.Builder
	field := func(name, value string) { b.WriteString(name + ": " + value + "\n") }
	field("StorePath", ni.StorePath)
	field("URL", ni.URL)
	field("Compression", ni.Compression)
	if ni.FileHash != nil {
		field("FileHash", ni.FileHash.Format(nixhash.NixBase32, true))
	}
	if ni.FileSize != 0 {
		field("FileSize", strconv.FormatUint(ni.FileSize, 10))
	}
	field("NarHash", ni.NarHash.Format(nixhash.NixBase32, true))
	field("NarSize", strconv.FormatUint(ni.NarSize, 10))
	if ni.References != nil {
		field("References", strings.Join(ni.References, " "))
	}
	if ni.Deriver != "" {
		field("Deriver", ni.Deriver)
	}
	for _, sig := range ni.Sigs {
		field("Sig", sig)
	}
	if ni.CA != "" {
		field("CA", ni.CA)
	}
	return b.String()
}

// Fingerprint is the text that the signatures sign.
func (ni *NarInfo) Fingerprint() string {
	return strings.Join([]string{
		"1",
		ni.StorePath,
		ni.NarHash.Format(nixhash.NixBase32, true),
		strconv.FormatUint(ni.NarSize, 10),
		strings.Join(ni.refPaths(), ","),
	}, ";")
}

// refPaths is the set of store paths that ni refers to.
func (ni *NarInfo) refPaths() []string {
	refs := slices.Compact(slices.Sorted(slices.Values(ni.References)))
	for i, r := range refs {
		refs[i] = storepath.StoreDir + "/" + r
	}
	return refs
}
