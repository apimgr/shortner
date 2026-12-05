//go:build !windows

package updater

func isWindowsServiceProcess() bool { return false }
