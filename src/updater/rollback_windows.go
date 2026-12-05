//go:build windows

package updater

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

func rollbackFileMetadata(path string, info os.FileInfo) (rollbackMetadata, error) {
	security, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.GROUP_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil || security == nil || security.String() == "" {
		if err == nil {
			err = fmt.Errorf("empty security descriptor")
		}
		return rollbackMetadata{}, fmt.Errorf("updater: capture rollback executable security descriptor: %w", err)
	}
	owner, _, ownerErr := security.Owner()
	group, _, groupErr := security.Group()
	if ownerErr != nil || groupErr != nil {
		return rollbackMetadata{}, fmt.Errorf("updater: inspect rollback executable owner and group")
	}
	return rollbackMetadata{Owner: owner.String(), Group: group.String(), PlatformACL: security.String()}, nil
}

func restoreRollbackFileMetadata(path string, metadata rollbackMetadata) error {
	security, err := windows.SecurityDescriptorFromString(metadata.PlatformACL)
	if err != nil {
		return fmt.Errorf("updater: parse rollback security descriptor: %w", err)
	}
	owner, _, err := security.Owner()
	if err != nil {
		return err
	}
	group, _, err := security.Group()
	if err != nil {
		return err
	}
	dacl, _, err := security.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.GROUP_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION, owner, group, dacl, nil)
}
