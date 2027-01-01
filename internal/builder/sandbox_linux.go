// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package builder

import (
	"context"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/store/local"
)

// The ids that the builder has inside the sandbox, as in Nix. They stand for
// the user who runs goonix.
const (
	sandboxUID = 1000
	sandboxGID = 100
)

// sandboxBuildDir is the build directory as the builder sees it.
const sandboxBuildDir = "/build"

// sandboxStageEnv makes goonix, when it starts, enter the sandbox that is
// described on file descriptor 3 and turn into the builder.
const sandboxStageEnv = "GOONIX_SANDBOX_STAGE"

// sandboxEnter is the value of that variable.
const sandboxEnter = "enter"

// sandboxStage is what startSandbox sets the variable to. A test changes it to
// save the coverage counters of the new process.
var sandboxStage = sandboxEnter

// sandboxSpec is what the process that enters the sandbox has to know. It is
// passed on as gob, because variables and arguments need not be UTF-8.
type sandboxSpec struct {
	Root       string
	Binds      []sandboxBind
	PrivateNet bool
	// OwnTerminals gives the builder a /dev/pts of its own.
	OwnTerminals bool
	// HostRoot is set when the builder is root for the kernel.
	HostRoot bool
	System   string
	Builder  string
	Args     []string
	Env      []string
}

// sandboxBind makes Source appear at Target.
type sandboxBind struct {
	Source, Target     string
	ReadOnly, Optional bool
}

// sandboxFailure is written to file descriptor 4 when the builder cannot
// start. The descriptor closes without it when the builder starts.
type sandboxFailure struct {
	// NoNamespaces is set when this system does not let goonix make a sandbox.
	NoNamespaces bool `json:"noNamespaces"`
	// NoBuilder is set when the sandbox is there and the builder is not, or is
	// no program.
	NoBuilder bool   `json:"noBuilder"`
	Message   string `json:"message"`
}

// runSandboxed runs the builder in its own user, mount, process, network, IPC
// and host name namespaces, with root as its file system. A fixed-output build
// keeps the host's network. The outputs are below root afterwards. It returns
// errMountFallback when the sandbox cannot be set up; the builder has not run
// then.
func (b *Builder) runSandboxed(ctx context.Context, s *buildSpawn, root string) error {
	binds, err := b.sandboxBinds(s)
	if err != nil {
		return err
	}
	has := func(target string) bool {
		return slices.ContainsFunc(binds, func(b sandboxBind) bool { return b.Target == target })
	}
	hostDev := has("/dev")
	if err := writeSandboxFiles(root, s.privateNet, hostDev); err != nil {
		return err
	}
	spec := sandboxSpec{
		Root:         root,
		Binds:        binds,
		PrivateNet:   s.privateNet,
		OwnTerminals: !hostDev && !has("/dev/pts") && !has("/dev/ptmx"),
		HostRoot:     hostRoot(),
		System:       s.system,
		Builder:      s.builder,
		Args:         append([]string{filepath.Base(s.builder)}, s.args...),
		Env:          s.env,
	}
	log := b.log()
	defer log.flush()
	return startSandbox(ctx, &spec, log, s.started)
}

