// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"syscall"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
)

// The exit statuses of nix-build that say why a build failed.
const (
	statusBuilderFailed = 100
	statusHashMismatch  = 102
)

// ExitStatus is the exit status of nix-build for an error of Build. It is 1 for
// every error that has none of its own, and 0 for nil.
func ExitStatus(err error) int {
	if err == nil {
		return 0
	}
	var known *statusError
	if errors.As(err, &known) {
		return known.status
	}
	return 1
}

type statusError struct {
	status int
	err    error
}

func (e *statusError) Error() string { return e.err.Error() }
func (e *statusError) Unwrap() error { return e.err }

// builderFailure is the end of a builder that did not succeed, in Nix's words,
// such as "failed with exit code 1".
type builderFailure string

func (e builderFailure) Error() string { return "builder " + string(e) }

// describeBuilderFailure adds the derivation to a builderFailure in err, and the
// exit status.
func describeBuilderFailure(drvPath string, d *gonixdrv.Derivation, err error) error {
	var failure builderFailure
	if !errors.As(err, &failure) {
		return err
	}
	err = fmt.Errorf("builder for '%s' %s", drvPath, string(failure))
	if isFixedOutput(d) {
		// Nix takes the network for the cause, and does not call the failure
		// permanent.
		return err
	}
	return &statusError{statusBuilderFailed, err}
}

// inputRejected is an error in what a derivation asks for that Nix treats like
// the failure of its builder.
func inputRejected(format string, args ...any) error {
	return &statusError{statusBuilderFailed, fmt.Errorf(format, args...)}
}

// builderExitError words the end of a builder the way Nix does.
func builderExitError(err error) error {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return err
	}
	if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return builderFailure(fmt.Sprintf("failed due to signal %d (%s)", ws.Signal(), signalText(ws.Signal())))
	}
	return builderFailure(fmt.Sprintf("failed with exit code %d", exit.ExitCode()))
}

// signalText is what the C library calls sig. Go has the same words in lower
// case, but for real-time signals.
func signalText(sig syscall.Signal) string {
	s := sig.String()
	return strings.ToUpper(s[:1]) + s[1:]
}

// noBuilder reports on log why a builder does not start. Nix finds out in the
// process that would have been the builder, so for Nix that one has failed.
func noBuilder(log io.Writer, message string) error {
	fmt.Fprintf(log, "error: %s\n", message)
	return builderFailure("failed with exit code 1")
}
