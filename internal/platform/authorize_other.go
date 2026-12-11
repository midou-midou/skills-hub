//go:build !windows && !linux

package platform

import "fmt"

func elevate(req Request) error {
	return fmt.Errorf("%w: elevation is unsupported on this platform", ErrAuthorizationUnavailable)
}
