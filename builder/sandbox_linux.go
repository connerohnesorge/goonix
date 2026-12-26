// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package builder

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/local"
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

// sandboxSpec is what the process that enters the sandbox has to know.
type sandboxSpec struct {
	Root       string        `json:"root"`
	Binds      []sandboxBind `json:"binds"`
	PrivateNet bool          `json:"privateNet"`
	System     string        `json:"system"`
	Builder    string        `json:"builder"`
	Args       []string      `json:"args"`
	Env        []string      `json:"env"`
}

// sandboxBind makes Source appear at Target.
type sandboxBind struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"readOnly"`
	Optional bool   `json:"optional"`
}

// sandboxFailure is written to file descriptor 4 when the builder cannot
// start. The descriptor closes without it when the builder starts.
type sandboxFailure struct {
	// Exec is set when the sandbox is ready and the builder is to blame.
	Exec    bool   `json:"exec"`
	Message string `json:"message"`
}

// runSandboxed runs the builder in its own user, mount, process, network, IPC
// and host name namespaces, with root as its file system. A fixed-output build
// keeps the host's network. The outputs are below root afterwards. It returns
// errMountFallback when the sandbox cannot be set up; the builder has not run
// then.
func (b *Builder) runSandboxed(s *buildSpawn, root string) error {
	if err := writeSandboxFiles(root, s.privateNet); err != nil {
		return err
	}
	binds, err := b.sandboxBinds(s)
	if err != nil {
		return err
	}
	spec := sandboxSpec{
		Root:       root,
		Binds:      binds,
		PrivateNet: s.privateNet,
		System:     s.system,
		Builder:    s.builder,
		Args:       append([]string{filepath.Base(s.builder)}, s.args...),
		Env:        s.env,
	}
	return startSandbox(&spec, b.log())
}

// startSandbox runs this program again in new namespaces, where it becomes the
// builder, and copies what the builder writes to log.
func startSandbox(spec *sandboxSpec, log io.Writer) error {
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

	cmd := exec.Command(exe)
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
	if os.Geteuid() == 0 {
		// Only root can drop its supplementary groups.
		attr.GidMappingsEnableSetgroups = true
		attr.Credential = &syscall.Credential{Uid: sandboxUID, Gid: sandboxGID}
	}
	cmd.SysProcAttr = attr

	// Pdeathsig is about the thread that started the process.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%w: %w", errMountFallback, err)
	}
	specR.Close()
	failW.Close()
	builderEnd.Close()
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		// A terminal reports the end of its output as an error.
		_, _ = io.Copy(log, output)
	}()
	encodeErr := json.NewEncoder(specW).Encode(spec)
	specW.Close()
	report, readErr := io.ReadAll(failR)
	err = cmd.Wait()
	<-copied
	if len(report) > 0 {
		var fail sandboxFailure
		if err := json.Unmarshal(report, &fail); err != nil {
			return err
		}
		if fail.Exec {
			return errors.New(fail.Message)
		}
		return fmt.Errorf("%w: %s", errMountFallback, fail.Message)
	}
	return errors.Join(encodeErr, readErr, builderExitError(err))
}

// builderExitError words the end of a builder the way Nix does.
func builderExitError(err error) error {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return err
	}
	if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return fmt.Errorf("builder failed due to signal %d (%s)", ws.Signal(), ws.Signal())
	}
	return fmt.Errorf("builder failed with exit code %d", exit.ExitCode())
}

// writeSandboxFiles creates the directories and plain files of the builder's
// file system below root, which must be an empty directory.
func writeSandboxFiles(root string, privateNet bool) error {
	for _, d := range []struct {
		name string
		mode os.FileMode
	}{
		{"tmp", 0o777 | os.ModeSticky},
		{"etc", 0o755},
		{"proc", 0o755},
		{"dev", 0o755},
		{"dev/shm", 0o755},
		{"dev/pts", 0o755},
		{strings.TrimPrefix(store.DefaultStoreDir, "/"), 0o775 | os.ModeSticky},
	} {
		p := filepath.Join(root, d.name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			return err
		}
		if err := os.Chmod(p, d.mode); err != nil {
			return err
		}
	}
	for _, l := range [][2]string{
		{"/proc/self/fd", "dev/fd"},
		{"/proc/self/fd/0", "dev/stdin"},
		{"/proc/self/fd/1", "dev/stdout"},
		{"/proc/self/fd/2", "dev/stderr"},
	} {
		if err := os.Symlink(l[0], filepath.Join(root, l[1])); err != nil {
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

// sandboxBinds lists the host files that the builder sees: the inputs, the
// shell, the devices, and for a build with network access the files that name
// lookups and TLS need.
func (b *Builder) sandboxBinds(s *buildSpawn) ([]sandboxBind, error) {
	binds := []sandboxBind{{Source: s.tmpDir, Target: sandboxBuildDir}}
	shell, err := b.sandboxPaths()
	if err != nil {
		return nil, err
	}
	binds = append(binds, shell...)
	for _, phys := range s.inputs {
		binds = append(binds, sandboxBind{Source: phys, Target: store.DefaultStoreDir + "/" + filepath.Base(phys), ReadOnly: true})
	}
	host := []string{"/dev/full", "/dev/null", "/dev/random", "/dev/tty", "/dev/urandom", "/dev/zero"}
	if hasKVM() {
		host = append(host, "/dev/kvm")
	}
	if !s.privateNet {
		host = append(host, "/etc/resolv.conf", "/etc/services", "/etc/hosts")
	}
	for _, p := range host {
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			continue
		}
		binds = append(binds, sandboxBind{Source: real, Target: p, ReadOnly: strings.HasPrefix(p, "/etc/")})
	}
	if !s.privateNet {
		if ca := hostCAFile(); ca != "" {
			binds = append(binds, sandboxBind{Source: ca, Target: "/etc/ssl/certs/ca-certificates.crt", ReadOnly: true})
		}
	}
	// The outputs, and what comes first, win over later binds.
	taken := map[string]bool{}
	for _, p := range s.outPaths {
		taken[p] = true
	}
	kept := binds[:0]
	for _, bind := range binds {
		if !taken[bind.Target] {
			taken[bind.Target] = true
			kept = append(kept, bind)
		}
	}
	return kept, nil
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

// sandboxPaths is the sandbox-paths and extra-sandbox-paths settings, with the
// closures of the store paths in them. Without the first setting /bin/sh is
// the shell that Nix's release has, and the host's shell if that one cannot be
// found or downloaded.
func (b *Builder) sandboxPaths() ([]sandboxBind, error) {
	var binds []sandboxBind
	paths, set := builderNixSetting("sandbox-paths")
	if !set {
		def, ok := sandboxShells[runtime.GOARCH]
		if ok {
			ok = b.haveStorePath(def)
		}
		if ok {
			paths = "/bin/sh=" + def
		} else {
			warnHostShell.Do(func() {
				fmt.Fprintf(os.Stderr, "warning: builders get the host's /bin/sh, because '%s' is not available\n", def)
			})
			shell, err := hostShellBinds()
			if err != nil {
				return nil, err
			}
			binds = shell
		}
	}
	extra, _ := builderNixSetting("extra-sandbox-paths")
	for _, entry := range strings.Fields(paths + " " + extra) {
		entry, optional := strings.CutSuffix(entry, "?")
		target, source, ok := strings.Cut(entry, "=")
		if !ok {
			source = target
		}
		if obj, inStore := storeObject(source); inStore {
			closure, err := b.exportReferenceClosure([]string{obj})
			if err != nil {
				return nil, err
			}
			for _, p := range closure {
				binds = append(binds, sandboxBind{Source: b.inputFile(p), Target: p, ReadOnly: true, Optional: optional})
			}
		}
		binds = append(binds, sandboxBind{Source: b.inputFile(source), Target: target, Optional: optional})
	}
	return binds, nil
}

// storeObject is the store path that p is or is inside of.
func storeObject(p string) (string, bool) {
	rest, ok := strings.CutPrefix(p, store.DefaultStoreDir+"/")
	if !ok {
		return "", false
	}
	name, _, _ := strings.Cut(rest, "/")
	return store.DefaultStoreDir + "/" + name, name != ""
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

// haveStorePath reports whether p can be read, in this store or on the host,
// and downloads its store path if not.
func (b *Builder) haveStorePath(p string) bool {
	if _, err := os.Stat(b.inputFile(p)); err == nil {
		return true
	}
	obj, ok := storeObject(p)
	return ok && b.trySubstitutePath(obj)
}

// hostShellBinds are /bin/sh and the libraries it is linked with.
func hostShellBinds() ([]sandboxBind, error) {
	shell, err := filepath.EvalSymlinks("/bin/sh")
	if err != nil {
		return nil, err
	}
	binds := []sandboxBind{{Source: shell, Target: "/bin/sh", ReadOnly: true}}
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
		binds = append(binds, sandboxBind{Source: real, Target: field, ReadOnly: true})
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
