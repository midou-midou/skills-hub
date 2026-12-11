package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// LinkState describes what a skill target currently holds.
type LinkState string

const (
	LinkMissing   LinkState = "missing"
	LinkHealthy   LinkState = "healthy"
	LinkBroken    LinkState = "broken"
	LinkDirectory LinkState = "directory"
	LinkFile      LinkState = "file"
	LinkOther     LinkState = "other"
)

// LinkInfo is the observed state of one target path.
type LinkInfo struct {
	Path     string
	State    LinkState
	Target   string
	Resolved string
	IsDir    bool
}

// InspectLink reports the state of path without following a final link.
func InspectLink(path string) (LinkInfo, error) {
	info := LinkInfo{Path: path}
	kind, err := StatKind(path)
	if err != nil {
		return info, err
	}
	switch kind {
	case KindMissing:
		info.State = LinkMissing
	case KindDir:
		info.State = LinkDirectory
		info.IsDir = true
	case KindFile:
		info.State = LinkFile
	case KindOther:
		info.State = LinkOther
	case KindLink:
		target, err := os.Readlink(path)
		if err != nil {
			return info, err
		}
		info.Target = target
		resolved := target
		if !filepath.IsAbs(resolved) {
			resolved = filepath.Join(filepath.Dir(path), target)
		}
		info.Resolved = filepath.Clean(resolved)
		resolvedInfo, err := os.Stat(info.Resolved)
		if err != nil {
			info.State = LinkBroken
			return info, nil
		}
		info.IsDir = resolvedInfo.IsDir()
		if resolvedInfo.IsDir() {
			info.State = LinkHealthy
		} else {
			info.State = LinkFile
		}
	}
	return info, nil
}

// SamePath compares two paths after resolving links, ignoring case on Windows.
func SamePath(a, b string) bool {
	resolvedA, errA := Resolve(a)
	resolvedB, errB := Resolve(b)
	if errA != nil || errB != nil {
		resolvedA = filepath.Clean(a)
		resolvedB = filepath.Clean(b)
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(resolvedA, resolvedB)
	}
	return resolvedA == resolvedB
}

// VerifyLink reports whether link is a healthy directory link to target.
func VerifyLink(link, target string) (bool, LinkInfo, error) {
	info, err := InspectLink(link)
	if err != nil {
		return false, info, err
	}
	if info.State != LinkHealthy || !info.IsDir {
		return false, info, nil
	}
	return SamePath(info.Resolved, target), info, nil
}

// RemoveDirLink removes only a symbolic link, never the directory it points to.
func RemoveDirLink(path string) error {
	kind, err := StatKind(path)
	if err != nil {
		return err
	}
	switch kind {
	case KindMissing:
		return nil
	case KindLink:
		return os.Remove(path)
	default:
		return fmt.Errorf("refusing to remove a non-link: %s", path)
	}
}

// PermissionDenied reports whether an error means the process lacked rights.
func PermissionDenied(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrPermission) {
		return true
	}
	return permissionDenied(err)
}
