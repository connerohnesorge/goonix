// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package builder

import (
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/connerohnesorge/goonix/internal/store"
)

func init() {
	if os.Getenv(sandboxStageEnv) == sandboxEnter {
		becomeBuilder()
	}
}

// becomeBuilder enters the sandbox and runs the builder. It does not return.
func becomeBuilder() {
	// Capabilities, the personality and the system call filter belong to a
	// thread. The one that has them must be the one that starts the builder.
	runtime.LockOSThread()
	fail := enterSandbox(os.NewFile(3, "spec"))
	report := os.NewFile(4, "failure")
	_ = json.NewEncoder(report).Encode(fail)
	os.Exit(1)
}

// beforeBuilder runs when the sandbox is complete, just before the builder
// replaces this process. A test changes it to save its coverage counters.
var beforeBuilder = func() {}

// enterSandbox sets up the sandbox around this process and becomes the
// builder. It returns only when that fails.
func enterSandbox(in *os.File) sandboxFailure {
	var spec sandboxSpec
	if err := gob.NewDecoder(in).Decode(&spec); err != nil {
		return sandboxFailure{Message: err.Error()}
	}
	syscall.Umask(0o022)
	for _, step := range []func() error{
		func() error { return setupHost(spec.PrivateNet) },
		func() error { return privateRoot(spec.Root) },
		func() error { return mountSandbox(&spec) },
		func() error { return pivotInto(spec.Root) },
		func() error { return os.Chdir(sandboxBuildDir) },
		func() error { return closeOnExec(3) },
		func() error { return limitBuilder(spec.System) },
	} {
		if err := step(); err != nil {
			return sandboxFailure{NoNamespaces: errors.As(err, &refusedError{}), Message: err.Error()}
		}
	}
	beforeBuilder()
	err := syscall.Exec(spec.Builder, spec.Args, spec.Env)
	// Another build that starts while goonix writes a program to the store has
	// that file open for a moment.
	for tries := 0; tries < 100 && errors.Is(err, unix.ETXTBSY); tries++ {
		time.Sleep(10 * time.Millisecond)
		err = syscall.Exec(spec.Builder, spec.Args, spec.Env)
	}
	return sandboxFailure{NoBuilder: true, Message: fmt.Sprintf("executing '%s': %s", spec.Builder, err)}
}

// refusedError is the refusal of something that every sandbox needs. Systems
// can let a user make namespaces and then not let them do anything in there.
type refusedError struct{ err error }

func (e refusedError) Error() string { return e.err.Error() }

func needed(what string, err error) error {
	if err == nil {
		return nil
	}
	err = fmt.Errorf("%s: %w", what, err)
	if noNamespaces(err) {
		return refusedError{err}
	}
	return err
}

// setupHost gives the builder the host name of every Nix build, and a loopback
// interface if it has its own network.
func setupHost(privateNet bool) error {
	if err := needed("cannot set host name", unix.Sethostname([]byte("localhost"))); err != nil {
		return err
	}
	if err := unix.Setdomainname([]byte("(none)")); err != nil { // the kernel's default
		return fmt.Errorf("cannot set domain name: %w", err)
	}
	if !privateNet {
		return nil
	}
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	lo, err := unix.NewIfreq("lo")
	if err != nil {
		return err
	}
	// The kernel gives the interface its address when it comes up.
	lo.SetUint16(unix.IFF_UP | unix.IFF_LOOPBACK | unix.IFF_RUNNING)
	if err := unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, lo); err != nil {
		return fmt.Errorf("cannot set loopback interface flags: %w", err)
	}
	return nil
}

// privateRoot makes root a mount point, for pivot_root, and the store in it
// too, so that the builder cannot replace that directory. None of it shows up
// on the host.
func privateRoot(root string) error {
	if err := needed("unable to make '/' private", unix.Mount("", "/", "", unix.MS_PRIVATE|unix.MS_REC, "")); err != nil {
		return err
	}
	for _, dir := range []string{root, filepath.Join(root, store.DefaultStoreDir)} {
		if err := needed("unable to bind mount '"+dir+"'", unix.Mount(dir, dir, "", unix.MS_BIND, "")); err != nil {
			return err
		}
	}
	return nil
}

