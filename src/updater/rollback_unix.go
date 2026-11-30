//go:build !windows

package updater

import (
	"fmt"
	"os"
	"strconv"
	"syscall"
)

func rollbackFileMetadata(_ string, info os.FileInfo) (rollbackMetadata, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return rollbackMetadata{}, fmt.Errorf("updater: unsupported executable ownership metadata")
	}
	return rollbackMetadata{Owner: strconv.FormatUint(uint64(stat.Uid), 10), Group: strconv.FormatUint(uint64(stat.Gid), 10)}, nil
}

func secureRollbackParent(path string) error {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("updater: rollback parent is missing or unsafe")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("updater: inspect rollback parent owner")
	}
	if int(stat.Uid) != os.Geteuid() {
		if os.Geteuid() != 0 {
			return fmt.Errorf("updater: rollback parent is not owned by the effective user")
		}
		if err := os.Chown(path, os.Geteuid(), -1); err != nil {
			return err
		}
	}
	return os.Chmod(path, 0o700)
}

func validateRollbackDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("updater: rollback directory is missing or not private")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Geteuid() {
		return fmt.Errorf("updater: rollback directory is not owned by the effective user")
	}
	return nil
}

func validateRollbackFileMetadata(path string, metadata rollbackMetadata) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || strconv.FormatUint(uint64(stat.Uid), 10) != metadata.Owner || strconv.FormatUint(uint64(stat.Gid), 10) != metadata.Group {
		return fmt.Errorf("updater: rollback binary owner metadata does not match")
	}
	return nil
}

func replaceRollbackBinaryPlatform(current, staged string) error {
	return os.Rename(staged, current)
}

func restoreRollbackFileMetadata(path string, metadata rollbackMetadata) error {
	owner, ownerErr := strconv.Atoi(metadata.Owner)
	group, groupErr := strconv.Atoi(metadata.Group)
	if ownerErr != nil || groupErr != nil {
		return fmt.Errorf("updater: rollback owner metadata is invalid")
	}
	if err := os.Chown(path, owner, group); err != nil {
		return fmt.Errorf("updater: preserve rollback binary owner: %w", err)
	}
	if err := os.Chmod(path, os.FileMode(metadata.Mode)); err != nil {
		return fmt.Errorf("updater: preserve rollback binary mode: %w", err)
	}
	return nil
}
