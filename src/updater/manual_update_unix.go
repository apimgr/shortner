//go:build !windows

package updater

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// ManualUpdatePermission checks the owner-controlled path required for an
// explicit user-installed binary update.
func ManualUpdatePermission() error {
	path, err := invokedExecutablePath()
	if err != nil {
		return err
	}
	return checkManualUpdatePath(path, os.Geteuid())
}

func checkManualUpdatePath(path string, effectiveUID int) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("updater: inspect executable path: %w", err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || int(stat.Uid) != effectiveUID {
		return fmt.Errorf("updater: refusing manual update; executable must be a regular file owned by the effective user")
	}
	parent := filepath.Dir(path)
	parentInfo, err := os.Lstat(parent)
	if err != nil {
		return fmt.Errorf("updater: inspect executable directory: %w", err)
	}
	parentStat, ok := parentInfo.Sys().(*syscall.Stat_t)
	if !ok || !parentInfo.IsDir() || int(parentStat.Uid) != effectiveUID || parentInfo.Mode().Perm()&0o300 != 0o300 {
		return fmt.Errorf("updater: refusing manual update; executable directory must be owned and writable by the effective user")
	}
	return nil
}

func invokedExecutablePath() (string, error) {
	name := os.Args[0]
	if name == "" {
		return "", fmt.Errorf("updater: executable path is unavailable")
	}
	if !filepath.IsAbs(name) {
		resolved, err := exec.LookPath(name)
		if err != nil {
			return "", fmt.Errorf("updater: resolve executable path: %w", err)
		}
		name = resolved
	}
	return filepath.Abs(name)
}
