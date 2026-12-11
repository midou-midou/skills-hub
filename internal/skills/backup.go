package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// backupName is a hidden sibling of the target, so a restore needs no rename
// across directories.
func backupName(path string) string {
	return filepath.Join(filepath.Dir(path), fmt.Sprintf(".%s.skills-hub-backup-%d", filepath.Base(path), time.Now().UnixNano()))
}

// moveToBackup renames the existing target to a backup in the same parent.
func moveToBackup(path string) (string, error) {
	backup := backupName(path)
	if err := os.Rename(path, backup); err != nil {
		return "", fmt.Errorf("back up %s: %w", path, err)
	}
	return backup, nil
}

// restoreBackup puts a backup back, leaving the backup name in the error when
// something is still in the way.
func restoreBackup(backup, original string) error {
	if backup == "" {
		return nil
	}
	if _, err := os.Lstat(original); err == nil {
		return fmt.Errorf("cannot restore %s because it exists; the backup remains at %s", original, backup)
	}
	if err := os.Rename(backup, original); err != nil {
		return fmt.Errorf("restore %s from %s: %w", original, backup, err)
	}
	return nil
}
