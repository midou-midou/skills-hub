package skills

import (
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Snapshot is the content digest of one skill directory.
type Snapshot struct {
	MD5   string
	Files []FileDigest
}

// FileMD5 hashes one regular file.
func FileMD5(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := md5.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// DigestDir computes the file list and the overall digest of a skill. Paths are
// slash separated and sorted as UTF-8, keeping letter case, and each path and
// file digest is length-delimited so enumeration order cannot change the
// result. The managed metadata directory is outside the content range.
func DigestDir(dir string) (Snapshot, error) {
	var snapshot Snapshot
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == dir {
			return nil
		}
		if entry.IsDir() {
			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("unsupported linked directory: %s", path)
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsupported linked file: %s", path)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported special file: %s", path)
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		digest, err := FileMD5(path)
		if err != nil {
			return err
		}
		snapshot.Files = append(snapshot.Files, FileDigest{Path: filepath.ToSlash(rel), MD5: digest})
		return nil
	})
	if err != nil {
		return Snapshot{}, err
	}
	sort.Slice(snapshot.Files, func(i, j int) bool {
		return snapshot.Files[i].Path < snapshot.Files[j].Path
	})
	hash := md5.New()
	var size [4]byte
	for _, file := range snapshot.Files {
		binary.BigEndian.PutUint32(size[:], uint32(len(file.Path)))
		hash.Write(size[:])
		hash.Write([]byte(file.Path))
		binary.BigEndian.PutUint32(size[:], uint32(len(file.MD5)))
		hash.Write(size[:])
		hash.Write([]byte(file.MD5))
	}
	snapshot.MD5 = hex.EncodeToString(hash.Sum(nil))
	return snapshot, nil
}

// SameFiles reports whether two file lists carry the same paths and digests.
func SameFiles(a, b []FileDigest) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// MissingSkillFiles lists files recorded in a version but absent now.
func MissingSkillFiles(dir string, version Version) []string {
	var missing []string
	for _, file := range version.Files {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(file.Path))); err != nil {
			missing = append(missing, file.Path)
		}
	}
	return missing
}

// joinRoot joins a slash relative path to a root.
func joinRoot(root, rel string) string {
	return filepath.Join(root, filepath.FromSlash(strings.TrimSpace(rel)))
}
