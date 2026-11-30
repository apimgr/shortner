//go:build !windows

package updater

import (
	"os"
	"syscall"
)

func openStagedFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
}
