package config

import (
	"strings"
	"testing"
)

func TestValidateRemoteLogsDisablesInvalidDestinationsAndCredentials(t *testing.T) {
	tests := []struct {
		name        string
		setup       func(*Config)
		wantWarning string
		check       func(*testing.T, *Config)
	}{
		{
			name: "invalid syslog host",
			setup: func(cfg *Config) {
				cfg.Server.Logs.Remote.Syslog.Enabled = true
				cfg.Server.Logs.Remote.Syslog.Address = "collector host"
			},
			wantWarning: "invalid server.logs.remote.syslog.address",
			check: func(t *testing.T, cfg *Config) {
				t.Helper()
				if cfg.Server.Logs.Remote.Syslog.Enabled {
					t.Fatal("syslog remained enabled with an invalid host")
				}
			},
		},
		{
			name: "syslog client key path is a directory",
			setup: func(cfg *Config) {
				cfg.Server.Logs.Remote.Syslog.Enabled = true
				cfg.Server.Logs.Remote.Syslog.Transport = "tls"
				cfg.Server.Logs.Remote.Syslog.Address = "collector.example.test:6514"
				cfg.Server.Logs.Remote.Syslog.TLS.ClientCertFile = "client.crt"
				cfg.Server.Logs.Remote.Syslog.TLS.ClientKeyFile = "."
			},
			wantWarning: "invalid server.logs.remote.syslog.tls paths",
			check: func(t *testing.T, cfg *Config) {
				t.Helper()
				if cfg.Server.Logs.Remote.Syslog.Enabled {
					t.Fatal("syslog remained enabled with a directory as its client key")
				}
			},
		},
		{
			name: "missing Loki bearer credential",
			setup: func(cfg *Config) {
				cfg.Server.Logs.Remote.Loki.Enabled = true
				cfg.Server.Logs.Remote.Loki.PushURL = "https://logs.example.test/loki/api/v1/push"
				cfg.Server.Logs.Remote.Loki.Auth.Type = "bearer"
			},
			wantWarning: "incomplete server.logs.remote.loki.auth credentials",
			check: func(t *testing.T, cfg *Config) {
				t.Helper()
				if cfg.Server.Logs.Remote.Loki.Enabled {
					t.Fatal("Loki remained enabled without its configured bearer credential")
				}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := Default("")
			test.setup(cfg)
			warnings := Validate(cfg)
			found := false
			for _, warning := range warnings {
				if strings.Contains(warning, test.wantWarning) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("validation warnings do not include %q: %v", test.wantWarning, warnings)
			}
			test.check(t, cfg)
		})
	}
}

func TestDefaultLogLevelFollowsApplicationMode(t *testing.T) {
	cfg := Default("")
	if cfg.Server.Logs.Level != "" {
		t.Fatalf("default server.logs.level = %q, want mode-dependent empty value", cfg.Server.Logs.Level)
	}
	for _, warning := range Validate(cfg) {
		if strings.Contains(warning, "invalid server.logs.level") {
			t.Fatalf("valid empty mode default produced validation warning: %q", warning)
		}
	}
}
