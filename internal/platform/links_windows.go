//go:build windows

package platform

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// CreateDirLink makes a directory symbolic link with the system mklink
// command, as the product requires, and never through a shell string.
func CreateDirLink(link, target string) error {
	if err := SafeCmdPath(link); err != nil {
		return err
	}
	if err := SafeCmdPath(target); err != nil {
		return err
	}
	targetKind, err := StatKind(target)
	if err != nil {
		return err
	}
	if targetKind != KindDir {
		return fmt.Errorf("link target is not a plain directory: %s", target)
	}
	linkKind, err := StatKind(link)
	if err != nil {
		return err
	}
	if linkKind != KindMissing {
		return fmt.Errorf("link path already exists: %s", link)
	}
	cmd := exec.Command("cmd.exe", "/d", "/c", "mklink", "/D", link, target)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(output.String())
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("mklink /D failed for %s: %s", link, message)
	}
	if _, err := os.Lstat(link); err != nil {
		return fmt.Errorf("mklink reported success but %s is missing: %w", link, err)
	}
	return nil
}

func permissionDenied(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	// ERROR_ACCESS_DENIED and ERROR_PRIVILEGE_NOT_HELD.
	return errno == syscall.Errno(5) || errno == syscall.Errno(1314)
}
