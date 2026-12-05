//go:build linux

package updater

import (
	"os"
	"os/exec"
	"path/filepath"
)

// restartService restarts the service on Linux: systemd where present,
// otherwise the generic `service` wrapper used by runit/s6/OpenRC
// installations (AI.md PART 22 "Service-Aware Update").
func restartService() error {
	if os.Geteuid() != 0 {
		if _, err := exec.LookPath("systemctl"); err != nil {
			return ErrNoSupervisor
		}
		if err := exec.Command("systemctl", "--user", "show", serviceName).Run(); err != nil {
			return ErrNoSupervisor
		}
		return exec.Command("systemctl", "--user", "restart", serviceName).Run()
	}
	if _, err := exec.LookPath("systemctl"); err == nil {
		if err := exec.Command("systemctl", "show", serviceName).Run(); err == nil {
			return exec.Command("systemctl", "restart", serviceName).Run()
		}
	}
	if _, err := exec.LookPath("service"); err == nil {
		for _, path := range []string{filepath.Join("/etc/init.d", serviceName), filepath.Join("/etc/rc.d", serviceName)} {
			if info, statErr := os.Stat(path); statErr == nil && info.Mode().IsRegular() {
				return exec.Command("service", serviceName, "restart").Run()
			}
		}
	}
	return ErrNoSupervisor
}
