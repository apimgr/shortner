package config

import (
	"path/filepath"
	"strings"
)

// PeekAuditLogGroup reads only server.logs.audit.group from the merged
// server configuration for the pre-drop permission setup.
func PeekAuditLogGroup(configDir string) (string, error) {
	probe := peekServerStartupProbe(filepath.Join(configDir, "server.yml"))
	if probe.Server.Logs.Audit.Group == nil {
		return "", nil
	}
	return strings.TrimSpace(*probe.Server.Logs.Audit.Group), nil
}
