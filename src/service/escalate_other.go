//go:build !windows

// The Windows Administrators-group check has no meaning off Windows; the
// Unix side answers group membership through user.LookupGroupId instead
// (see inAdminLikeGroup in escalate.go).
package service

import "fmt"

// inWindowsAdminGroup is always false on non-Windows platforms.
func inWindowsAdminGroup() bool { return false }

func windowsInteractiveDesktop() bool { return false }

func windowsInteractiveConsole() bool { return false }

func WindowsInteractiveDesktop() bool { return false }

func WindowsInteractiveConsole() bool { return false }

func execElevatedWindows([]string, bool) error {
	return fmt.Errorf("service: Windows elevation is unavailable on this platform")
}
