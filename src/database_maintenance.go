package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func databaseMaintenanceMarker(cacheDir string) string {
	return filepath.Join(cacheDir, "database-maintenance.state")
}

func writeDatabaseMaintenanceMarker(cacheDir string, since time.Time) error {
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return fmt.Errorf("create maintenance state directory: %w", err)
	}
	tmp, err := os.CreateTemp(cacheDir, ".maintenance-*")
	if err != nil {
		return fmt.Errorf("create maintenance state: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("secure maintenance state: %w", err)
	}
	if _, err := fmt.Fprintln(tmp, since.UTC().Format(time.RFC3339)); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write maintenance state: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync maintenance state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close maintenance state: %w", err)
	}
	if err := os.Rename(tmpPath, databaseMaintenanceMarker(cacheDir)); err != nil {
		return fmt.Errorf("publish maintenance state: %w", err)
	}
	return nil
}

func readDatabaseMaintenanceMarker(cacheDir string) (time.Time, bool, error) {
	data, err := os.ReadFile(databaseMaintenanceMarker(cacheDir))
	if os.IsNotExist(err) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	stamp, err := time.Parse(time.RFC3339, strings.TrimSpace(string(data)))
	if err != nil {
		return time.Time{}, false, fmt.Errorf("parse maintenance state timestamp")
	}
	return stamp.UTC(), true, nil
}

func removeDatabaseMaintenanceMarker(cacheDir string) error {
	err := os.Remove(databaseMaintenanceMarker(cacheDir))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
