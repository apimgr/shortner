package updater

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func invokedExecutablePathForRollback() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("updater: locate executable for rollback: %w", err)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("updater: resolve executable for rollback: %w", err)
	}
	return path, nil
}

func replaceRollbackBinary(current, staged string) error {
	return replaceRollbackBinaryPlatform(current, staged)
}

func replaceRollbackDirectory(staged, destination string) error {
	parent := filepath.Dir(destination)
	backup, err := os.MkdirTemp(parent, ".rollback-previous-*")
	if err != nil {
		return err
	}
	if err := os.Remove(backup); err != nil {
		return err
	}
	if err := os.Rename(destination, backup); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("updater: preserve previous rollback snapshot: %w", err)
	}
	if err := os.Rename(staged, destination); err != nil {
		if _, statErr := os.Stat(backup); statErr == nil {
			_ = os.Rename(backup, destination)
		}
		return fmt.Errorf("updater: install rollback snapshot: %w", err)
	}
	if _, err := os.Stat(backup); err == nil {
		if err := os.RemoveAll(backup); err != nil {
			return fmt.Errorf("updater: remove previous rollback snapshot: %w", err)
		}
	}
	return nil
}
