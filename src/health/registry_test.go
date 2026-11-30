package health

import "testing"

func TestRegistryPreservesOrderAndIgnoresDuplicateAndInvalidChecks(t *testing.T) {
	registry := NewRegistry()
	registry.Register("geoip_country", false, func() string { return "degraded" })
	registry.Register("", false, func() string { return "ok" })
	registry.Register("missing_status", false, nil)
	registry.Register("geoip_country", true, func() string { return "ok" })
	registry.Register("cve_nvd", true, func() string { return "error" })

	checks := registry.Checks()
	if len(checks) != 2 {
		t.Fatalf("registered checks = %d, want 2", len(checks))
	}
	if checks[0].Key != "geoip_country" || checks[0].Critical || checks[0].Status() != "degraded" {
		t.Errorf("first check = %#v, want original geoip_country registration", checks[0])
	}
	if checks[1].Key != "cve_nvd" || !checks[1].Critical || checks[1].Status() != "error" {
		t.Errorf("second check = %#v, want critical cve_nvd registration", checks[1])
	}
}
