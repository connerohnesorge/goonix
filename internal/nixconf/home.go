// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package nixconf

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"strconv"
	"sync"
)

var warnHome sync.Once

// Home is the home directory as Nix finds it: HOME if it is set and not
// somebody else's, or else the one of the user. The result can be empty, which
// stands for the root when "/..." follows.
func Home() (string, error) {
	home, ok := os.LookupEnv("HOME")
	if ok {
		info, err := os.Stat(home)
		if errors.Is(err, fs.ErrNotExist) || err == nil && ownedByUser(info) {
			return home, nil
		}
	}
	dir, err := userHome()
	if err != nil {
		return "", fmt.Errorf("cannot determine user's home directory: %w", err)
	}
	if ok && home != dir {
		warnHome.Do(func() {
			fmt.Fprintf(os.Stderr, "warning: $HOME ('%s') is not owned by you, falling back to the one defined in the 'passwd' file ('%s')\n", home, dir)
		})
	}
	return dir, nil
}

func userHome() (string, error) {
	if os.Geteuid() < 0 { // Windows
		return os.UserHomeDir()
	}
	u, err := user.LookupId(strconv.Itoa(os.Geteuid()))
	if err != nil {
		return "", err
	}
	if u.HomeDir == "" {
		return "", errors.New("it is empty")
	}
	return u.HomeDir, nil
}
