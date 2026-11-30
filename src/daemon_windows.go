//go:build windows

// Daemonize (Windows): Windows has no traditional Unix daemonization;
// --daemon is ignored with a warning and the process continues in the
// foreground. Use --service --install / --service start for a real
// background service (Windows SCM). See AI.md PART 8 "Daemonization
// (Windows)".
package main

import (
	"fmt"
	"os"
)

// Daemonize warns that --daemon is unsupported on Windows and continues
// in the foreground.
func Daemonize() error {
	fmt.Fprintln(os.Stderr, cliT("cli.daemon.windows_unsupported"))
	fmt.Fprintln(os.Stderr, cliTF("cli.daemon.windows_service", map[string]string{"command": "--service --install && --service start"}))
	return nil
}
