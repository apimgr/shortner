package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDatabaseMaintenanceMarkerRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache")
	want := time.Date(2026, 11, 29, 10, 11, 12, 0, time.FixedZone("test", -5*60*60))
	if err := writeDatabaseMaintenanceMarker(dir, want); err != nil {
		t.Fatal(err)
	}
	got, found, err := readDatabaseMaintenanceMarker(dir)
	if err != nil || !found || !got.Equal(want) {
		t.Fatalf("read marker = (%v, %t, %v), want (%v, true, nil)", got, found, err, want)
	}
	info, err := os.Stat(databaseMaintenanceMarker(dir))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("marker mode = %o, want 600", info.Mode().Perm())
	}
	if err := removeDatabaseMaintenanceMarker(dir); err != nil {
		t.Fatal(err)
	}
	if _, found, err := readDatabaseMaintenanceMarker(dir); err != nil || found {
		t.Fatalf("marker after removal = (found %t, err %v), want absent", found, err)
	}
}
