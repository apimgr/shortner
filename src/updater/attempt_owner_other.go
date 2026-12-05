//go:build !windows

package updater

import "os"

func setUpdateAttemptOwner(string) error { return nil }
func removeFailedRunningImage(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
