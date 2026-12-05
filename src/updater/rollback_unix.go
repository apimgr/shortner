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
