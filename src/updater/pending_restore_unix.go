//go:build !windows

package updater

import "os"

func restorePendingBinary(binaryPath, previousPath string) error {
	return os.Rename(previousPath, binaryPath)
}
