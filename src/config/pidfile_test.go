package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPeekServerPIDFileUsesDefaultAndMergedDropIns(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "server.yml")
	if err := os.WriteFile(configPath, []byte("server:\n  pidfile: false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if enabled := PeekServerPIDFile(configPath); enabled {
		t.Fatal("PeekServerPIDFile() ignored server.pidfile: false")
	}
	dropDir := filepath.Join(dir, "yaml.d")
	if err := os.Mkdir(dropDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dropDir, "startup.yml"), []byte("server:\n  pidfile: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if enabled := PeekServerPIDFile(configPath); !enabled {
		t.Fatal("PeekServerPIDFile() did not apply the ordered drop-in")
	}
}

func TestPeekServerPIDFileDefaultsEnabled(t *testing.T) {
	if !PeekServerPIDFile(filepath.Join(t.TempDir(), "server.yml")) {
		t.Fatal("PeekServerPIDFile() default = false, want true")
	}
}
