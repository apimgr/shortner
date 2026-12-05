//go:build !windows

package updater

func windowsServiceInstall() bool { return false }
func stopUpdateService() error    { return nil }
func startUpdateService() error   { return nil }
func stopServiceForUpdate() error { return nil }