// mountSandbox puts the host's files and the kernel's file systems below the
// root directory.
func mountSandbox(spec *sandboxSpec) error {
	root := spec.Root
	for _, b := range spec.Binds {
		if err := bindInto(root, b); err != nil {
			return err
		}
	}
	if err := needed("mounting /proc", unix.Mount("none", filepath.Join(root, "proc"), "proc", 0, "")); err != nil {
		return err
	}
	if spec.HostRoot {
		if err := protectKernel(root); err != nil {
			return err
		}
	}
	if err := unix.Mount("none", filepath.Join(root, "dev/shm"), "tmpfs", 0, "size=50%"); err != nil {
		return fmt.Errorf("mounting /dev/shm: %w", err)
	}
	if spec.OwnTerminals {
		if err := mountTerminals(root); err != nil {
			return err
		}
	}
	return os.Chmod(filepath.Join(root, "etc"), 0o555)
}

// protectKernel makes the kernel's settings read-only. When root runs goonix
// the builder is root for the kernel, and could change them for the whole
// machine. Nix runs such builders as another user. The price is that a builder
// cannot mount /proc again in namespaces of its own.
func protectKernel(root string) error {
	for _, name := range []string{"sys", "sysrq-trigger", "irq", "bus", "fs"} {
		p := filepath.Join(root, "proc", name)
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		if err := unix.Mount(p, p, "", unix.MS_BIND|unix.MS_REC, ""); err != nil {
			return fmt.Errorf("protecting /proc/%s: %w", name, err)
		}
		if err := remountRO(p); err != nil {
			return fmt.Errorf("protecting /proc/%s: %w", name, err)
		}
	}
	return nil
}

// mountTerminals gives the builder its own terminals, or the host's when the
// kernel has only one set of them.
func mountTerminals(root string) error {
	if _, err := os.Lstat("/dev/pts/ptmx"); err != nil {
		return nil
	}
	pts := filepath.Join(root, "dev/pts")
	err := unix.Mount("none", pts, "devpts", 0, "newinstance,mode=0620")
	if errors.Is(err, unix.EINVAL) {
		if err := bindInto(root, sandboxBind{Source: "/dev/pts", Target: "/dev/pts"}); err != nil {
			return err
		}
		return bindInto(root, sandboxBind{Source: "/dev/ptmx", Target: "/dev/ptmx"})
	}
	if err != nil {
		return fmt.Errorf("mounting /dev/pts: %w", err)
	}
	if err := os.Symlink("/dev/pts/ptmx", filepath.Join(root, "dev/ptmx")); err != nil {
		return err
	}
	// Some kernels create it without any permissions.
	return os.Chmod(filepath.Join(pts, "ptmx"), 0o666)
}

