//go:build windows

package updater

import "os"

func openStagedFile(path string) (*os.File, error) {
	return os.Open(path)
}