// startSandbox runs this program again in new namespaces, where it becomes the
// builder, and copies what the builder writes to log. It calls started when the
// builder runs. When ctx is done it kills the builder.
func startSandbox(ctx context.Context, spec *sandboxSpec, log io.Writer, started func()) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	specR, specW, err := os.Pipe()
	if err != nil {
		return err
	}
	defer specR.Close()
	defer specW.Close()
	failR, failW, err := os.Pipe()
	if err != nil {
		return err
	}
	defer failR.Close()
	defer failW.Close()
	output, builderEnd, err := builderOutput()
	if err != nil {
		return err
	}
	defer output.Close()
	defer builderEnd.Close()

	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = []string{sandboxStageEnv + "=" + sandboxStage}
	cmd.Stdout = builderEnd
	cmd.Stderr = builderEnd
	cmd.ExtraFiles = []*os.File{specR, failW}
	attr := &syscall.SysProcAttr{
		Cloneflags: unix.CLONE_NEWUSER | unix.CLONE_NEWNS | unix.CLONE_NEWPID | unix.CLONE_NEWIPC | unix.CLONE_NEWUTS,
		// No controlling terminal, and no signals from the user's terminal.
		// The kernel stops the builder when goonix ends.
		Setsid:      true,
		Pdeathsig:   unix.SIGKILL,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: sandboxUID, HostID: os.Getuid(), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: sandboxGID, HostID: os.Getgid(), Size: 1}},
		// The new process is not root in its namespace, so it needs these to
		// keep the right to set the sandbox up. The builder does not get them.
		AmbientCaps: []uintptr{unix.CAP_SYS_ADMIN, unix.CAP_NET_ADMIN, unix.CAP_SYS_CHROOT},
	}
	if spec.PrivateNet {
		attr.Cloneflags |= unix.CLONE_NEWNET
	}
	if os.Geteuid() == 0 && maySetGroups() {
		// Only root can drop its supplementary groups.
		attr.GidMappingsEnableSetgroups = true
		attr.Credential = &syscall.Credential{Uid: sandboxUID, Gid: sandboxGID}
	}
	cmd.SysProcAttr = attr

	// Pdeathsig is about the thread that started the process.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := cmd.Start(); err != nil {
		if noNamespaces(err) {
			return fmt.Errorf("%w: %w", errMountFallback, err)
		}
		return err
	}
	specR.Close()
	failW.Close()
	builderEnd.Close()
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		// A terminal reports the end of its output as an error.
		_, _ = io.Copy(log, output)
		// When the log cannot be written, the builder must still not wait.
		_, _ = io.Copy(io.Discard, output)
	}()
	encodeErr := gob.NewEncoder(specW).Encode(spec)
	specW.Close()
	report, readErr := io.ReadAll(failR)
	// The sandbox closes its end when it becomes the builder.
	started()
	err = cmd.Wait()
	<-copied
	if len(report) > 0 {
		var fail sandboxFailure
		if err := json.Unmarshal(report, &fail); err != nil {
			return err
		}
		if fail.NoNamespaces {
			return fmt.Errorf("%w: %s", errMountFallback, fail.Message)
		}
		if fail.NoBuilder {
			return noBuilder(log, fail.Message)
		}
		return errors.New(fail.Message)
	}
	return errors.Join(encodeErr, readErr, builderExitError(err))
}

// noNamespaces reports whether err is how a system says that this user cannot
// have namespaces: they are not there, not allowed, or used up.
func noNamespaces(err error) bool {
	for _, errno := range []unix.Errno{unix.EPERM, unix.EACCES, unix.EINVAL, unix.ENOSYS, unix.ENOSPC, unix.EUSERS} {
		if errors.Is(err, errno) {
			return true
		}
	}
	return false
}

// maySetGroups is false for the root of a user namespace that an ordinary user
// made.
func maySetGroups() bool {
	v, err := os.ReadFile("/proc/self/setgroups")
	return err != nil || strings.TrimSpace(string(v)) != "deny"
}

// hostRoot reports whether this user is root outside of the user namespace that
// goonix may run in.
func hostRoot() bool {
	ids, err := os.ReadFile("/proc/self/uid_map")
	if err != nil {
		return os.Getuid() == 0
	}
	for _, line := range strings.Split(string(ids), "\n") {
		var inside, outside, count int64
		if _, err := fmt.Sscan(line, &inside, &outside, &count); err != nil {
			continue
		}
		if uid := int64(os.Getuid()); uid >= inside && uid < inside+count {
			return outside+uid-inside == 0
		}
	}
	return false
}

