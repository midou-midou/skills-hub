//go:build linux || darwin

package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// CreateDirLink makes a directory symbolic link with the platform file API.
func CreateDirLink(link, target string) error {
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
	return os.Symlink(target, link)
}

func permissionDenied(err error) bool {
	return errors.Is(err, fs.ErrPermission)
}
