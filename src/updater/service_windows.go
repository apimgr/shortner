//go:build windows

package updater

import (
	"fmt"
	"os/exec"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// restartService stops and starts the installed Windows service through SCM.
func restartService() error {
	installed, err := windowsServiceInstalled()
	if err != nil {
		return err
	}
	if !installed {
		return restartUserTask()
	}
	if err := stopUpdateService(); err != nil {
		return err
	}
	return startUpdateService()
}

func windowsServiceInstall() bool {
	installed, _ := windowsServiceInstalled()
	return installed
}

func stopUpdateService() error {
	scm, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("updater: connect to SCM: %w", err)
	}
	defer scm.Disconnect()
	service, err := scm.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("updater: open Windows service: %w", err)
	}
	defer service.Close()
	return stopWindowsService(service)
}

func startUpdateService() error {
	scm, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("updater: connect to SCM: %w", err)
	}
	defer scm.Disconnect()
	service, err := scm.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("updater: open Windows service: %w", err)
	}
	defer service.Close()
	if err := service.Start(); err != nil {
		return fmt.Errorf("updater: start Windows service: %w", err)
	}
	return waitWindowsServiceState(service, svc.Running, 30*time.Second)
}

func restartUserTask() error {
	if err := exec.Command("schtasks", "/Query", "/TN", serviceName).Run(); err != nil {
		return ErrNoSupervisor
	}
	_ = exec.Command("schtasks", "/End", "/TN", serviceName).Run()
	if err := exec.Command("schtasks", "/Run", "/TN", serviceName).Run(); err != nil {
		return fmt.Errorf("updater: restart per-user scheduled task: %w", err)
	}
	return nil
}

func stopWindowsService(service *mgr.Service) error {
	status, err := service.Query()
	if err != nil {
		return fmt.Errorf("updater: query Windows service: %w", err)
	}
	if status.State == svc.Stopped {
		return nil
	}
	if _, err := service.Control(svc.Stop); err != nil {
		return fmt.Errorf("updater: stop Windows service: %w", err)
	}
	return waitWindowsServiceState(service, svc.Stopped, 30*time.Second)
}

func stopServiceForUpdate() error {
	installed, err := windowsServiceInstalled()
	if err != nil || !installed {
		return err
	}
	scm, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("updater: connect to SCM for rollback: %w", err)
	}
	defer scm.Disconnect()
	service, err := scm.OpenService(serviceName)
	if err != nil {
		return fmt.Errorf("updater: open service for rollback: %w", err)
	}
	defer service.Close()
	return stopWindowsService(service)
}

func waitWindowsServiceState(service *mgr.Service, target svc.State, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		status, err := service.Query()
		if err != nil {
			return fmt.Errorf("updater: query Windows service state: %w", err)
		}
		if status.State == target {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("updater: Windows service did not reach state %s", target)
}
