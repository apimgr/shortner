//go:build darwin

package updater

import (
	"fmt"
	"os"
	"os/exec"
)

// restartService restarts the launchd job on macOS. `kickstart -k` kills
// the running instance and starts it fresh from the replaced binary.
func restartService() error {
	label := "system/" + plistName
	if os.Geteuid() != 0 {
		label = fmt.Sprintf("gui/%d/%s", os.Geteuid(), plistName)
	}
	if err := exec.Command("launchctl", "print", label).Run(); err != nil {
		return ErrNoSupervisor
	}
	return exec.Command("launchctl", "kickstart", "-k", label).Run()
}
