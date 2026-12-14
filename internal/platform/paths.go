package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Resolve resolves existing ancestors while preserving a missing final path.
func Resolve(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err == nil {
		return resolved, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if info, statErr := os.Lstat(absolute); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("broken link: %s", absolute)
	}
	parent := filepath.Dir(absolute)
	if parent == absolute {
		return "", err
	}
	base, err := Resolve(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(base, filepath.Base(absolute)), nil
}

func Within(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}

func Separate(a, b string) error {
	a, err := CleanAbsolute(a)
	if err != nil {
		return err
	}
	b, err = CleanAbsolute(b)
	if err != nil {
		return err
	}
	left, err := Resolve(a)
	if err != nil {
		return err
	}
	right, err := Resolve(b)
	if err != nil {
		return err
	}
	if Within(left, right) || Within(right, left) {
		return errors.New("sync root and target must not overlap")
	}
	return nil
}

// Kind classifies what exists at a path without following the final link.
type Kind int

const (
	KindMissing Kind = iota
	KindFile
	KindDir
	KindLink
	KindOther
)

// StatKind reports what a path is, following no final link.
func StatKind(path string) (Kind, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return KindMissing, nil
	}
	if err != nil {
		return KindMissing, err
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		return KindLink, nil
	case info.IsDir():
		return KindDir, nil
	case info.Mode().IsRegular():
		return KindFile, nil
	default:
		return KindOther, nil
	}
}

// IsSymlink reports whether the final path is a symbolic link.
func IsSymlink(path string) (bool, error) {
	kind, err := StatKind(path)
	if err != nil {
		return false, err
	}
	return kind == KindLink, nil
}

// CleanAbsolute returns an absolute path with no control characters, which
// keeps paths unambiguous when they are displayed and passed to system tools.
func CleanAbsolute(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("empty path")
	}
	for _, r := range path {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("path contains control characters: %q", path)
		}
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absolute), nil
}

// EnsureWithin resolves both root and path and rejects a path that leaves the
// root through a link. Missing trailing components are resolved through their
// nearest existing ancestor.
func EnsureWithin(root, path string) error {
	resolvedRoot, err := Resolve(root)
	if err != nil {
		return err
	}
	resolvedPath, err := Resolve(path)
	if err != nil {
		return err
	}
	if !Within(resolvedRoot, resolvedPath) {
		return fmt.Errorf("path escapes %s: %s", resolvedRoot, resolvedPath)
	}
	return nil
}

// EnsureWritable re-checks, immediately before a write, that the target sits
// inside the root, is not the root itself and has a real directory as parent.
func EnsureWritable(root, path string) error {
	resolvedRoot, err := Resolve(root)
	if err != nil {
		return err
	}
	resolvedPath, err := Resolve(path)
	if err != nil {
		return err
	}
	if resolvedPath == resolvedRoot {
		return errors.New("refusing to write the root itself")
	}
	if !Within(resolvedRoot, resolvedPath) {
		return fmt.Errorf("write escapes %s: %s", resolvedRoot, resolvedPath)
	}
	parentKind, err := StatKind(filepath.Dir(path))
	if err != nil {
		return err
	}
	if parentKind != KindDir {
		return fmt.Errorf("parent is not a plain directory: %s", filepath.Dir(path))
	}
	return nil
}

// SafeCmdPath validates a path that will be passed to the system command
// interpreter on Windows. metacharacters that cmd.exe would interpret are
// refused rather than quoted, so a path that reaches mklink is exactly the
// path that was checked.
func SafeCmdPath(path string) error {
	if _, err := CleanAbsolute(path); err != nil {
		return err
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("path must be absolute: %s", path)
	}
	if strings.ContainsAny(path, "\"&|<>^%!`") {
		return fmt.Errorf("path cannot be passed to the system command safely: %s", path)
	}
	for _, part := range strings.Split(path, string(filepath.Separator)) {
		if strings.HasSuffix(part, " ") || strings.HasSuffix(part, ".") {
			return fmt.Errorf("path component has a trailing space or dot: %s", path)
		}
	}
	return nil
}

func ValidateTree(root string) error {
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported linked or special file: %s", path)
		}
		return nil
	})
}
