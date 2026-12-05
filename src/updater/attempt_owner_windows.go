//go:build windows

package updater

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

func setUpdateAttemptOwner(path string) error {
	serviceInstall, err := windowsServiceInstalled()
	if err != nil || !serviceInstall {
		return err
	}
	sid, _, _, err := windows.LookupSID("", "NT SERVICE\\"+serviceName)
	if err != nil {
		return fmt.Errorf("updater: resolve service identity for attempt marker: %w", err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION, sid, nil, nil, nil); err != nil {
		return fmt.Errorf("updater: assign service ownership to attempt marker: %w", err)
	}
	if _, err := os.Stat(path); err != nil {
		return err
	}
	return nil
}

func removeFailedRunningImage(path string) error {
	if err := os.Remove(path); err == nil || os.IsNotExist(err) {
		return nil
	}
	path16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(path16, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT); err != nil {
		return fmt.Errorf("updater: schedule old running image cleanup: %w", err)
	}
	return nil
}
