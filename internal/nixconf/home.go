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
	"runtime"
	"strconv"
	"strings"
	"sync"
)

var warnHome sync.Once

// Home is the home directory as Nix finds it: HOME if it is set and not
// somebody else's, or else the one of the user. The result can be empty, which
// stands for the root when "/..." follows.
func Home() (string, error) {
	home, ok := os.LookupEnv("HOME")
	reason := "is not owned by you"
	if ok {
		info, err := os.Stat(home)
		if errors.Is(err, fs.ErrNotExist) || err == nil && ownedByUser(info) {
			return home, nil
		}
		if err != nil {
			reason = "cannot be read"
		}
	}
	dir, err := userHome()
	if err != nil {
		return "", fmt.Errorf("cannot determine user's home directory: %w", err)
	}
	if ok && home != dir {
		warnHome.Do(func() {
			fmt.Fprintf(os.Stderr, "warning: $HOME ('%s') %s, falling back to the one defined in the 'passwd' file ('%s')\n", home, reason, dir)
		})
	}
	return dir, nil
}

func userHome() (string, error) {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		u, err := user.Current()
		if err != nil {
			return "", err
		}
		return u.HomeDir, nil
	}
	// Without cgo, os/user takes HOME for a user that is not in the file.
	b, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return "", err
	}
	return passwdHome(string(b), strconv.Itoa(os.Geteuid()))
}

// passwdHome is the home directory of a user in the text of /etc/passwd.
func passwdHome(passwd, uid string) (string, error) {
	for _, line := range strings.Split(passwd, "\n") {
		// name:password:uid:gid:description:home:shell
		if f := strings.Split(line, ":"); len(f) >= 6 && f[2] == uid && f[5] != "" {
			return f[5], nil
		}
	}
	return "", fmt.Errorf("user %s has none in /etc/passwd", uid)
}
