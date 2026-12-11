//go:build windows

package platform

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

// elevate runs the helper with the runas verb and waits for its exit status.
func elevate(req Request) error {
	exe, err := executablePath()
	if err != nil {
		return fmt.Errorf("%w: cannot locate the application: %v", ErrAuthorizationUnavailable, err)
	}
	powershell, err := exec.LookPath("powershell.exe")
	if err != nil {
		return fmt.Errorf("%w: powershell.exe is not available for the approval prompt", ErrAuthorizationUnavailable)
	}
	args := helperArgs(req, exe)
	quoted := make([]string, 0, len(args))
	for _, arg := range args {
		quoted = append(quoted, psQuote(arg))
	}
	script := fmt.Sprintf(
		"$p = Start-Process -FilePath %s -ArgumentList @(%s) -Verb RunAs -Wait -PassThru -WindowStyle Hidden; exit $p.ExitCode",
		psQuote(exe), strings.Join(quoted[1:], ", "),
	)
	cmd := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	runErr := cmd.Run()
	message := strings.TrimSpace(output.String())
	if runErr == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(message), "canceled by the user") ||
		strings.Contains(strings.ToLower(message), "cancelled by the user") {
		return fmt.Errorf("%w: %s", ErrAuthorizationCancelled, detailOr(req))
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		switch exitErr.ExitCode() {
		case 3:
			return fmt.Errorf("%w: %s", ErrAuthorizationCancelled, detailOr(req))
		case 2:
			return fmt.Errorf("%w: %s", ErrAuthorizationDenied, detailOr(req))
		}
	}
	if message == "" {
		message = runErr.Error()
	}
	return fmt.Errorf("%s was not completed: %s", detailOr(req), message)
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
