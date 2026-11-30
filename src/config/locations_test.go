package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWarningLocationUsesLastMergedSettingSource(t *testing.T) {
	configDir := t.TempDir()
	basePath := filepath.Join(configDir, "server.yml")
	base := "server:\n  port: \"70000\"\n"
	if err := os.WriteFile(basePath, []byte(base), 0o600); err != nil {
		t.Fatal(err)
	}
	dropDir := filepath.Join(configDir, "yaml.d")
	if err := os.MkdirAll(dropDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dropPath := filepath.Join(dropDir, "90-override.yml")
	drop := "server:\n  port: \"0\"\n"
	if err := os.WriteFile(dropPath, []byte(drop), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(basePath, "")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	var warning string
	for _, candidate := range Validate(cfg) {
		if strings.Contains(candidate, "server.port") {
			warning = candidate
			break
		}
	}
	if warning == "" {
		t.Fatal("Validate() did not report invalid server.port")
	}
	location, ok := WarningLocation(cfg, warning)
	if !ok {
		t.Fatal("WarningLocation() did not find the winning source")
	}
	if location.File != dropPath || location.Line != 2 {
		t.Fatalf("WarningLocation() = %+v, want %s:2", location, dropPath)
	}
}