// writeSandboxFiles creates the directories and plain files of the builder's
// file system below root, which must be an empty directory.
func writeSandboxFiles(root string, privateNet, hostDev bool) error {
	dirs := map[string]os.FileMode{
		"tmp":  0o777 | os.ModeSticky,
		"etc":  0o755,
		"proc": 0o755,
		"dev":  0o755,
		strings.TrimPrefix(store.DefaultStoreDir, "/"): 0o775 | os.ModeSticky,
	}
	links := map[string]string{}
	if !hostDev {
		dirs["dev/shm"], dirs["dev/pts"] = 0o755, 0o755
		links["dev/fd"] = "/proc/self/fd"
		links["dev/stdin"] = "/proc/self/fd/0"
		links["dev/stdout"] = "/proc/self/fd/1"
		links["dev/stderr"] = "/proc/self/fd/2"
	}
	for name, mode := range dirs {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			return err
		}
		if err := os.Chmod(p, mode); err != nil {
			return err
		}
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			return err
		}
	}
	files := map[string]string{
		"etc/passwd": fmt.Sprintf("root:x:0:0:Nix build user:%[3]s:/noshell\n"+
			"nixbld:x:%[1]d:%[2]d:Nix build user:%[3]s:/noshell\n"+
			"nobody:x:65534:65534:Nobody:/:/noshell\n", sandboxUID, sandboxGID, sandboxBuildDir),
		"etc/group": fmt.Sprintf("root:x:0:\nnixbld:!:%d:\nnogroup:x:65534:\n", sandboxGID),
	}
	if privateNet {
		files["etc/hosts"] = "127.0.0.1 localhost\n::1 localhost\n"
	} else {
		files["etc/nsswitch.conf"] = "hosts: files dns\nservices: files\n"
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// sandboxBinds lists the host files that the builder sees: what the settings
// name, the inputs, the devices, and for a build with network access the files
// that name lookups and TLS need. They are in the order to mount them in.
func (b *Builder) sandboxBinds(s *buildSpawn) ([]sandboxBind, error) {
	binds, err := b.sandboxPaths()
	if err != nil {
		return nil, err
	}
	binds[sandboxBuildDir] = sandboxBind{Source: s.tmpDir}
	for _, phys := range s.inputs {
		binds[store.DefaultStoreDir+"/"+filepath.Base(phys)] = sandboxBind{Source: phys, ReadOnly: true}
	}
	// The builder makes these.
	for _, p := range s.outPaths {
		delete(binds, p)
	}
	var host []string
	if _, hostDev := binds["/dev"]; !hostDev {
		host = []string{"/dev/full", "/dev/null", "/dev/random", "/dev/tty", "/dev/urandom", "/dev/zero"}
		if hasKVM() {
			host = append(host, "/dev/kvm")
		}
	}
	if !s.privateNet {
		host = append(host, "/etc/resolv.conf", "/etc/services", "/etc/hosts")
		if ca := hostCAFile(); ca != "" {
			const target = "/etc/ssl/certs/ca-certificates.crt"
			if _, ok := binds[target]; !ok {
				binds[target] = sandboxBind{Source: ca, ReadOnly: true}
			}
		}
	}
	for _, p := range host {
		if _, ok := binds[p]; ok {
			continue
		}
		if real, err := filepath.EvalSymlinks(p); err == nil {
			binds[p] = sandboxBind{Source: real, ReadOnly: strings.HasPrefix(p, "/etc/")}
		}
	}
	// A directory comes before what is in it.
	list := make([]sandboxBind, 0, len(binds))
	for _, target := range slices.Sorted(maps.Keys(binds)) {
		bind := binds[target]
		if bind.Source == "/proc" {
			continue // the builder gets its own
		}
		bind.Target = target
		list = append(list, bind)
	}
	return list, nil
}

func hasKVM() bool { return unix.Access("/dev/kvm", unix.R_OK|unix.W_OK) == nil }

// sandboxShells are the default sandbox-paths of the Nix 2.24.9 release: a
// static busybox that has little but a shell.
var sandboxShells = map[string]string{
	"amd64": "/nix/store/p66hqwsh90q1xdb6ss31105rr11s4z9v-busybox-static-x86_64-unknown-linux-musl-1.36.1/bin/busybox",
	"arm64": "/nix/store/s3z71508m79mk3v7hxaw56y7hjmhsqqp-busybox-static-aarch64-unknown-linux-musl-1.36.1/bin/busybox",
	"386":   "/nix/store/hlim33sahk3av784n8sgv98dzhghr75i-busybox-static-i686-unknown-linux-musl-1.36.1/bin/busybox",
}

var warnHostShell sync.Once

// sandboxPaths is the sandbox-paths and extra-sandbox-paths settings by target,
// with the closures of the store paths in them. Without the first setting
// /bin/sh is the shell that Nix's release has, and the host's shell if that one
// is not there. missingSandboxPaths are to be downloaded before.
func (b *Builder) sandboxPaths() (map[string]sandboxBind, error) {
	settings, err := loadNixSettings()
	if err != nil {
		return nil, err
	}
	binds := map[string]sandboxBind{}
	paths, set := settings["sandbox-paths"]
	if !set {
		shell := sandboxShells[runtime.GOARCH]
		if b.haveFile(shell) {
			paths = "/bin/sh=" + shell
		} else {
			warnHostShell.Do(func() {
				fmt.Fprintf(os.Stderr, "warning: builders get the host's /bin/sh, because '%s' is not available\n", shell)
			})
			if binds, err = hostShellBinds(); err != nil {
				return nil, err
			}
		}
	}
	entries := strings.Fields(paths + " " + settings["extra-sandbox-paths"])
	slices.Sort(entries) // Nix has them in a set. The last one for a target wins.
	for _, entry := range entries {
		entry, optional := strings.CutSuffix(entry, "?")
		target, source, ok := strings.Cut(entry, "=")
		if !ok {
			source = target
		}
		_, inStore := storeObject(source)
		binds[target] = sandboxBind{Source: source, ReadOnly: inStore, Optional: optional}
	}
	for target, bind := range maps.Clone(binds) {
		obj, inStore := storeObject(bind.Source)
		if !inStore {
			continue
		}
		bind.Source = b.inputFile(bind.Source)
		binds[target] = bind
		closure, err := b.anyClosure(obj)
		if err != nil {
			return nil, err
		}
		for _, p := range closure {
			binds[p] = sandboxBind{Source: b.inputFile(p), ReadOnly: true}
		}
	}
	return binds, nil
}

// missingSandboxPaths are the store paths among the sandbox paths that neither
// this store nor Nix knows.
func (b *Builder) missingSandboxPaths() ([]string, error) {
	settings, err := loadNixSettings()
	if err != nil {
		return nil, err
	}
	var missing []string
	paths, set := settings["sandbox-paths"]
	if shell := sandboxShells[runtime.GOARCH]; !set && !b.haveFile(shell) {
		if obj, ok := storeObject(shell); ok {
			missing = append(missing, obj)
		}
	}
	for _, entry := range strings.Fields(paths + " " + settings["extra-sandbox-paths"]) {
		target, source, ok := strings.Cut(strings.TrimSuffix(entry, "?"), "=")
		if !ok {
			source = target
		}
		obj, inStore := storeObject(source)
		if !inStore || slices.Contains(missing, obj) || isSandboxShell(obj) && b.haveFile(source) {
			continue
		}
		if valid, err := b.Store.HasPath(obj); err != nil {
			return nil, err
		} else if !valid && hostClosure(obj) == nil {
			missing = append(missing, obj)
		}
	}
	return missing, nil
}

// anyClosure is the closure of the store path obj, which need not be in this
// store.
func (b *Builder) anyClosure(obj string) ([]string, error) {
	valid, err := b.Store.HasPath(obj)
	if err != nil {
		return nil, err
	}
	if valid {
		return b.newPathGraph().closure([]string{obj})
	}
	if !isSandboxShell(obj) {
		if closure := hostClosure(obj); closure != nil {
			return closure, nil
		}
	}
	return []string{obj}, nil
}

var hostClosures sync.Map // from store path to []string

// hostClosure is the closure of a store path that Nix has on this machine, or
// nil.
func hostClosure(obj string) []string {
	if known, ok := hostClosures.Load(obj); ok {
		return known.([]string)
	}
	out, err := exec.Command("nix-store", "--query", "--requisites", obj).Output()
	if err != nil {
		return nil
	}
	closure := strings.Fields(string(out))
	hostClosures.Store(obj, closure)
	return closure
}

// isSandboxShell reports whether obj holds one of sandboxShells. Those are
// static, so they have no references.
func isSandboxShell(obj string) bool {
	for _, shell := range sandboxShells {
		if strings.HasPrefix(shell, obj+"/") {
			return true
		}
	}
	return false
}

// inputFile is where p is on the host: in this store if it is valid there, and
// otherwise at p itself.
func (b *Builder) inputFile(p string) string {
	if obj, ok := storeObject(p); ok {
		if valid, err := b.Store.HasPath(obj); err == nil && valid {
			return local.PhysicalPath(b.Store.Root, obj) + strings.TrimPrefix(p, obj)
		}
	}
	return p
}

// haveFile reports whether p is there, in this store or on the host.
func (b *Builder) haveFile(p string) bool {
	_, err := os.Stat(b.inputFile(p))
	return err == nil
}

// hostShellBinds are /bin/sh and the libraries it is linked with.
func hostShellBinds() (map[string]sandboxBind, error) {
	shell, err := filepath.EvalSymlinks("/bin/sh")
	if err != nil {
		return nil, err
	}
	binds := map[string]sandboxBind{"/bin/sh": {Source: shell, ReadOnly: true}}
	// ldd fails for a static shell, which needs nothing else.
	out, err := exec.Command("ldd", shell).Output()
	if err != nil {
		return binds, nil
	}
	for _, field := range strings.Fields(string(out)) {
		if !strings.HasPrefix(field, "/") {
			continue
		}
		real, err := filepath.EvalSymlinks(field)
		if err != nil {
			return nil, err
		}
		binds[field] = sandboxBind{Source: real, ReadOnly: true}
	}
	return binds, nil
}

// hostCAFile is the certificate bundle a fixed-output build gets, found the
// way Nix picks its ssl-cert-file setting. It is empty when there is none.
func hostCAFile() string {
	for _, p := range []string{os.Getenv("NIX_SSL_CERT_FILE"), os.Getenv("SSL_CERT_FILE"), "/etc/ssl/certs/ca-certificates.crt", "/nix/var/nix/profiles/default/etc/ssl/certs/ca-bundle.crt"} {
		if p == "" {
			continue
		}
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			continue
		}
		if fi, err := os.Stat(real); err == nil && fi.Mode().IsRegular() {
			return real
		}
	}
	return ""
}

// builderOutput returns the two ends of what the builder writes. As in Nix it
// is a terminal that changes nothing, or a pipe where there are no terminals.
func builderOutput() (output, builderEnd *os.File, err error) {
	output, err = os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return os.Pipe()
	}
	defer func() {
		if err != nil {
			output.Close()
			output, builderEnd, err = os.Pipe()
		}
	}()
	fd := int(output.Fd())
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		return nil, nil, err
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		return nil, nil, err
	}
	builderEnd, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	if err := makeRaw(int(builderEnd.Fd())); err != nil {
		builderEnd.Close()
		return nil, nil, err
	}
	return output, builderEnd, nil
}

// makeRaw is cfmakeraw. Without it the terminal turns \n into \r\n.
func makeRaw(fd int) error {
	term, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return err
	}
	term.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
	term.Oflag &^= unix.OPOST
	term.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	term.Cflag &^= unix.CSIZE | unix.PARENB
	term.Cflag |= unix.CS8
	return unix.IoctlSetTermios(fd, unix.TCSETS, term)
}
