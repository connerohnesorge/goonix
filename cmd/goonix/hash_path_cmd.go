package main

import (
	"fmt"

	"github.com/connerohnesorge/goonix/internal/store/local"
)

// cmdHashPath prints the SHA-256 NAR hash of each path in Nix base32, as
// nix-hash --type sha256 --base32 does, with the sha256: prefix narinfo uses.
// On Windows the NAR reads the executable stream and case-hack names, so this
// is the hash a Windows store registers.
func cmdHashPath(args []string) error {
	if len(args) == 0 {
		return usagef("hash-path expects one or more paths")
	}
	for _, p := range args {
		h, _, err := local.NarHashAndSize(p)
		if err != nil {
			return err
		}
		fmt.Printf("sha256:%s\n", h)
	}
	return nil
}