// bindInto mounts b.Source at b.Target below root. A symlink cannot be
// mounted, so it is copied.
func bindInto(root string, b sandboxBind) error {
	target := filepath.Join(root, b.Target)
	fi, err := os.Lstat(b.Source)
	if err != nil {
		if b.Optional && errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("getting attributes of path '%s': %w", b.Source, err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	switch {
	case fi.Mode()&os.ModeSymlink != 0:
		link, err := os.Readlink(b.Source)
		if err != nil {
			return err
		}
		return os.Symlink(link, target)
	case fi.IsDir():
		if err := os.MkdirAll(target, 0o755); err != nil {
			return err
		}
	default:
		// It may be a file of the host, in a directory that is mounted
		// already, so it is not truncated.
		f, err := os.OpenFile(target, os.O_CREATE|os.O_RDONLY, 0o644)
		if err != nil {
			return err
		}
		f.Close()
	}
	if err := unix.Mount(b.Source, target, "", unix.MS_BIND|unix.MS_REC, ""); err != nil {
		return fmt.Errorf("bind mount from '%s' to '%s' failed: %w", b.Source, target, err)
	}
	if !b.ReadOnly {
		return nil
	}
	return remountRO(target)
}

// remountRO makes the bind mount at dst read-only. It keeps the flags the
// mount already has: in a user namespace the kernel refuses a remount that
// would clear locked flags such as nosuid and nodev (NixOS mounts /nix/store
// with both).
func remountRO(dst string) error {
	var st unix.Statfs_t
	if err := unix.Statfs(dst, &st); err != nil {
		return err
	}
	flags := uintptr(unix.MS_BIND | unix.MS_REMOUNT | unix.MS_RDONLY)
	for _, m := range []struct{ st, ms uintptr }{
		{unix.ST_NOSUID, unix.MS_NOSUID},
		{unix.ST_NODEV, unix.MS_NODEV},
		{unix.ST_NOEXEC, unix.MS_NOEXEC},
		{unix.ST_NOATIME, unix.MS_NOATIME},
		{unix.ST_NODIRATIME, unix.MS_NODIRATIME},
		{unix.ST_RELATIME, unix.MS_RELATIME},
	} {
		if uintptr(st.Flags)&m.st != 0 {
			flags |= m.ms
		}
	}
	return unix.Mount("", dst, "", flags, "")
}

// pivotInto makes root the root directory and lets go of the host's files.
func pivotInto(root string) error {
	if err := os.Chdir(root); err != nil {
		return err
	}
	const old = "real-root"
	if err := os.Mkdir(old, 0); err != nil {
		return err
	}
	if err := unix.PivotRoot(".", old); err != nil {
		return fmt.Errorf("cannot pivot old root directory onto '%s': %w", filepath.Join(root, old), err)
	}
	if err := unix.Chroot("."); err != nil {
		return fmt.Errorf("cannot change root directory to '%s': %w", root, err)
	}
	if err := unix.Unmount(old, unix.MNT_DETACH); err != nil {
		return fmt.Errorf("cannot unmount real root filesystem: %w", err)
	}
	return os.Remove(old)
}

// closeOnExec keeps the builder from inheriting file descriptors from first
// up.
func closeOnExec(first uint) error {
	err := unix.CloseRange(first, ^uint(0)>>1, unix.CLOSE_RANGE_CLOEXEC)
	if err == nil {
		return nil
	}
	// Kernels before 5.11.
	fds, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return err
	}
	for _, e := range fds {
		var fd uint
		if _, err := fmt.Sscan(e.Name(), &fd); err == nil && fd >= first {
			unix.CloseOnExec(int(fd))
		}
	}
	return nil
}

// limitBuilder takes away what this process may do and the builder may not,
// and makes the process look the same on every machine.
func limitBuilder(system string) error {
	// The hard limit may already be lower, and then it stays.
	core := unix.Rlimit{Cur: 0, Max: unix.RLIM_INFINITY}
	if err := unix.Setrlimit(unix.RLIMIT_CORE, &core); err != nil {
		if err := unix.Getrlimit(unix.RLIMIT_CORE, &core); err != nil {
			return err
		}
		core.Cur = 0
		if err := unix.Setrlimit(unix.RLIMIT_CORE, &core); err != nil {
			return err
		}
	}
	setPersonality(system)
	if err := unix.Prctl(unix.PR_CAP_AMBIENT, unix.PR_CAP_AMBIENT_CLEAR_ALL, 0, 0, 0); err != nil {
		return err
	}
	hdr := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var caps [2]unix.CapUserData
	if err := unix.Capget(&hdr, &caps[0]); err != nil {
		return err
	}
	caps[0].Inheritable, caps[1].Inheritable = 0, 0
	if err := unix.Capset(&hdr, &caps[0]); err != nil {
		return err
	}
	return filterSyscalls()
}

// setPersonality turns off address space randomisation, and makes uname name a
// 32-bit machine for the 32-bit systems. As in Nix, a kernel that refuses the
// first is no error.
func setPersonality(system string) {
	const (
		query         = 0xffffffff
		linux32       = 0x0008
		noRandomize   = 0x0040000
		personalityNr = unix.SYS_PERSONALITY
	)
	switch system {
	case "i686-linux", "armv7l-linux", "armv6l-linux", "armv5tel-linux":
		_, _, _ = unix.Syscall(personalityNr, linux32, 0, 0)
	}
	if cur, _, errno := unix.Syscall(personalityNr, query, 0, 0); errno == 0 {
		_, _, _ = unix.Syscall(personalityNr, cur|noRandomize, 0, 0)
	}
}

// syscallTable has the numbers of the system calls that a builder is refused.
type syscallTable struct {
	arch uint32
	// chmods maps each call that sets a file mode to the index of its mode.
	chmods map[uint32]uint32
	xattrs []uint32
}

// x32 is the bit that marks a call of the x32 ABI.
const x32 = 0x40000000

// syscallTables are the ABIs that each kind of machine can run, as in Nix's
// setupSeccomp.
var syscallTables = map[string][]syscallTable{
	"amd64": {
		{
			arch: unix.AUDIT_ARCH_X86_64,
			chmods: map[uint32]uint32{
				90: 1, 91: 1, 268: 2, 452: 2,
				x32 | 90: 1, x32 | 91: 1, x32 | 268: 2, x32 | 452: 2,
			},
			xattrs: []uint32{188, 189, 190, 191, 192, 193, x32 | 188, x32 | 189, x32 | 190, x32 | 191, x32 | 192, x32 | 193},
		},
		{
			arch:   unix.AUDIT_ARCH_I386,
			chmods: map[uint32]uint32{15: 1, 94: 1, 306: 2, 452: 2},
			xattrs: []uint32{226, 227, 228, 229, 230, 231},
		},
	},
	"arm64": {
		{
			arch:   unix.AUDIT_ARCH_AARCH64,
			chmods: map[uint32]uint32{52: 1, 53: 2, 452: 2},
			xattrs: []uint32{5, 6, 7, 8, 9, 10},
		},
		{
			arch:   unix.AUDIT_ARCH_ARM,
			chmods: map[uint32]uint32{15: 1, 94: 1, 333: 2, 452: 2},
			xattrs: []uint32{226, 227, 228, 229, 230, 231},
		},
	},
}

// syscallFilter is the seccomp program for tables. Setting a set-user-ID or
// set-group-ID bit fails with EPERM, and reading or writing an extended
// attribute with ENOTSUP: neither can be in a store object.
func syscallFilter(tables []syscallTable) []unix.SockFilter {
	const (
		offNr, offArch, offArgs = 0, 4, 16 // in struct seccomp_data
		load                    = unix.BPF_LD | unix.BPF_W | unix.BPF_ABS
		ret                     = unix.BPF_RET | unix.BPF_K
		ifEqual                 = unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K
		ifAnyBit                = unix.BPF_JMP | unix.BPF_JSET | unix.BPF_K
	)
	refuse := func(errno unix.Errno) unix.SockFilter {
		return unix.SockFilter{Code: ret, K: unix.SECCOMP_RET_ERRNO | uint32(errno)}
	}
	allow := unix.SockFilter{Code: ret, K: unix.SECCOMP_RET_ALLOW}
	prog := []unix.SockFilter{{Code: load, K: offArch}}
	for _, t := range tables {
		body := []unix.SockFilter{{Code: load, K: offNr}}
		for _, nr := range t.xattrs {
			body = append(body, unix.SockFilter{Code: ifEqual, K: nr, Jf: 1}, refuse(unix.ENOTSUP))
		}
		for nr, arg := range t.chmods {
			body = append(body,
				unix.SockFilter{Code: ifEqual, K: nr, Jf: 4},
				unix.SockFilter{Code: load, K: offArgs + 8*arg}, // the low half, on little-endian machines
				unix.SockFilter{Code: ifAnyBit, K: unix.S_ISUID | unix.S_ISGID, Jf: 1},
				refuse(unix.EPERM),
				allow)
		}
		body = append(body, allow)
		prog = append(prog, unix.SockFilter{Code: ifEqual, K: t.arch, Jf: uint8(len(body))})
		prog = append(prog, body...)
	}
	return append(prog, unix.SockFilter{Code: ret, K: unix.SECCOMP_RET_KILL_THREAD})
}

// filterSyscalls installs syscallFilter for this thread. A kernel that cannot
// filter is no error, as in Nix when it builds as the calling user.
func filterSyscalls() error {
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return err
	}
	tables := syscallTables[runtime.GOARCH]
	if tables == nil {
		return nil
	}
	filter := syscallFilter(tables)
	prog := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
	_ = unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&prog)), 0, 0)
	runtime.KeepAlive(filter)
	return nil
}
