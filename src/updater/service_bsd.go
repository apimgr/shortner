//go:build freebsd || openbsd || netbsd

package updater

import (
	"os"
	"os/exec"
)

// restartService restarts the rc.d service on the BSDs.
func restartService() error {
	if os.Geteuid() != 0 {
		return ErrNoSupervisor
	}
	if _, err := os.Stat("/etc/rc.d/" + serviceName); err != nil {
		return ErrNoSupervisor
	}
	return exec.Command("service", serviceName, "restart").Run()
}
