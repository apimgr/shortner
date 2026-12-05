//go:build !windows

package terminal

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

func watchTerminalSize(ctx context.Context) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGWINCH)
	defer signal.Stop(signals)
	for {
		select {
		case <-ctx.Done():
			return
		case <-signals:
			updateTerminalSize()
		}
	}
}
