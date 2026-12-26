// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

// Command probe is a builder that writes down everything it can see of its
// environment. The test runs it in Nix and in goonix and compares.
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

func main() {
	if len(os.Args) > 1 {
		if err := makeOutput(os.Args[1], os.Getenv("out")); err != nil {
			panic(err)
		}
		return
	}
	runtime.LockOSThread()
	var b strings.Builder
	say := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	say("args %q", os.Args)
	for _, kv := range os.Environ() {
		say("env %q", kv)
	}
	wd, err := syscall.Getwd()
	say("cwd %s %v", wd, err)
	groups, err := os.Getgroups()
	say("uid %d gid %d groups %v %v", os.Getuid(), os.Getgid(), groups, err)
	sid, _, _ := syscall.Syscall(syscall.SYS_GETSID, 0, 0, 0)
	say("pid %d ppid %d pgrp %d sid %d", os.Getpid(), os.Getppid(), syscall.Getpgrp(), sid)
	say("umask %o", syscall.Umask(0o022))
	persona, _, _ := syscall.Syscall(syscall.SYS_PERSONALITY, 0xffffffff, 0, 0)
	say("personality %x", persona)
	var core syscall.Rlimit
	_ = syscall.Getrlimit(syscall.RLIMIT_CORE, &core)
	say("core limit %d", core.Cur)

	var uts syscall.Utsname
	_ = syscall.Uname(&uts)
	say("host %s domain %s machine %s", text(uts.Nodename[:]), text(uts.Domainname[:]), text(uts.Machine[:]))

	status, _ := os.ReadFile("/proc/self/status")
	for _, line := range strings.Split(string(status), "\n") {
		for _, field := range []string{"Cap", "NoNewPrivs:", "Seccomp:", "SigBlk", "SigIgn"} {
			if strings.HasPrefix(line, field) {
				say("status %s", line)
			}
		}
	}

	for fd := uintptr(0); fd < 3; fd++ {
		link, _ := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd))
		if strings.HasPrefix(link, "/dev/pts/") {
			link = "/dev/pts/N"
		}
		var term syscall.Termios
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TCGETS, uintptr(unsafe.Pointer(&term)))
		say("fd %d %s terminal %t %x %x %x", fd, link, errno == 0, term.Iflag, term.Oflag, term.Lflag)
	}
	for fd := 3; fd < 64; fd++ {
		// The Go runtime opens its own descriptors for epoll.
		if link, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd)); err == nil && !strings.HasPrefix(link, "anon_inode:") {
			say("fd %d is open", fd)
		}
	}
	_, err = os.Open("/dev/tty")
	say("open /dev/tty: %v", err)

	netdev, _ := os.ReadFile("/proc/net/dev")
	for _, line := range strings.Split(string(netdev), "\n") {
		if name, _, ok := strings.Cut(line, ":"); ok {
			say("interface %s", strings.TrimSpace(name))
		}
	}
	routes, _ := os.ReadFile("/proc/net/fib_trie")
	say("has 127.0.0.1 %t", strings.Contains(string(routes), "127.0.0.1"))

	// Every file outside of /proc. The size and mode are enough for devices.
	_ = filepath.WalkDir("/", func(p string, d fs.DirEntry, err error) error {
		if strings.HasPrefix(p, "/dev/pts/") && p != "/dev/pts/ptmx" {
			return nil // a terminal of somebody else, when the host's are there
		}
		if p == "/proc" || p == "/nix/store" && err != nil {
			return fs.SkipDir
		}
		if err != nil {
			say("%s: %v", p, err)
			return nil
		}
		fi, err := os.Lstat(p)
		if err != nil {
			say("%s: %v", p, err)
			return nil
		}
		st := fi.Sys().(*syscall.Stat_t)
		line := fmt.Sprintf("file %s %v %d:%d", p, fi.Mode(), st.Uid, st.Gid)
		if fi.Mode()&os.ModeSymlink != 0 {
			link, _ := os.Readlink(p)
			line += " -> " + link
		}
		say("%s", line)
		if strings.HasPrefix(p, "/etc/") && fi.Mode().IsRegular() || strings.HasPrefix(p, "/build/") && fi.Mode().IsRegular() {
			body, err := os.ReadFile(p)
			say("content %s %q %v", p, body, err)
		}
		return nil
	})

	const own = "/build/own"
	_ = os.WriteFile(own, nil, 0o600)
	say("setuid %v", syscall.Chmod(own, 0o4755))
	say("setgid %v", syscall.Fchmodat(-100, own, 0o2755, 0))
	say("plain chmod %v", syscall.Chmod(own, 0o755))
	say("setxattr %v", syscall.Setxattr(own, "user.x", []byte("y"), 0))
	_, err = syscall.Getxattr(own, "user.x", nil)
	say("getxattr %v", err)
	for _, dir := range []string{"/", "/etc", "/tmp", "/nix/store", "/dev/shm", "/build"} {
		err := os.WriteFile(filepath.Join(dir, "new"), nil, 0o644)
		say("write in %s: %v", dir, err)
	}
	fmt.Println("the probe's standard output")
	fmt.Fprintln(os.Stderr, "the probe's standard error")
	// A fixed output may not refer to store paths, so their hashes are cut.
	seen := regexp.MustCompile(`([a-z0-9]{8})[a-z0-9]{24}-`).ReplaceAllString(b.String(), "$1-")
	if err := os.WriteFile(os.Getenv("out"), []byte(seen), 0o644); err != nil {
		panic(err)
	}
}

func text(c []int8) string {
	var b strings.Builder
	for _, x := range c {
		if x == 0 {
			break
		}
		b.WriteByte(byte(x))
	}
	return b.String()
}

// makeOutput makes an output of a kind that the shell in the sandbox cannot make.
func makeOutput(kind, out string) error {
	switch kind {
	case "link":
		return os.Symlink("/dev/null", out)
	case "directory":
		return os.Mkdir(out, 0o755)
	}
	return os.WriteFile(out, nil, 0o755)
}
