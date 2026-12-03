package config

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var (
	googleAnalyticsIDPattern = regexp.MustCompile(`^(UA-[0-9]+-[0-9]+|G-[A-Z0-9]+)$`)
	plausibleDomainPattern   = regexp.MustCompile(`(?i)^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)
	umamiIDPattern           = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
)

// TrackingTypeName returns the public provider label used by the privacy API.
func TrackingTypeName(provider string) string {
	switch provider {
	case "google":
		return "Google Analytics"
	case "matomo":
		return "Matomo"
	case "piwik":
		return "Piwik"
	case "owa":
		return "Open Web Analytics"
	case "fathom":
		return "Fathom Analytics"
	case "plausible":
		return "Plausible"
	case "umami":
		return "Umami"
	case "simple":
		return "Simple Analytics"
	case "cloudflare":
		return "Cloudflare Web Analytics"
	default:
		return ""
	}
}

// ValidateTracking checks one analytics provider configuration.
func ValidateTracking(tracking Tracking) error {
	tracking.Type = strings.ToLower(strings.TrimSpace(tracking.Type))
	tracking.ID = strings.TrimSpace(tracking.ID)
	tracking.URL = strings.TrimSpace(tracking.URL)
	if tracking.Type == "" || tracking.Type == "none" {
		return nil
	}
	if tracking.URL != "" && !validTrackingURL(tracking.URL) {
		return fmt.Errorf("invalid tracking URL")
	}
	switch tracking.Type {
	case "google":
		if !googleAnalyticsIDPattern.MatchString(tracking.ID) {
			return fmt.Errorf("invalid Google Analytics ID format")
		}
	case "matomo", "piwik":
		if _, err := strconv.Atoi(tracking.ID); err != nil {
			return fmt.Errorf("matomo/piwik ID must be an integer")
		}
		if tracking.URL == "" {
			return fmt.Errorf("matomo/piwik requires URL")
		}
	case "owa":
		if tracking.ID == "" || tracking.URL == "" {
			return fmt.Errorf("owa requires ID and URL")
		}
	case "fathom":
		if tracking.ID == "" {
			return fmt.Errorf("fathom requires ID")
		}
	case "plausible":
		if !plausibleDomainPattern.MatchString(tracking.ID) {
			return fmt.Errorf("plausible requires a valid domain")
		}
	case "umami":
		if !umamiIDPattern.MatchString(tracking.ID) || tracking.URL == "" {
			return fmt.Errorf("umami requires a valid UUID and URL")
		}
	case "simple":
	case "cloudflare":
		if tracking.ID == "" {
			return fmt.Errorf("cloudflare requires beacon token")
		}
	default:
		return fmt.Errorf("unknown tracking type")
	}
	return nil
}

func validTrackingURL(value string) bool {
	parsed, err := url.ParseRequestURI(value)
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Hostname() != "" && parsed.User == nil
}

func validateTracking(cfg *Config) []string {
	tracking := &cfg.Server.Tracking
	tracking.Type = strings.ToLower(strings.TrimSpace(tracking.Type))
	if err := ValidateTracking(*tracking); err != nil {
		*tracking = Tracking{}
		return []string{"invalid server.tracking configuration, disabling tracking"}
	}
	if tracking.Type == "none" {
		*tracking = Tracking{}
	}
	return nil
}
