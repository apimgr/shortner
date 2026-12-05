//go:build windows

package updater

import (
	"fmt"
	"os"
)

func restorePendingBinary(binaryPath, previousPath string) error {
	failed := binaryPath + ".candidate-failed"
	if _, err := os.Lstat(failed); err == nil {
		return fmt.Errorf("updater: failed candidate recovery file already exists")
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(binaryPath, failed); err != nil {
		return fmt.Errorf("updater: move failed candidate aside: %w", err)
	}
	if err := os.Rename(previousPath, binaryPath); err != nil {
		if restoreErr := os.Rename(failed, binaryPath); restoreErr != nil {
			return fmt.Errorf("updater: restore previous executable: %w (restore candidate: %v)", err, restoreErr)
		}
		return fmt.Errorf("updater: restore previous executable: %w", err)
	}
	return nil
}
