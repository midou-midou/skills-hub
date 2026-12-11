//go:build !windows && !linux && !darwin

package platform

import "errors"

// CreateDirLink is unsupported outside the validated desktop targets.
func CreateDirLink(link, target string) error {
	return errors.New("directory links are supported on Windows and Linux only")
}

func permissionDenied(err error) bool {
	return false
}
