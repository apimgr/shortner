//go:build windows

package updater

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"
)

// ManualUpdatePermission requires an existing regular executable and a
// writable installation directory for an explicit Windows update.
func ManualUpdatePermission() error {
	path, err := os.Executable()
	if err != nil {
		return fmt.Errorf("updater: locate executable: %w", err)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("updater: refusing manual update; executable must be a regular non-symlink file")
	}
	if serviceInstall, err := windowsServiceInstalled(); err != nil {
		return err
	} else if serviceInstall {
		if !windows.GetCurrentProcessToken().IsElevated() {
			return fmt.Errorf("updater: Windows service updates require an elevated operator process")
		}
		return nil
	}
	if windows.GetCurrentProcessToken().IsElevated() {
		return fmt.Errorf("updater: per-user Windows updates must run unelevated")
	}
	current, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return fmt.Errorf("updater: identify effective user: %w", err)
	}
	owner, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil || owner == nil {
		return fmt.Errorf("updater: refusing manual update; cannot verify executable owner")
	}
	executableOwner, _, err := owner.Owner()
	if err != nil || !executableOwner.Equals(current.User.Sid) {
		return fmt.Errorf("updater: refusing manual update; effective user does not own executable")
	}
	dir := filepath.Dir(path)
	dirSecurity, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil || dirSecurity == nil {
		return fmt.Errorf("updater: refusing manual update; cannot verify executable directory owner")
	}
	directoryOwner, _, err := dirSecurity.Owner()
	if err != nil || !directoryOwner.Equals(current.User.Sid) {
		return fmt.Errorf("updater: refusing manual update; effective user does not own executable directory")
	}
	probe, err := os.CreateTemp(dir, ".update-write-check-*")
	if err != nil {
		return fmt.Errorf("updater: refusing manual update; executable directory is not writable")
	}
	probePath := probe.Name()
	if err := probe.Close(); err != nil {
		_ = os.Remove(probePath)
		return fmt.Errorf("updater: check executable directory: %w", err)
	}
	if err := os.Remove(probePath); err != nil {
		return fmt.Errorf("updater: remove executable directory check: %w", err)
	}
	return nil
}

func windowsServiceInstalled() (bool, error) {
	scm, err := mgr.Connect()
	if err != nil {
		return false, nil
	}
	defer scm.Disconnect()
	service, err := scm.OpenService(serviceName)
	if err != nil {
		return false, nil
	}
	_ = service.Close()
	return true, nil
}
