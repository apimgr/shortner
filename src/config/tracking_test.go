package config

import "testing"

func TestValidateTrackingProviders(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Tracking
		wantErr bool
	}{
		{name: "disabled", cfg: Tracking{}},
		{name: "google GA4", cfg: Tracking{Type: "google", ID: "G-ABC123"}},
		{name: "google legacy", cfg: Tracking{Type: "google", ID: "UA-123-4"}},
		{name: "bad google ID", cfg: Tracking{Type: "google", ID: "bad"}, wantErr: true},
		{name: "matomo", cfg: Tracking{Type: "matomo", ID: "12", URL: "https://stats.example.test"}},
		{name: "matomo missing URL", cfg: Tracking{Type: "matomo", ID: "12"}, wantErr: true},
		{name: "piwik bad ID", cfg: Tracking{Type: "piwik", ID: "site", URL: "https://stats.example.test"}, wantErr: true},
		{name: "owa", cfg: Tracking{Type: "owa", ID: "site-id", URL: "https://stats.example.test"}},
		{name: "fathom", cfg: Tracking{Type: "fathom", ID: "ABCDEFGH"}},
		{name: "plausible", cfg: Tracking{Type: "plausible", ID: "example.test"}},
		{name: "umami", cfg: Tracking{Type: "umami", ID: "123e4567-e89b-12d3-a456-426614174000", URL: "https://stats.example.test"}},
		{name: "simple", cfg: Tracking{Type: "simple"}},
		{name: "cloudflare", cfg: Tracking{Type: "cloudflare", ID: "beacon-token"}},
		{name: "unknown", cfg: Tracking{Type: "unknown"}, wantErr: true},
		{name: "insecure URL", cfg: Tracking{Type: "fathom", ID: "ABCDEFGH", URL: "javascript:alert(1)"}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateTracking(test.cfg)
			if (err != nil) != test.wantErr {
				t.Fatalf("ValidateTracking() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestValidateTrackingDisablesInvalidConfiguration(t *testing.T) {
	cfg := Default("")
	cfg.Server.Tracking = Tracking{Type: "google", ID: "invalid"}
	warnings := Validate(cfg)
	if len(warnings) == 0 || cfg.Server.Tracking != (Tracking{}) {
		t.Fatalf("Validate() = warnings %v, tracking %+v; want warning and disabled provider", warnings, cfg.Server.Tracking)
	}
}
