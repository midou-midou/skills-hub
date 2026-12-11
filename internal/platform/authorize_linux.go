//go:build linux

package platform

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// elevate runs the helper through pkexec when the system provides it.
func elevate(req Request) error {
	exe, err := executablePath()
	if err != nil {
		return fmt.Errorf("%w: cannot locate the application: %v", ErrAuthorizationUnavailable, err)
	}
	pkexec, err := exec.LookPath("pkexec")
	if err != nil {
		return fmt.Errorf("%w: no polkit agent; fix permissions on %s or install pkexec to approve this operation", ErrAuthorizationUnavailable, req.Path)
	}
	args := helperArgs(req, exe)
	cmd := exec.Command(pkexec, args[1:]...)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	runErr := cmd.Run()
	if runErr == nil {
		return nil
	}
	message := strings.TrimSpace(output.String())
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		switch exitErr.ExitCode() {
		case 126, 127:
			return fmt.Errorf("%w: %s", ErrAuthorizationDenied, detailOr(req))
		case 125:
			return fmt.Errorf("%w: %s", ErrAuthorizationUnavailable, message)
		}
	}
	if message == "" {
		message = runErr.Error()
	}
	return fmt.Errorf("%s was not completed: %s", detailOr(req), message)
}
