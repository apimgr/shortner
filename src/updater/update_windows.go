//go:build windows

package updater

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"golang.org/x/sys/windows/svc"
)

// replaceBinary renames the current Windows image aside and installs the
// verified candidate without scheduling any file for reboot deletion.
func replaceBinary(currentPath, newBinaryPath, _ string) error {
	failedPath := currentPath + ".failed"
	if _, err := os.Lstat(failedPath); err == nil {
		return fmt.Errorf("updater: failed candidate file already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("updater: inspect failed candidate file: %w", err)
	}
	if err := os.Rename(currentPath, failedPath); err != nil {
		return fmt.Errorf("updater: rename current binary: %w", err)
	}

	if err := os.Rename(newBinaryPath, currentPath); err != nil {
		// Put the original back so the service still has a binary.
		if restoreErr := os.Rename(failedPath, currentPath); restoreErr != nil {
			return fmt.Errorf("updater: move new binary: %w (restore original: %v)", err, restoreErr)
		}
		return fmt.Errorf("updater: move new binary: %w", err)
	}
	return nil
}

// restartSelf starts a new instance and exits (Windows), because Windows
// has no exec() that replaces the running process image.
func restartSelf() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}

	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("updater: start new process: %w", err)
	}

	// Give the new process a moment to come up before this one goes away.
	time.Sleep(100 * time.Millisecond)

	os.Exit(0)
	// Unreachable; os.Exit does not return.
	return nil
}

// underServiceManager reports whether this process is running under the
// Windows Service Control Manager.
func underServiceManager() bool {
	isService, err := svc.IsWindowsService()
	if err != nil {
		return false
	}
	return isService
}

func isWindowsServiceProcess() bool {
	service, err := svc.IsWindowsService()
	return err == nil && service
}
