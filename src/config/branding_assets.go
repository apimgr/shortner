package config

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// MigrateBrandingAssets moves legacy config-directory branding files into the
// data-directory asset store without replacing files already present there.
func MigrateBrandingAssets(configDir, dataDir string) error {
	legacyRoot := filepath.Join(configDir, "assets")
	entries, err := os.ReadDir(legacyRoot)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("config: read legacy branding assets: %w", err)
	}
	targetRoot := filepath.Join(dataDir, "assets")
	if err := os.MkdirAll(targetRoot, 0o700); err != nil {
		return fmt.Errorf("config: create branding asset directory: %w", err)
	}
	remaining := false
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			remaining = true
			continue
		}
		source := filepath.Join(legacyRoot, entry.Name())
		target := filepath.Join(targetRoot, entry.Name())
		info, err := os.Lstat(source)
		if err != nil {
			return fmt.Errorf("config: inspect legacy branding asset: %w", err)
		}
		if !info.Mode().IsRegular() {
			log.Printf("config: skipping non-regular legacy branding asset %s", filepath.Base(source))
			remaining = true
			continue
		}
		if _, err := os.Lstat(target); err == nil {
			log.Printf("config: keeping existing branding asset %s; legacy copy remains at %s", filepath.Base(target), source)
			remaining = true
			continue
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("config: inspect branding asset destination: %w", err)
		}
		data, err := os.ReadFile(source)
		if err != nil {
			return fmt.Errorf("config: read legacy branding asset: %w", err)
		}
		if err := writeAtomic(target, data, 0o600); err != nil {
			return fmt.Errorf("config: write branding asset %s: %w", filepath.Base(target), err)
		}
		copied, err := os.ReadFile(target)
		if err != nil {
			return fmt.Errorf("config: verify copied branding asset %s: %w", filepath.Base(target), err)
		}
		if !bytes.Equal(data, copied) {
			return fmt.Errorf("config: verify copied branding asset %s: content differs", filepath.Base(target))
		}
		if err := os.Remove(source); err != nil {
			return fmt.Errorf("config: remove migrated branding asset %s: %w", filepath.Base(source), err)
		}
	}
	if !remaining {
		if err := os.Remove(legacyRoot); err != nil {
			return fmt.Errorf("config: remove empty legacy branding asset directory: %w", err)
		}
	}
	return nil
}
